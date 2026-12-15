package agent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func (al *AgentLoop) runDeliveryOutbox(ctx context.Context) {
	al.retryPendingDelivery(ctx)
	ticker := time.NewTicker(deliveryRetryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			al.retryPendingDelivery(ctx)
		}
	}
}

func (al *AgentLoop) retryPendingDelivery(ctx context.Context) {
	if al == nil || al.bus == nil {
		return
	}
	runtime, release := al.retainRuntime()
	defer release()
	registry := runtime.registry
	if registry == nil {
		return
	}
	for _, agentID := range registry.ListAgentIDs() {
		agent, ok := registry.GetAgent(agentID)
		if !ok || agent == nil {
			continue
		}
		store, ok := agent.Sessions.(session.TurnCheckpointStore)
		if !ok {
			continue
		}
		var keys []string
		if scheduled, ok := agent.Sessions.(interface {
			DueDeliverySessions(context.Context, time.Time) ([]string, error)
		}); ok {
			var err error
			keys, err = scheduled.DueDeliverySessions(ctx, time.Now())
			if err != nil {
				if ctx.Err() == nil {
					logger.Warnf("query pending deliveries: %v", err)
				}
				continue
			}
		} else {
			keys = agent.Sessions.ListSessions()
		}
		for _, sessionKey := range keys {
			if ctx.Err() != nil {
				return
			}
			checkpoint, err := store.GetTurnCheckpoint(sessionKey)
			if err != nil {
				continue
			}
			for _, candidate := range checkpointDeliveries(checkpoint) {
				if candidate.PlatformTracked {
					al.retryPlatformDelivery(ctx, sessionKey, candidate)
					continue
				}
				if candidate.Status == deliveryStatusStreaming {
					if candidate.LeaseUntil != nil && candidate.LeaseUntil.After(time.Now().UTC()) {
						continue
					}
					candidate = reconcileInterruptedStreamingDelivery(candidate, time.Now().UTC())
					if err := al.setTurnDelivery(sessionKey, candidate); err != nil {
						logger.WarnCF("agent", "Failed to reconcile interrupted streaming delivery", map[string]any{
							"session_key": sessionKey, "delivery_id": candidate.ID, "error": err.Error(),
						})
						continue
					}
				}
				if !deliveryNeedsDispatch(candidate, time.Now().UTC()) {
					continue
				}
				delivery := candidate
				if delivery.Content == "" || delivery.Channel == "" || delivery.ChatID == "" {
					continue
				}
				attempt := delivery.Attempts + 1
				if attempt > deliveryMaxAttempts {
					deadLetteredAt := time.Now().UTC()
					delivery.Status = deliveryStatusDeadLetter
					delivery.DeadLetteredAt = &deadLetteredAt
					delivery.NextAttemptAt = nil
					delivery.LeaseUntil = nil
					_ = al.setTurnDelivery(sessionKey, delivery)
					continue
				}
				retryCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				msg := outboundFromTurnDelivery(sessionKey, delivery)
				markTrackedDelivery(&msg, delivery)
				if msg.Context.Raw[metadataKeyOutboundKind] == "" {
					markFinalOutbound(&msg)
				}
				err = al.bus.PublishOutbound(retryCtx, msg)
				cancel()
				now := time.Now().UTC()
				delivery.Attempts = attempt
				if err == nil {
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
				} else {
					delivery.Status = deliveryStatusFailed
					delivery.LastError = err.Error()
					nextAttempt := now.Add(time.Duration(attempt) * time.Second)
					delivery.NextAttemptAt = &nextAttempt
					delivery.LeaseUntil = nil
					if attempt >= deliveryMaxAttempts {
						delivery.Status = deliveryStatusDeadLetter
						delivery.DeadLetteredAt = &now
						delivery.NextAttemptAt = nil
					}
				}
				if persistErr := al.setTurnDelivery(sessionKey, delivery); persistErr != nil {
					logger.WarnCF("agent", "Failed to persist delivery retry", map[string]any{
						"session_key": sessionKey, "delivery_id": delivery.ID, "error": persistErr.Error(),
					})
				}
				if err != nil {
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Duration(attempt) * time.Second):
					}
				}
			}
		}
	}
}

