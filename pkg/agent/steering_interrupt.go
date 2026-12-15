package agent

import (
	"context"
	"fmt"
	"strings"

	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/media"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tools"
)

func (al *AgentLoop) Continue(ctx context.Context, sessionKey, channel, chatID string) (string, error) {
	// Claim the session with a unique placeholder to prevent a TOCTOU race where two
	// concurrent Continue calls for the same session both pass the active-turn
	// check and create parallel turns. The placeholder is replaced by the real
	// turnState inside continueWithSteeringMessages → runAgentLoop → registerActiveTurn.
	placeholder := &turnState{
		turnID:    "pending-continue-" + sessionKey + "-" + fmt.Sprintf("%d", al.turnSeq.Add(1)),
		lifecycle: newTurnLifecycleAt(TurnPhaseSetup),
	}
	if _, loaded := al.activeTurnStates.LoadOrStore(sessionKey, placeholder); loaded {
		if active := al.GetActiveTurnBySession(sessionKey); active != nil {
			return "", fmt.Errorf("turn %s is still active for session %q", active.TurnID, sessionKey)
		}
		// Another Continue just claimed the slot; let it handle the steering.
		return "", nil
	}

	if err := al.ensureHooksInitialized(ctx); err != nil {
		al.activeTurnStates.Delete(sessionKey)
		return "", err
	}
	if err := al.ensureMCPInitialized(ctx); err != nil {
		al.activeTurnStates.Delete(sessionKey)
		return "", err
	}

	steeringMsgs := al.dequeueSteeringMessagesForScopeWithFallback(sessionKey)
	defer releaseSteeringReceipts(steeringMsgs)
	if len(steeringMsgs) == 0 && al.followUpQueue != nil {
		steeringMsgs = al.followUpQueue.dequeueScopeWithFallback(sessionKey)
	}
	mediaStore := al.runtimeSnapshot().mediaStore
	defer func() {
		for _, msg := range steeringMsgs {
			media.Unpin(mediaStore, msg.Media)
		}
	}()
	if len(steeringMsgs) == 0 {
		al.activeTurnStates.Delete(sessionKey)
		return "", nil
	}

	runtime, release := al.retainRuntime()
	defer release()
	agent := al.agentForSessionWithRuntime(sessionKey, runtime)
	if agent == nil {
		al.activeTurnStates.Delete(sessionKey)
		return "", fmt.Errorf("no agent available for session %q", sessionKey)
	}

	if tool, ok := agent.Tools.Get("message"); ok {
		if resetter, ok := tool.(interface{ ResetSentInRound(sessionKey string) }); ok {
			resetter.ResetSentInRound(sessionKey)
		}
	}

	var scope *session.SessionScope
	if metaStore, ok := agent.Sessions.(session.MetadataAwareSessionStore); ok {
		scope = metaStore.GetSessionScope(sessionKey)
	}

	return al.continueWithSteeringMessages(ctx, runtime, agent, sessionKey, channel, chatID, scope, steeringMsgs)
}

func (al *AgentLoop) InterruptGraceful(hint string) error {
	ts, unique := al.getSoleActiveTurnState()
	if !unique {
		return fmt.Errorf("multiple turns are active; use InterruptGracefulForSession with a session key")
	}
	if ts == nil {
		return fmt.Errorf("no active turn")
	}
	return al.InterruptGracefulForSession(ts.sessionKey, hint)
}

// InterruptGracefulForSession requests a graceful stop for a specific session.
func (al *AgentLoop) InterruptGracefulForSession(sessionKey, hint string) error {
	sessionKey = strings.TrimSpace(sessionKey)
	if sessionKey == "" {
		return fmt.Errorf("session key is required")
	}
	ts := al.getActiveTurnState(sessionKey)
	if ts == nil {
		return fmt.Errorf("no active turn for session %s", sessionKey)
	}
	if strings.HasPrefix(ts.turnID, pendingTurnPrefix) {
		return fmt.Errorf("turn is still initializing for session %s", sessionKey)
	}
	if !ts.requestGracefulInterrupt(hint) {
		return fmt.Errorf("turn %s cannot accept graceful interrupt", ts.turnID)
	}
	ts.setEndReason(TurnEndReasonUserInterrupted)

	al.emitEvent(
		runtimeevents.KindAgentInterruptReceived,
		ts.eventMeta("InterruptGraceful", "turn.interrupt.received"),
		InterruptReceivedPayload{
			Kind:    InterruptKindGraceful,
			HintLen: len(hint),
		},
	)

	return nil
}

