package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/biaobiaobiao108/gogoclaw/pkg/delegation"
)

type inboxActionError struct {
	status int
	err    error
}

func (e *inboxActionError) Error() string { return e.err.Error() }

func (h *Handler) handleInboxAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID      string `json:"id"`
		Version string `json:"version"`
		Action  string `json:"action"`
	}
	if !decodeControlJSON(w, r, &body) {
		return
	}
	body.Action = strings.ToLower(strings.TrimSpace(body.Action))
	if body.ID == "" || body.Version == "" || body.Action == "" {
		http.Error(w, "inbox item, version, and action are required", http.StatusBadRequest)
		return
	}
	current, err := h.loadInboxItems(r.Context())
	if err != nil {
		http.Error(w, "failed to resolve inbox", http.StatusInternalServerError)
		return
	}
	var item *inboxItem
	for i := range current {
		if current[i].ID == body.ID {
			item = &current[i]
			break
		}
	}
	if item == nil || item.Version != body.Version {
		http.Error(w, "inbox item changed; refresh before acting on it", http.StatusConflict)
		return
	}
	switch item.Kind {
	case "approval":
		if body.Action != "approve" && body.Action != "deny" {
			http.Error(w, "approval action must be approve or deny", http.StatusBadRequest)
			return
		}
		if item.SessionID == "" || item.ResourceID == "" {
			http.Error(w, "approval session is unavailable", http.StatusConflict)
			return
		}
		err = h.respondPicoApproval(r.Context(), item.SessionID, item.ResourceID, body.Action == "approve")
	case "interruption":
		if body.Action != "resume" && body.Action != "stop" {
			http.Error(w, "interruption action must be resume or stop", http.StatusBadRequest)
			return
		}
		if item.SessionID == "" {
			http.Error(w, "interrupted session is unavailable", http.StatusConflict)
			return
		}
		taskAction := "stop"
		if body.Action == "resume" {
			taskAction = "resume_answer"
		}
		err = h.sendPicoTaskAction(r.Context(), item.SessionID, taskAction)
	case "work":
		err = h.applyInboxWorkAction(r.Context(), *item, body.Action)
	default:
		http.Error(w, "this inbox item has no server-side action", http.StatusBadRequest)
		return
	}
	if err != nil {
		var actionErr *inboxActionError
		if errors.As(err, &actionErr) {
			http.Error(w, actionErr.err.Error(), actionErr.status)
			return
		}
		http.Error(w, "inbox action failed", http.StatusInternalServerError)
		return
	}
	resourceID := item.ResourceID
	if resourceID == "" {
		resourceID = item.SessionID
	}
	h.recordResourceChange(r.Context(), "work", resourceID, "action")
	h.recordResourceChange(r.Context(), "inbox", item.ID, "action")
	if item.BotID != "" {
		h.recordResourceChange(r.Context(), "bot", item.BotID, "action")
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) applyInboxWorkAction(ctx context.Context, item inboxItem, action string) error {
	switch action {
	case "pause", "resume", "retry", "cancel":
	default:
		return &inboxActionError{status: http.StatusBadRequest, err: fmt.Errorf("unsupported work action %q", action)}
	}
	version, err := parseWorkTaskVersion(item.Version)
	if err != nil {
		return &inboxActionError{status: http.StatusConflict, err: err}
	}
	err = h.withControlService(ctx, func(ctx context.Context, service *delegation.Service) error {
		_, err := service.Action(ctx, item.ResourceID, action, version)
		return err
	})
	if err == nil {
		return nil
	}
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, delegation.ErrVersion), errors.Is(err, delegation.ErrNotReady):
		status = http.StatusConflict
	case errors.Is(err, delegation.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, delegation.ErrInvalid):
		status = http.StatusBadRequest
	}
	return &inboxActionError{status: status, err: err}
}

