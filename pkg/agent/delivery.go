package agent

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

const (
	deliveryStatusQueued        = "queued"
	deliveryStatusDispatching   = "dispatching"
	deliveryStatusUnknown       = "delivery_unknown"
	deliveryStatusStreaming     = "streaming"
	deliveryStatusDeliveredBus  = "delivered_to_bus"
	deliveryStatusAcknowledged  = "acknowledged"
	deliveryStatusDeliveredTool = "delivered_by_tool"
	deliveryStatusFailed        = "failed"
	deliveryStatusDeadLetter    = "dead_letter"

	deliveryOutboxLimit    = 200
	deliveryMaxAttempts    = 8
	deliveryLeaseDuration  = 30 * time.Second
	deliveryAckGracePeriod = 12 * time.Second
	deliveryRetryInterval  = 3 * time.Second

	metadataKeyDeliveryID = "delivery_id"
)

var platformDeliveryOwner = uuid.NewString()

type deliveryLocation struct {
	agentID    string
	sessionKey string
}

type deliveryCheckpointLock struct {
	mu   sync.Mutex
	refs int
}

func (al *AgentLoop) lockDeliveryCheckpoint(sessionKey string) func() {
	al.deliveryLocksMu.Lock()
	if al.deliveryLocks == nil {
		al.deliveryLocks = make(map[string]*deliveryCheckpointLock)
	}
	lock := al.deliveryLocks[sessionKey]
	if lock == nil {
		lock = &deliveryCheckpointLock{}
		al.deliveryLocks[sessionKey] = lock
	}
	lock.refs++
	al.deliveryLocksMu.Unlock()

	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()

		al.deliveryLocksMu.Lock()
		lock.refs--
		if lock.refs == 0 {
			delete(al.deliveryLocks, sessionKey)
		}
		al.deliveryLocksMu.Unlock()
	}
}

func (al *AgentLoop) setTurnDelivery(sessionKey string, delivery session.TurnDelivery) error {
	if al == nil || sessionKey == "" {
		return nil
	}
	agent := al.agentForSession(sessionKey)
	if agent == nil {
		return nil
	}
	store, ok := agent.Sessions.(session.TurnCheckpointStore)
	if !ok {
		return nil
	}
	now := time.Now().UTC()
	if delivery.CreatedAt.IsZero() {
		delivery.CreatedAt = now
	}
	delivery.UpdatedAt = now
	var previous []session.TurnDelivery
	var updated []session.TurnDelivery
	if err := al.updateTurnCheckpoint(store, sessionKey, func(checkpoint *session.TurnCheckpoint) error {
		previous = checkpointDeliveries(*checkpoint)
		for _, prior := range previous {
			if prior.ID == delivery.ID && prior.RequiresAck && prior.Status == deliveryStatusAcknowledged {
				delivery.Status = prior.Status
				delivery.AcknowledgedAt = prior.AcknowledgedAt
				delivery.LastError = ""
				delivery.NextAttemptAt = nil
				delivery.LeaseUntil = nil
				break
			}
		}
		checkpoint.Deliveries = upsertTurnDelivery(checkpoint.Deliveries, delivery)
		checkpoint.Delivery = &delivery
		updated = checkpoint.Deliveries
		return nil
	}); err != nil {
		return err
	}
	if delivery.ID != "" {
		al.deliveryLocations.Store(delivery.ID, deliveryLocation{
			agentID:    agent.ID,
			sessionKey: sessionKey,
		})
	}
	for _, prior := range previous {
		if prior.ID != "" && !containsDelivery(updated, prior.ID) {
			al.deliveryLocations.Delete(prior.ID)
		}
	}
	return nil
}