// InterruptHard aborts an arbitrary active turn. In parallel mode this may
// target the wrong session. Prefer HardAbort(sessionKey) instead.
//
// Deprecated: Use HardAbort(sessionKey) for session-safe aborts.
func (al *AgentLoop) InterruptHard() error {
	ts := al.getAnyActiveTurnState()
	if ts == nil {
		return fmt.Errorf("no active turn")
	}
	if strings.HasPrefix(ts.turnID, "pending-") {
		return fmt.Errorf("turn is still initializing for session %s", ts.sessionKey)
	}
	if !ts.requestHardAbort() {
		return fmt.Errorf("turn %s is already aborting", ts.turnID)
	}

	al.emitEvent(
		runtimeevents.KindAgentInterruptReceived,
		ts.eventMeta("InterruptHard", "turn.interrupt.received"),
		InterruptReceivedPayload{
			Kind: InterruptKindHard,
		},
	)

	return nil
}

// SubTurn Result Polling

// dequeuePendingSubTurnResults drains async completions for a session.
// It is retained for tools and tests that inspect pending background work;
// the turn loop itself consumes results through consumeAsyncDeliveries.
func (al *AgentLoop) dequeuePendingSubTurnResults(sessionKey string) []*tools.ToolResult {
	tsInterface, ok := al.activeTurnStates.Load(sessionKey)
	if !ok {
		return nil
	}
	ts, ok := tsInterface.(*turnState)
	if !ok {
		return nil
	}

	deliveries := ts.drainAsyncDeliveries()
	if len(deliveries) == 0 {
		return nil
	}
	results := make([]*tools.ToolResult, 0, len(deliveries))
	for _, delivery := range deliveries {
		if delivery.Result != nil {
			results = append(results, delivery.Result)
		}
	}
	return results
}

// Hard Abort

// HardAbort immediately cancels the running agent loop for the given session,
// cascading the cancellation to all child SubTurns. This is a destructive operation
// that terminates execution without waiting for graceful cleanup.
//
// Use this when the user explicitly requests immediate termination (e.g., "stop now", "abort").
// For graceful interruption that allows the agent to finish the current tool and summarize,
// use Steer() instead.
func (al *AgentLoop) HardAbort(sessionKey string) error {
	tsInterface, ok := al.activeTurnStates.Load(sessionKey)
	if !ok {
		return fmt.Errorf("no active turn state found for session %s", sessionKey)
	}

	ts, ok := tsInterface.(*turnState)
	if !ok {
		return fmt.Errorf("invalid turn state type for session %s", sessionKey)
	}

	if strings.HasPrefix(ts.turnID, "pending-") {
		return fmt.Errorf("turn is still initializing for session %s", sessionKey)
	}

	logger.InfoCF("agent", "Hard abort triggered", map[string]any{
		"session_key":            sessionKey,
		"turn_id":                ts.turnID,
		"depth":                  ts.depth,
		"initial_history_length": ts.initialHistoryLength,
	})

	// Cancel the active provider/tool turn contexts immediately so long-running
	// execution stops as soon as possible on the root turn.
	if ts.requestHardAbort() {
		al.emitEvent(runtimeevents.KindAgentInterruptReceived,
			ts.eventMeta("HardAbort", "turn.interrupt.received"),
			InterruptReceivedPayload{Kind: InterruptKindHard})
	}

	// Cancel child turns before the root finalizes its retained history.
	ts.Finish(true)

	return nil
}

// Follow-Up Injection

// InjectFollowUp enqueues a message to be automatically processed after the current
// turn completes. Unlike Steer(), which interrupts the current execution, InjectFollowUp
// waits for the current turn to finish naturally before processing the message.
//
// This is useful for:
// - Automated workflows that need to chain multiple turns
// - Background tasks that should run after the main task completes
// - Scheduled follow-up actions
//
// The message will be processed via Continue() when the agent becomes idle.
func (al *AgentLoop) InjectFollowUp(msg providers.Message) error {
	ts, unique := al.getSoleActiveTurnState()
	if !unique {
		return fmt.Errorf("multiple turns are active; use InjectFollowUpForSession with a session key")
	}
	scope := ""
	if ts != nil {
		scope = ts.sessionKey
	}
	return al.enqueueFollowUp(scope, msg)
}

// InjectFollowUpForSession queues work for Continue without steering a live turn.
func (al *AgentLoop) InjectFollowUpForSession(sessionKey string, msg providers.Message) error {
	if strings.TrimSpace(sessionKey) == "" {
		return fmt.Errorf("session key is required")
	}
	return al.enqueueFollowUp(strings.TrimSpace(sessionKey), msg)
}

func (al *AgentLoop) enqueueFollowUp(scope string, msg providers.Message) error {
	if al.followUpQueue == nil {
		return fmt.Errorf("follow-up queue is not initialized")
	}
	msg = steeringPromptMessage(msg)
	mediaStore := al.runtimeSnapshot().mediaStore
	media.Pin(mediaStore, msg.Media)
	if err := al.followUpQueue.pushScope(scope, msg); err != nil {
		media.Unpin(mediaStore, msg.Media)
		return err
	}
	return nil
}

// API Aliases for Design Document Compatibility

// InjectSteering is an alias for Steer() to match the design document naming.
// It injects a steering message into the currently running agent loop.
func (al *AgentLoop) InjectSteering(msg providers.Message) error {
	return al.Steer(msg)
}
