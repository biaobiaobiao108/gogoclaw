package pico

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/biaobiaobiao108/gogoclaw/pkg/approval"
	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/channels"
	"github.com/biaobiaobiao108/gogoclaw/pkg/identity"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

// handleMessage processes an inbound Pico Protocol message.
func (c *PicoChannel) handleMessage(pc *picoConn, msg PicoMessage) {
	switch msg.Type {
	case TypePing:
		pong := newMessage(TypePong, nil)
		pong.ID = msg.ID
		pc.writeJSON(pong)
	case TypeTurnStatusGet:
		payload := map[string]any{"active": false}
		if c.turnStatus != nil {
			includeRecovery, _ := msg.Payload["include_recovery"].(bool)
			payload = c.turnStatus("pico:"+pc.sessionID, includeRecovery)
		}
		c.rememberApprovalFromTurnStatus(pc.sessionID, payload)
		status := newMessage(TypeTurnStatus, payload)
		status.SessionID = pc.sessionID
		status.ID = msg.ID
		pc.writeJSON(status)

	case TypeMessageSend:
		c.handleMessageSend(pc, msg)

	case TypeMediaSend:
		c.handleMessageSend(pc, msg)

	case TypeApprovalRespond:
		c.handleApprovalRespond(pc, msg)

	case TypeDeliveryAck:
		c.handleDeliveryAck(pc, msg)

	case TypeBranchSelect:
		c.handleBranchSelect(pc, msg)

	default:
		errMsg := newError("unknown_type", fmt.Sprintf("unknown message type: %s", msg.Type))
		pc.writeJSON(errMsg)
	}
}

func (c *PicoChannel) handleBranchSelect(pc *picoConn, msg PicoMessage) {
	versionID, _ := msg.Payload["branch_id"].(string)
	versionID = strings.TrimSpace(versionID)
	if versionID == "" {
		_ = pc.writeJSON(newErrorWithPayload("invalid_branch", "branch_id is required", map[string]any{"request_id": msg.ID}))
		return
	}
	if c.sessionBusy != nil && c.sessionBusy(pc.sessionID) {
		_ = pc.writeJSON(newErrorWithPayload("session_busy", "stop the active task before switching answers", map[string]any{"request_id": msg.ID}))
		return
	}
	if c.branchHandler == nil {
		_ = pc.writeJSON(newErrorWithPayload("branch_unavailable", "branch switching is unavailable", map[string]any{"request_id": msg.ID}))
		return
	}
	if err := c.branchHandler(c.ctx, pc.sessionID, versionID); err != nil {
		_ = pc.writeJSON(newErrorWithPayload("branch_switch_failed", err.Error(), map[string]any{"request_id": msg.ID}))
		return
	}
	updated := newMessage(TypeBranchUpdated, map[string]any{"branch_id": versionID})
	updated.SessionID = pc.sessionID
	updated.ID = msg.ID
	if err := c.broadcastToSession("pico:"+pc.sessionID, updated); err != nil {
		_ = pc.writeJSON(newErrorWithPayload("branch_switch_failed", err.Error(), map[string]any{"request_id": msg.ID}))
	}
}

func (c *PicoChannel) handleDeliveryAck(pc *picoConn, msg PicoMessage) {
	deliveryID, _ := msg.Payload[PayloadKeyDeliveryID].(string)
	deliveryID = strings.TrimSpace(deliveryID)
	if deliveryID == "" {
		deliveryID = strings.TrimSpace(msg.ID)
	}
	if deliveryID == "" || c.deliveryAck == nil {
		pc.writeJSON(newErrorWithPayload("invalid_delivery_ack", "delivery ACK handler is unavailable", map[string]any{
			"request_id": deliveryID,
		}))
		return
	}
	chatID := "pico:" + pc.sessionID
	if err := c.deliveryAck(c.ctx, "pico", chatID, deliveryID); err != nil {
		pc.writeJSON(newErrorWithPayload("delivery_ack_failed", err.Error(), map[string]any{
			"request_id": deliveryID,
		}))
		return
	}
	ack := newMessage(TypeDeliveryAck, map[string]any{
		PayloadKeyDeliveryID: deliveryID,
		"status":             "acknowledged",
	})
	ack.ID = deliveryID
	ack.SessionID = pc.sessionID
	_ = pc.writeJSON(ack)
}