func upsertTurnDelivery(deliveries []session.TurnDelivery, delivery session.TurnDelivery) []session.TurnDelivery {
	for i := range deliveries {
		if deliveries[i].ID == delivery.ID {
			deliveries[i] = delivery
			return deliveries
		}
	}
	deliveries = append(deliveries, delivery)
	for overflow := len(deliveries) - deliveryOutboxLimit; overflow > 0; overflow-- {
		// Never evict a platform delivery that could still be claimed.
		removable := -1
		for i, item := range deliveries {
			if !item.PlatformTracked || (item.Status != deliveryStatusQueued && item.Status != deliveryStatusDispatching) {
				removable = i
				break
			}
		}
		if removable < 0 {
			break
		}
		kept := append([]session.TurnDelivery(nil), deliveries[:removable]...)
		deliveries = append(kept, deliveries[removable+1:]...)
	}
	return deliveries
}

func checkpointDeliveries(checkpoint session.TurnCheckpoint) []session.TurnDelivery {
	if len(checkpoint.Deliveries) > 0 {
		return checkpoint.Deliveries
	}
	if checkpoint.Delivery != nil && checkpoint.Delivery.ID != "" {
		return []session.TurnDelivery{*checkpoint.Delivery}
	}
	return nil
}

func containsDelivery(deliveries []session.TurnDelivery, deliveryID string) bool {
	for _, delivery := range deliveries {
		if delivery.ID == deliveryID {
			return true
		}
	}
	return false
}

func (al *AgentLoop) publishTrackedResponse(
	ctx context.Context,
	destination bus.InboundContext,
	sessionKey, response string,
	usage *bus.ContextUsage,
) error {
	if response == "" {
		return nil
	}
	msg := bus.OutboundMessage{
		Context:      destination,
		SessionKey:   sessionKey,
		Content:      response,
		ContextUsage: usage,
	}
	if agent := al.agentForSession(sessionKey); agent != nil && agent.Sessions != nil {
		history, err := session.HistoryChecked(agent.Sessions, sessionKey)
		if err != nil {
			return err
		}
		if len(history) > 0 {
			last := history[len(history)-1]
			if last.Role == "assistant" && last.Content == response {
				msg.ID = last.ID
			}
		}
	}
	return al.publishTrackedOutbound(ctx, sessionKey, msg)
}

func (al *AgentLoop) publishTrackedOutbound(ctx context.Context, sessionKey string, msg bus.OutboundMessage) error {
	if msg.Content == "" {
		return nil
	}
	agentID := strings.TrimSpace(msg.AgentID)
	if agentID == "" {
		if agent := al.agentForSession(sessionKey); agent != nil {
			agentID = agent.ID
		}
	}
	if err := al.ensureExternalDeliveryAllowed(agentID, msg.Context.Channel); err != nil {
		return err
	}
	if msg.AuthorType == "" {
		msg.AuthorType = deliveryAuthorType(al.runtimeSnapshot().cfg, msg.Context.Channel, agentID)
		msg.AuthorID = agentID
	}
	msg = bus.NormalizeOutboundMessage(msg)
	now := time.Now().UTC()
	delivery := turnDeliveryFromOutbound(msg)
	delivery.Status = deliveryStatusQueued
	delivery.CreatedAt = now
	if al.tracksPlatformDelivery(sessionKey, msg.Context.Channel) {
		delivery.PlatformTracked = true
		msg.SessionKey = sessionKey
		delivery.Attempts = 1
		next := now.Add(deliveryLeaseDuration)
		delivery.NextAttemptAt = &next
	}
	if err := al.setTurnDelivery(sessionKey, delivery); err != nil {
		return fmt.Errorf("persist queued delivery: %w", err)
	}
	markTrackedDelivery(&msg, delivery)
	if msg.Context.Raw[metadataKeyOutboundKind] == "" {
		markFinalOutbound(&msg)
	}
	if delivery.PlatformTracked {
		return al.bus.PublishOutbound(ctx, msg)
	}
	if err := al.bus.PublishOutbound(ctx, msg); err != nil {
		delivery.Status = deliveryStatusFailed
		delivery.Attempts = 1
		delivery.LastError = err.Error()
		delivery.NextAttemptAt = nil
		if persistErr := al.setTurnDelivery(sessionKey, delivery); persistErr != nil {
			return fmt.Errorf("publish final response: %v (persist failure: %w)", err, persistErr)
		}
		return fmt.Errorf("publish final response: %w", err)
	}
	delivery.Status = deliveryStatusDeliveredBus
	delivery.Attempts = 1
	if delivery.RequiresAck {
		nextAttempt := now.Add(deliveryAckGracePeriod)
		leaseUntil := now.Add(deliveryLeaseDuration)
		delivery.NextAttemptAt = &nextAttempt
		delivery.LeaseUntil = &leaseUntil
	} else {
		acknowledgedAt := now
		delivery.Status = deliveryStatusAcknowledged
		delivery.AcknowledgedAt = &acknowledgedAt
	}
	if err := al.setTurnDelivery(sessionKey, delivery); err != nil {
		return fmt.Errorf("mark response delivered: %w", err)
	}
	return nil
}

