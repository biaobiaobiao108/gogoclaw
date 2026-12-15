package agent

import (
	"context"
	"fmt"
	"reflect"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
)

func (ts *turnState) snapshot() ActiveTurnInfo {
	ts.mu.RLock()
	lifecycle := ts.lifecycle
	ts.mu.RUnlock()
	phase := TurnPhaseCreated
	var phaseHistory []TurnPhaseTransition
	if lifecycle != nil {
		phase = lifecycle.Phase()
		phaseHistory = lifecycle.History()
	}

	ts.mu.RLock()
	defer ts.mu.RUnlock()
	plan, activities := ts.progress.snapshot()

	return ActiveTurnInfo{
		TurnID:       ts.turnID,
		ReplyTurnID:  ts.opts.ResumeReplyTurnID,
		AgentID:      ts.agentID,
		SessionKey:   ts.sessionKey,
		Channel:      ts.channel,
		ChatID:       ts.chatID,
		UserMessage:  ts.userMessage,
		Phase:        phase,
		Iteration:    ts.iteration,
		StartedAt:    ts.startedAt,
		Depth:        ts.depth,
		ParentTurnID: ts.parentTurnID,
		ChildTurnIDs: append([]string(nil), ts.childTurnIDs...),
		Plan:         plan,
		Activities:   activities,
		PhaseHistory: phaseHistory,
	}
}

// transitionPhase moves the turn through its explicit lifecycle. Invalid
// transitions are implementation bugs; record them on the turn so callers can
// return a useful error instead of silently drifting into a terminal state.
func (ts *turnState) transitionPhase(phase TurnPhase) error {
	if ts == nil {
		return fmt.Errorf("turn state is nil")
	}
	ts.mu.Lock()
	if ts.lifecycle == nil {
		ts.lifecycle = newTurnLifecycle()
	}
	lifecycle := ts.lifecycle
	ts.mu.Unlock()
	return lifecycle.Transition(phase)
}

func (ts *turnState) phaseSnapshot() TurnPhase {
	if ts == nil {
		return TurnPhaseCreated
	}
	ts.mu.RLock()
	lifecycle := ts.lifecycle
	ts.mu.RUnlock()
	if lifecycle == nil {
		return TurnPhaseCreated
	}
	return lifecycle.Phase()
}

func (ts *turnState) phaseHistory() []TurnPhaseTransition {
	if ts == nil {
		return nil
	}
	ts.mu.RLock()
	lifecycle := ts.lifecycle
	ts.mu.RUnlock()
	if lifecycle == nil {
		return nil
	}
	return lifecycle.History()
}

func (ts *turnState) setIteration(iteration int) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.iteration = iteration
}

func (ts *turnState) currentIteration() int {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	return ts.iteration
}

func (ts *turnState) setFinalContent(content string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.finalContent = content
}

func (ts *turnState) finalContentLen() int {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	return len(ts.finalContent)
}

func (ts *turnState) finalContentSnapshot() string {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	return ts.finalContent
}

func (ts *turnState) setTurnCancel(cancel context.CancelFunc) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.turnCancel = cancel
}

func (ts *turnState) setProviderCancel(cancel context.CancelFunc) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.providerCancel = cancel
}

func (ts *turnState) clearProviderCancel(_ context.CancelFunc) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.providerCancel = nil
}

func (ts *turnState) requestGracefulInterrupt(hint string) bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.hardAbort {
		return false
	}
	ts.gracefulInterrupt = true
	ts.gracefulInterruptHint = hint
	return true
}

func (ts *turnState) gracefulInterruptRequested() (bool, string) {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	return ts.gracefulInterrupt && !ts.gracefulTerminalUsed, ts.gracefulInterruptHint
}

func (ts *turnState) markGracefulTerminalUsed() {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.gracefulTerminalUsed = true
}

func (ts *turnState) requestHardAbort() bool {
	ts.mu.Lock()
	if ts.hardAbort {
		ts.mu.Unlock()
		return false
	}
	ts.hardAbort = true
	ts.progress.setEndReason(TurnEndReasonUserInterrupted)
	turnCancel := ts.turnCancel
	providerCancel := ts.providerCancel
	ts.mu.Unlock()

	if providerCancel != nil {
		providerCancel()
	}
	if turnCancel != nil {
		turnCancel()
	}
	return true
}