func (c *PicoChannel) handleApprovalRespond(pc *picoConn, msg PicoMessage) {
	approvalID, _ := msg.Payload["approval_id"].(string)
	approvalID = strings.TrimSpace(approvalID)
	if approvalID == "" {
		approvalID = strings.TrimSpace(msg.ID)
	}
	if approvalID == "" || c.approvalHandler == nil {
		pc.writeJSON(newErrorWithPayload("invalid_approval", "approval handler is unavailable", map[string]any{"request_id": approvalID}))
		return
	}

	c.approvalMu.Lock()
	sessionID, ok := c.approvalSessions[approvalID]
	c.approvalMu.Unlock()
	if !ok && c.approvalSession != nil {
		sessionID, ok = c.approvalSession(c.ctx, approvalID)
	}
	if !ok || sessionID != pc.sessionID {
		pc.writeJSON(newErrorWithPayload("approval_not_found", "approval request not found", map[string]any{"request_id": approvalID}))
		return
	}
	approve, _ := msg.Payload["approve"].(bool)
	scope, _ := msg.Payload["scope"].(string)
	reason, _ := msg.Payload["reason"].(string)
	response := approval.Response{
		ID:      approvalID,
		Approve: approve,
		Scope:   approval.Scope(scope),
		Reason:  reason,
	}
	if session.IsExplicitSessionKey(pc.sessionID) {
		// Channel and internal-work approvals keep their original durable session
		// identity; the Pico connection is only the approval transport.
		response.SessionKey = pc.sessionID
	} else {
		response.Channel = "pico"
		response.ChatID = "pico:" + pc.sessionID
	}
	if err := c.approvalHandler(c.ctx, response); err != nil {
		pc.writeJSON(newErrorWithPayload("approval_failed", err.Error(), map[string]any{"request_id": approvalID}))
		return
	}
	c.forgetApprovalSession(approvalID, sessionID, 10*time.Minute)
	ack := newMessage(TypeApprovalAck, map[string]any{
		"approval_id": approvalID,
		"status":      "accepted",
	})
	ack.ID = approvalID
	ack.SessionID = pc.sessionID
	_ = pc.writeJSON(ack)
	resolved := newMessage(TypeApprovalResolved, map[string]any{
		"approval_id": approvalID,
		"approved":    approve,
		"scope":       scope,
	})
	resolved.ID = approvalID
	_ = c.broadcast("pico:"+pc.sessionID, resolved)
}

func (c *PicoChannel) forgetApprovalSession(approvalID, sessionID string, after time.Duration) {
	if after < 0 {
		after = 0
	}
	time.AfterFunc(after, func() {
		c.approvalMu.Lock()
		if c.approvalSessions[approvalID] == sessionID {
			delete(c.approvalSessions, approvalID)
		}
		c.approvalMu.Unlock()
	})
}