// reconcileInterruptedStreamingDelivery repairs a checkpoint left in the
// transient streaming state by a process exit. A completed payload can be
// retried with its original delivery ID; a partial payload cannot be finalized
// safely and is moved to the dead letter queue for inspection.
func reconcileInterruptedStreamingDelivery(delivery session.TurnDelivery, now time.Time) session.TurnDelivery {
	delivery.LeaseUntil = nil
	delivery.UpdatedAt = now
	if strings.TrimSpace(delivery.Content) == "" {
		delivery.Status = deliveryStatusDeadLetter
		delivery.LastError = "streaming delivery interrupted before final content was persisted"
		delivery.NextAttemptAt = nil
		delivery.DeadLetteredAt = &now
		return delivery
	}
	delivery.Status = deliveryStatusFailed
	delivery.LastError = "streaming delivery interrupted after final content was persisted"
	delivery.NextAttemptAt = &now
	return delivery
}

func deliveryNeedsDispatch(delivery session.TurnDelivery, now time.Time) bool {
	switch delivery.Status {
	case deliveryStatusQueued, deliveryStatusFailed:
		return delivery.NextAttemptAt == nil || !delivery.NextAttemptAt.After(now)
	case deliveryStatusDeliveredBus:
		if !delivery.RequiresAck {
			return false
		}
		if delivery.LeaseUntil != nil && delivery.LeaseUntil.After(now) {
			return false
		}
		return delivery.NextAttemptAt == nil || !delivery.NextAttemptAt.After(now)
	default:
		return false
	}
}

func (al *AgentLoop) AcknowledgeDelivery(ctx context.Context, channel, chatID, deliveryID string) error {
	if al == nil || deliveryID == "" {
		return fmt.Errorf("delivery id is required")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	runtime, release := al.retainRuntime()
	defer release()
	registry := runtime.registry
	if registry == nil {
		return fmt.Errorf("agent registry is unavailable")
	}
	if location, ok := al.deliveryLocations.Load(deliveryID); ok {
		loc, valid := location.(deliveryLocation)
		if valid {
			if acknowledged, err := al.acknowledgeDeliveryAt(
				loc.sessionKey,
				deliveryID,
				channel,
				chatID,
			); acknowledged || err != nil {
				return err
			}
			al.deliveryLocations.Delete(deliveryID)
		}
	}
	for _, agentID := range registry.ListAgentIDs() {
		agent, ok := registry.GetAgent(agentID)
		if !ok || agent == nil {
			continue
		}
		store, ok := agent.Sessions.(session.TurnCheckpointStore)
		if !ok {
			continue
		}
		for _, sessionKey := range agent.Sessions.ListSessions() {
			checkpoint, err := store.GetTurnCheckpoint(sessionKey)
			if err != nil {
				continue
			}
			for _, candidate := range checkpointDeliveries(checkpoint) {
				if candidate.ID != deliveryID {
					continue
				}
				al.deliveryLocations.Store(deliveryID, deliveryLocation{
					agentID:    agent.ID,
					sessionKey: sessionKey,
				})
				_, err := al.acknowledgeDeliveryAt(sessionKey, deliveryID, channel, chatID)
				return err
			}
		}
	}
	return fmt.Errorf("delivery %s not found", deliveryID)
}

func (al *AgentLoop) acknowledgeDeliveryAt(
	sessionKey, deliveryID, channel, chatID string,
) (bool, error) {
	agent := al.agentForSession(sessionKey)
	if agent == nil {
		return false, nil
	}
	store, ok := agent.Sessions.(session.TurnCheckpointStore)
	if !ok {
		return false, nil
	}
	unlock := al.lockDeliveryCheckpoint(sessionKey)
	defer unlock()
	checkpoint, err := store.GetTurnCheckpoint(sessionKey)
	if err != nil {
		return false, err
	}
	for _, candidate := range checkpointDeliveries(checkpoint) {
		if candidate.ID != deliveryID {
			continue
		}
		if channel != "" && candidate.Channel != channel {
			return true, fmt.Errorf("delivery %s belongs to channel %s", deliveryID, candidate.Channel)
		}
		if chatID != "" && candidate.ChatID != chatID {
			return true, fmt.Errorf("delivery %s belongs to chat %s", deliveryID, candidate.ChatID)
		}
		if candidate.Status == deliveryStatusAcknowledged {
			return true, nil
		}
		now := time.Now().UTC()
		candidate.Status = deliveryStatusAcknowledged
		candidate.AcknowledgedAt = &now
		candidate.NextAttemptAt = nil
		candidate.LeaseUntil = nil
		candidate.LastError = ""
		candidate.UpdatedAt = now
		checkpoint.Deliveries = upsertTurnDelivery(checkpoint.Deliveries, candidate)
		if checkpoint.Delivery != nil && checkpoint.Delivery.ID == deliveryID {
			checkpoint.Delivery = &candidate
		}
		return true, store.SetTurnCheckpoint(sessionKey, checkpoint)
	}
	return false, nil
}