func (ts *turnState) hardAbortRequested() bool {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	return ts.hardAbort
}

func (ts *turnState) eventMeta(source, tracePath string) HookMeta {
	snap := ts.snapshot()
	return HookMeta{
		AgentID:      snap.AgentID,
		TurnID:       snap.TurnID,
		ParentTurnID: snap.ParentTurnID,
		SessionKey:   snap.SessionKey,
		Iteration:    snap.Iteration,
		Source:       source,
		TracePath:    tracePath,
		turnContext:  cloneTurnContext(ts.turnCtx),
	}
}

func (ts *turnState) recordPersistedMessage(msg providers.Message) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.persistedMessages = append(ts.persistedMessages, msg)
}

func (ts *turnState) persistedMessagesSnapshot() []providers.Message {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	return append([]providers.Message(nil), ts.persistedMessages...)
}

// ingestMessage records a persisted message in the configured context manager.
func (ts *turnState) ingestMessage(ctx context.Context, al *AgentLoop, msg providers.Message) error {
	contextManager := al.runtimeSnapshot().contextManager
	if contextManager == nil {
		return nil
	}
	if err := contextManager.Ingest(ctx, &IngestRequest{
		SessionKey: ts.sessionKey,
		Message:    msg,
	}); err != nil {
		return fmt.Errorf("context manager ingest: %w", err)
	}
	return nil
}

func matchingTurnMessageTail(history, persisted []providers.Message) int {
	maxMatch := min(len(history), len(persisted))
	for size := maxMatch; size > 0; size-- {
		if messageSlicesEquivalent(history[len(history)-size:], persisted[len(persisted)-size:]) {
			return size
		}
	}
	return 0
}

func splitHistoryForActiveTurn(
	history []providers.Message,
	persisted []providers.Message,
) ([]providers.Message, []providers.Message) {
	matched := matchingTurnMessageTail(history, persisted)
	if matched <= 0 {
		return append([]providers.Message(nil), history...), nil
	}

	stable := append([]providers.Message(nil), history[:len(history)-matched]...)
	protected := append([]providers.Message(nil), history[len(history)-matched:]...)
	return stable, protected
}

func messageSlicesEquivalent(a, b []providers.Message) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !messagesEquivalent(a[i], b[i]) {
			return false
		}
	}
	return true
}

func messagesEquivalent(a, b providers.Message) bool {
	return reflect.DeepEqual(normalizeMessageForComparison(a), normalizeMessageForComparison(b))
}

func normalizeMessageForComparison(msg providers.Message) providers.Message {
	// Session stores may assign a timestamp while persisting a message.
	msg.CreatedAt = nil
	msg.PromptLayer = ""
	msg.PromptSlot = ""
	msg.PromptSource = ""

	if len(msg.Media) == 0 {
		msg.Media = nil
	}
	if len(msg.Attachments) == 0 {
		msg.Attachments = nil
	}
	if len(msg.SystemParts) == 0 {
		msg.SystemParts = nil
	} else {
		msg.SystemParts = append([]providers.ContentBlock(nil), msg.SystemParts...)
		for i := range msg.SystemParts {
			msg.SystemParts[i].PromptLayer = ""
			msg.SystemParts[i].PromptSlot = ""
			msg.SystemParts[i].PromptSource = ""
		}
	}
	if len(msg.ToolCalls) == 0 {
		msg.ToolCalls = nil
	} else {
		msg.ToolCalls = append([]providers.ToolCall(nil), msg.ToolCalls...)
		for i := range msg.ToolCalls {
			msg.ToolCalls[i].Name = ""
			msg.ToolCalls[i].Arguments = nil
			msg.ToolCalls[i].ThoughtSignature = ""
			if msg.ToolCalls[i].Function != nil {
				fn := *msg.ToolCalls[i].Function
				fn.ThoughtSignature = ""
				msg.ToolCalls[i].Function = &fn
			}
		}
	}

	return msg
}

func (ts *turnState) interruptHintMessage() providers.Message {
	_, hint := ts.gracefulInterruptRequested()
	content := "Interrupt requested. Stop scheduling tools and provide a short final summary."
	if hint != "" {
		content += "\n\nInterrupt hint: " + hint
	}
	return interruptPromptMessage(content)
}