// handleMessageSend processes an inbound message.send from a client.
func (c *PicoChannel) handleMessageSend(pc *picoConn, msg PicoMessage) {
	inbox := c.currentInbox()
	if inbox == nil {
		_ = pc.writeJSON(newErrorWithPayload("send_failed", "inbound storage is unavailable", map[string]any{"request_id": msg.ID}))
		return
	}
	projectID := ""
	if rawProjectID, supplied := msg.Payload["project_id"]; supplied {
		value, ok := rawProjectID.(string)
		if !ok && rawProjectID != nil {
			_ = pc.writeJSON(newErrorWithPayload("invalid_project", "project ID must be a string", map[string]any{"request_id": msg.ID}))
			return
		}
		projectID = strings.TrimSpace(value)
		if projectID == "none" || projectID == "null" {
			projectID = ""
		}
	}
	content, _ := msg.Payload["content"].(string)
	taskAction, _ := msg.Payload["task_action"].(string)
	switch taskAction {
	case "stop":
		content = "/stop"
	case "resume_answer":
		content = ""
	case "":
	default:
		pc.writeJSON(newErrorWithPayload("invalid_task_action", "unknown task action", map[string]any{"request_id": msg.ID}))
		return
	}
	media, attachments, err := parsePicoAttachmentPayload(pc.sessionID, msg.Payload, c.attachmentResolve)
	if err != nil {
		errMsg := newErrorWithPayload("invalid_media", err.Error(), map[string]any{
			"request_id": msg.ID,
		})
		pc.writeJSON(errMsg)
		return
	}

	regenerateID, _ := msg.Payload["regenerate_from_message_id"].(string)
	editID, _ := msg.Payload["edit_message_id"].(string)
	if taskAction == "resume_answer" && (len(media) > 0 || len(attachments) > 0 ||
		strings.TrimSpace(regenerateID) != "" || strings.TrimSpace(editID) != "") {
		pc.writeJSON(newErrorWithPayload("invalid_task_action", "resume takes no attachments or branch target", map[string]any{"request_id": msg.ID}))
		return
	}
	if taskAction == "" && strings.TrimSpace(content) == "" && len(media) == 0 && strings.TrimSpace(regenerateID) == "" && strings.TrimSpace(editID) == "" {
		errMsg := newErrorWithPayload("empty_content", "message content is empty", map[string]any{
			"request_id": msg.ID,
		})
		pc.writeJSON(errMsg)
		return
	}

	sessionID := pc.sessionID
	targetSessionKey := ""
	if session.IsExplicitSessionKey(sessionID) {
		meta, metaErr := inbox.GetSessionMeta(c.ctx, sessionID)
		if metaErr != nil {
			_ = pc.writeJSON(newErrorWithPayload("send_failed", metaErr.Error(), map[string]any{"request_id": msg.ID}))
			return
		}
		var scope session.SessionScope
		if len(meta.Scope) > 0 && json.Unmarshal(meta.Scope, &scope) == nil &&
			!strings.EqualFold(strings.TrimSpace(scope.Channel), "pico") {
			if taskAction == "" {
				_ = pc.writeJSON(newErrorWithPayload("invalid_session", "explicit session keys only accept task actions", map[string]any{"request_id": msg.ID}))
				return
			}
			targetSessionKey = sessionID
		}
	}

	chatID := "pico:" + sessionID
	senderID := "pico-user"

	metadata := map[string]string{
		"platform":   "pico",
		"session_id": sessionID,
		"conn_id":    pc.id,
	}
	if pc.agentID != "" {
		metadata["agent_id"] = pc.agentID
	}
	if projectID != "" && taskAction == "" && strings.TrimSpace(regenerateID) == "" && strings.TrimSpace(editID) == "" {
		metadata[memory.PicoProjectMetadataKey] = projectID
	}
	if taskAction != "" {
		metadata["task_action"] = taskAction
	}
	for _, key := range []string{"thinking_level", "regenerate_from_message_id", "edit_message_id"} {
		if value, ok := msg.Payload[key].(string); ok && strings.TrimSpace(value) != "" {
			metadata[key] = strings.TrimSpace(value)
		}
	}

	logger.DebugCF("pico", "Received message", map[string]any{
		"session_id":    sessionID,
		"content_bytes": len(content),
		"media":         len(media),
	})

	sender := bus.SenderInfo{
		Platform:    "pico",
		PlatformID:  senderID,
		CanonicalID: identity.BuildCanonicalID("pico", senderID),
	}

	if !c.IsAllowedSender(sender) {
		_ = pc.writeJSON(newErrorWithPayload("sender_not_allowed", "sender is not allowed", map[string]any{"request_id": msg.ID}))
		return
	}

	inboundCtx := bus.InboundContext{
		Channel:   c.Name(),
		ChatID:    chatID,
		ChatType:  "direct",
		SenderID:  senderID,
		MessageID: msg.ID,
		Raw:       metadata,
	}

	requestID := strings.TrimSpace(msg.ID)
	if requestID == "" {
		requestID = uuid.NewString()
	}
	inboundCtx.MessageID = requestID
	inbound := bus.NormalizeInboundMessage(bus.InboundMessage{
		Context: inboundCtx, Sender: sender, Content: content, Media: media, Attachments: attachments,
		SessionKey: targetSessionKey,
		MediaScope: channels.BuildMediaScope(c.Name(), chatID, requestID),
	})
	if targetSessionKey == "" &&
		(strings.TrimSpace(regenerateID) != "" || strings.TrimSpace(editID) != "" || taskAction == "resume_answer") &&
		c.sessionBusy != nil && c.sessionBusy(sessionID) {
		status, err := inbox.PicoInboundStatus(c.ctx, c.Name(), sessionID, requestID)
		if err != nil {
			_ = pc.writeJSON(newErrorWithPayload("send_failed", err.Error(), map[string]any{"request_id": msg.ID}))
			return
		}
		if status != "" {
			c.writeMessageAck(pc, msg.ID, strings.TrimSpace(editID), status)
			return
		}
		pc.writeJSON(newErrorWithPayload("session_busy", "stop the active task before editing or regenerating an answer", map[string]any{
			"request_id": msg.ID,
		}))
		return
	}
	status, err := inbox.QueuePicoInbound(c.ctx, sessionID, requestID, inbound)
	if errors.Is(err, memory.ErrChatProjectNotFound) {
		_ = pc.writeJSON(newErrorWithPayload("project_not_found", "project no longer exists", map[string]any{"request_id": msg.ID}))
		return
	}
	if err != nil {
		_ = pc.writeJSON(newErrorWithPayload("send_failed", err.Error(), map[string]any{"request_id": msg.ID}))
		return
	}
	c.writeMessageAck(pc, msg.ID, strings.TrimSpace(editID), status)
	c.wakeInbox()
}

func (c *PicoChannel) writeMessageAck(pc *picoConn, requestID, targetID, status string) {
	if requestID == "" || pc == nil || pc.conn == nil {
		return
	}
	ack := newMessage(TypeMessageAck, map[string]any{
		"request_id":        requestID,
		"target_message_id": targetID,
		"status":            status,
	})
	ack.ID = requestID
	ack.SessionID = pc.sessionID
	_ = pc.writeJSON(ack)
}