func parseWorkTaskVersion(version string) (int64, error) {
	parts := strings.SplitN(version, ":", 3)
	if len(parts) != 3 || parts[0] != "task" {
		return 0, fmt.Errorf("work item is missing its task version")
	}
	parsed, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("work item has an invalid task version")
	}
	return parsed, nil
}

func (h *Handler) respondPicoApproval(ctx context.Context, sessionID, approvalID string, approve bool) error {
	payload := map[string]any{
		"approval_id": approvalID,
		"approve":     approve,
		"scope":       "once",
	}
	if !approve {
		payload["reason"] = "denied in inbox"
	}
	err := h.withPicoSocket(ctx, sessionID, func(conn *websocket.Conn) error {
		request := map[string]any{
			"type":    "approval.respond",
			"id":      approvalID,
			"payload": payload,
		}
		if err := conn.WriteJSON(request); err != nil {
			return err
		}
		for {
			var message picoSocketMessage
			if err := conn.ReadJSON(&message); err != nil {
				return err
			}
			switch message.Type {
			case "approval.ack":
				if message.ID == approvalID || stringPayload(message.Payload, "approval_id") == approvalID {
					return nil
				}
			case "error":
				return fmt.Errorf("%s: %s", stringPayload(message.Payload, "code"), stringPayload(message.Payload, "message"))
			}
		}
	})
	if err != nil {
		var actionErr *inboxActionError
		if errors.As(err, &actionErr) {
			return actionErr
		}
		return &inboxActionError{status: http.StatusConflict, err: fmt.Errorf("approval action failed: %w", err)}
	}
	return nil
}

func (h *Handler) sendPicoTaskAction(ctx context.Context, sessionID, taskAction string) error {
	requestID := "inbox-" + uuid.NewString()
	err := h.withPicoSocket(ctx, sessionID, func(conn *websocket.Conn) error {
		request := map[string]any{
			"type": "message.send",
			"id":   requestID,
			"payload": map[string]any{
				"task_action": taskAction,
			},
		}
		if err := conn.WriteJSON(request); err != nil {
			return err
		}
		for {
			var message picoSocketMessage
			if err := conn.ReadJSON(&message); err != nil {
				return err
			}
			switch message.Type {
			case "message.ack":
				if message.ID == requestID || stringPayload(message.Payload, "request_id") == requestID {
					return nil
				}
			case "error":
				return fmt.Errorf("%s: %s", stringPayload(message.Payload, "code"), stringPayload(message.Payload, "message"))
			}
		}
	})
	if err != nil {
		var actionErr *inboxActionError
		if errors.As(err, &actionErr) {
			return actionErr
		}
		return &inboxActionError{status: http.StatusConflict, err: fmt.Errorf("session action failed: %w", err)}
	}
	return nil
}

type picoSocketMessage struct {
	Type    string         `json:"type"`
	ID      string         `json:"id"`
	Payload map[string]any `json:"payload"`
}

func stringPayload(payload map[string]any, key string) string {
	value, _ := payload[key].(string)
	return strings.TrimSpace(value)
}

func (h *Handler) withPicoSocket(ctx context.Context, sessionID string, fn func(*websocket.Conn) error) error {
	if !h.gatewayAvailableForProxy() {
		return &inboxActionError{status: http.StatusServiceUnavailable, err: errors.New("gateway is not running")}
	}
	protocol := picoGatewayProtocol()
	if protocol == "" {
		return &inboxActionError{status: http.StatusServiceUnavailable, err: errors.New("pico token is unavailable")}
	}
	target := h.gatewayProxyURL()
	target.Scheme = "ws"
	target.Path = "/pico/ws"
	query := target.Query()
	query.Set("session_id", sessionID)
	target.RawQuery = query.Encode()
	header := http.Header{}
	header.Set(protocolKey, protocol)

	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	conn, response, err := websocket.DefaultDialer.DialContext(dialCtx, target.String(), header)
	if err != nil {
		if response != nil {
			_ = response.Body.Close()
		}
		return fmt.Errorf("connect gateway: %w", err)
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	return fn(conn)
}