// SubTurn-related methods

// Finish marks the turn as finished and signals all waiting SubTurns.
// It is safe to call more than once; only the first call performs cleanup.
func (ts *turnState) Finish(isHardAbort bool) {
	if ts == nil {
		return
	}
	ts.finishOnce.Do(func() {
		if isHardAbort {
			ts.requestHardAbort()
		}
		ts.isFinished.Store(true)
		// Both graceful completion and hard abort end the parent from a child's
		// point of view. Non-critical children stop; critical children may still
		// run, but must not mistake a completed parent for a live one.
		ts.parentEnded.Store(true)
		if isHardAbort {
			ts.finishRunningActivities("effects_unknown", "The turn was stopped before the tool result could be verified.")
		} else {
			ts.finishRunningActivities("cancelled", "The turn ended before this activity completed.")
		}

		// Signal completion exactly once. The delivery queue accepts no new items
		// after this point; producers that race with Finish fall back to a follow-up
		// inbound turn instead of blocking or panicking.
		ts.closeOnce.Do(func() {
			ts.mu.Lock()
			if ts.finishedChan == nil {
				ts.finishedChan = make(chan struct{})
			}
			close(ts.finishedChan)
			ts.mu.Unlock()
		})

		// Results already buffered when the parent ends can no longer reach this
		// turn's model. Graceful completion turns them into follow-up turns; a
		// hard abort reports them as orphans because the user stopped the work.
		ts.drainDeliveriesOnFinish(isHardAbort)

		// Cancel the turn context
		if ts.cancelFunc != nil {
			ts.cancelFunc()
		}

		// Hard abort cascades to all child turns
		if isHardAbort && ts.al != nil {
			ts.mu.RLock()
			children := append([]string(nil), ts.childTurnIDs...)
			ts.mu.RUnlock()
			for _, childID := range children {
				if val, ok := ts.al.activeTurnStates.Load(childID); ok {
					if child, ok := val.(*turnState); ok {
						child.Finish(true)
					}
				}
			}
		}
	})
}

func (ts *turnState) drainDeliveriesOnFinish(isHardAbort bool) {
	if ts == nil {
		return
	}
	ts.mu.Lock()
	if ts.deliveries == nil {
		ts.deliveries = newAsyncDeliveryQueue(defaultAsyncDeliveryCapacity)
	}
	queue := ts.deliveries
	ts.mu.Unlock()
	for _, delivery := range queue.close() {
		if ts.al == nil {
			continue
		}
		if !isHardAbort && ts.deferAsyncFollowUp(delivery) {
			continue
		}
		ts.al.emitAsyncOrphan(ts, delivery, "parent_finished")
	}
}

// Finished returns whether the turn has finished
func (ts *turnState) Finished() chan struct{} {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.finishedChan == nil {
		ts.finishedChan = make(chan struct{})
	}
	return ts.finishedChan
}

// IsParentEnded checks if the parent turn has ended
func (ts *turnState) IsParentEnded() bool {
	if ts.parentTurnState == nil {
		return false
	}
	return ts.parentTurnState.parentEnded.Load()
}

// GetLastFinishReason returns the last LLM finish_reason
func (ts *turnState) GetLastFinishReason() string {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	return ts.lastFinishReason
}

// SetLastFinishReason sets the last LLM finish_reason
func (ts *turnState) SetLastFinishReason(reason string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.lastFinishReason = reason
}

// GetLastUsage returns the last LLM usage info
func (ts *turnState) GetLastUsage() *providers.UsageInfo {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	return ts.lastUsage
}

// SetLastUsage sets the last LLM usage info
func (ts *turnState) SetLastUsage(usage *providers.UsageInfo) { ts.recordUsage(usage, false) }

// Context helper functions for turnState

type turnStateKeyType struct{}

var turnStateKey = turnStateKeyType{}

func withTurnState(ctx context.Context, ts *turnState) context.Context {
	return context.WithValue(ctx, turnStateKey, ts)
}

func turnStateFromContext(ctx context.Context) *turnState {
	ts, _ := ctx.Value(turnStateKey).(*turnState)
	return ts
}

// TurnStateFromContext retrieves turnState from context (exported for tools)
func TurnStateFromContext(ctx context.Context) *turnState {
	return turnStateFromContext(ctx)
}