func (al *AgentLoop) ensureExternalDeliveryAllowed(agentID, channel string) error {
	if !bus.IsExternalMessagingChannel(channel) {
		return nil
	}
	if isMainBotAgent(al.runtimeSnapshot().cfg, agentID) {
		return nil
	}
	return fmt.Errorf("agent %q cannot deliver to external channel %q", agentID, channel)
}

func turnDeliveryFromOutbound(msg bus.OutboundMessage) session.TurnDelivery {
	if msg.ID == "" {
		msg.ID = "delivery-" + uuid.NewString()
	}
	return session.TurnDelivery{
		ID:           msg.ID,
		MessageID:    msg.ID,
		Status:       deliveryStatusQueued,
		Channel:      msg.Context.Channel,
		ChatID:       msg.Context.ChatID,
		AgentID:      msg.AgentID,
		Context:      cloneInboundContext(&msg.Context),
		Scope:        cloneOutboundScope(msg.Scope),
		Content:      msg.Content,
		ContextUsage: cloneContextUsage(msg.ContextUsage),
		RequiresAck:  msg.Context.Channel == "pico",
	}
}

func cloneOutboundScope(scope *bus.OutboundScope) *bus.OutboundScope {
	if scope == nil {
		return nil
	}
	cloned := *scope
	cloned.Dimensions = append([]string(nil), scope.Dimensions...)
	if len(scope.Values) > 0 {
		cloned.Values = cloneStringMap(scope.Values)
	}
	return &cloned
}

func cloneContextUsage(usage *bus.ContextUsage) *bus.ContextUsage {
	if usage == nil {
		return nil
	}
	cloned := *usage
	return &cloned
}

func outboundFromTurnDelivery(sessionKey string, delivery session.TurnDelivery) bus.OutboundMessage {
	contextValue := bus.NewOutboundContext(delivery.Channel, delivery.ChatID, "")
	if delivery.Context != nil {
		contextValue = *cloneInboundContext(delivery.Context)
	}
	messageID := strings.TrimSpace(delivery.MessageID)
	if messageID == "" {
		// Deliveries persisted before MessageID existed still need a stable key
		// across outbox retries and process restarts.
		messageID = delivery.ID
	}
	return bus.OutboundMessage{
		ID:           messageID,
		Channel:      contextValue.Channel,
		ChatID:       contextValue.ChatID,
		Context:      contextValue,
		AgentID:      delivery.AgentID,
		SessionKey:   sessionKey,
		Scope:        cloneOutboundScope(delivery.Scope),
		Content:      delivery.Content,
		ContextUsage: cloneContextUsage(delivery.ContextUsage),
	}
}

func (al *AgentLoop) prepareStreamingDelivery(ts *turnState) session.TurnDelivery {
	msg := outboundMessageForTurn(ts, "")
	if ts.channel == "pico" {
		msg.ID = assistantResponseID(ts, nil)
	}
	msg = bus.NormalizeOutboundMessage(msg)
	delivery := turnDeliveryFromOutbound(msg)
	delivery.Status = deliveryStatusStreaming
	if err := al.setTurnDelivery(ts.sessionKey, delivery); err != nil {
		logger.WarnCF("agent", "Failed to persist streaming delivery", map[string]any{
			"session_key": ts.sessionKey, "delivery_id": delivery.ID, "error": err.Error(),
		})
	}
	return delivery
}

func (al *AgentLoop) completeStreamingDelivery(
	sessionKey string,
	delivery session.TurnDelivery,
	content string,
	contextUsage *bus.ContextUsage,
	visible bool,
) error {
	now := time.Now().UTC()
	delivery.Content = content
	delivery.ContextUsage = cloneContextUsage(contextUsage)
	delivery.Attempts = 1
	delivery.UpdatedAt = now
	if !visible {
		delivery.Status = deliveryStatusFailed
		delivery.LastError = "streamed final message was not delivered"
		delivery.NextAttemptAt = &now
		delivery.LeaseUntil = nil
	} else {
		delivery.Status = deliveryStatusDeliveredBus
		delivery.LastError = ""
		if delivery.RequiresAck {
			nextAttempt := now.Add(deliveryAckGracePeriod)
			leaseUntil := now.Add(deliveryLeaseDuration)
			delivery.NextAttemptAt = &nextAttempt
			delivery.LeaseUntil = &leaseUntil
		} else {
			delivery.Status = deliveryStatusAcknowledged
			delivery.AcknowledgedAt = &now
			delivery.NextAttemptAt = nil
			delivery.LeaseUntil = nil
		}
	}
	return al.setTurnDelivery(sessionKey, delivery)
}

func (al *AgentLoop) stageStreamingDelivery(
	sessionKey string,
	delivery *session.TurnDelivery,
	content string,
	contextUsage *bus.ContextUsage,
) error {
	delivery.Content = content
	delivery.ContextUsage = cloneContextUsage(contextUsage)
	leaseUntil := time.Now().UTC().Add(deliveryLeaseDuration)
	delivery.LeaseUntil = &leaseUntil
	return al.setTurnDelivery(sessionKey, *delivery)
}

func (al *AgentLoop) failStreamingDelivery(sessionKey string, delivery session.TurnDelivery, streamErr error) {
	now := time.Now().UTC()
	delivery.Status = deliveryStatusFailed
	delivery.Attempts = 1
	if streamErr != nil {
		delivery.LastError = streamErr.Error()
	}
	delivery.NextAttemptAt = nil
	delivery.LeaseUntil = nil
	delivery.UpdatedAt = now
	if err := al.setTurnDelivery(sessionKey, delivery); err != nil {
		logger.WarnCF("agent", "Failed to persist failed streaming delivery", map[string]any{
			"session_key": sessionKey, "delivery_id": delivery.ID, "error": err.Error(),
		})
	}
}

func (al *AgentLoop) discardDelivery(sessionKey, deliveryID string) {
	if al == nil || sessionKey == "" || deliveryID == "" {
		return
	}
	agent := al.agentForSession(sessionKey)
	if agent == nil {
		return
	}
	store, ok := agent.Sessions.(session.TurnCheckpointStore)
	if !ok {
		return
	}
	_ = al.updateTurnCheckpoint(store, sessionKey, func(checkpoint *session.TurnCheckpoint) error {
		deliveries := checkpointDeliveries(*checkpoint)
		kept := deliveries[:0]
		for _, delivery := range deliveries {
			if delivery.ID != deliveryID {
				kept = append(kept, delivery)
			}
		}
		checkpoint.Deliveries = kept
		if checkpoint.Delivery != nil && checkpoint.Delivery.ID == deliveryID {
			checkpoint.Delivery = nil
		}
		return nil
	})
	al.deliveryLocations.Delete(deliveryID)
}

func markTrackedDelivery(msg *bus.OutboundMessage, delivery session.TurnDelivery) {
	if msg == nil || delivery.ID == "" {
		return
	}
	if msg.Context.Raw == nil {
		msg.Context.Raw = make(map[string]string, 2)
	}
	msg.Context.Raw[metadataKeyDeliveryID] = delivery.ID
	if delivery.PlatformTracked {
		msg.Context.Raw[bus.MetadataPlatformDelivery] = delivery.ID
	}
}
