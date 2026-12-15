package agent

import (
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func (al *AgentLoop) registerActiveTurn(ts *turnState) {
	if previous, replaced := al.activeTurnStates.Swap(ts.sessionKey, ts); replaced {
		if pending, ok := previous.(*turnState); ok && strings.HasPrefix(pending.turnID, pendingTurnPrefix) {
			pending.pendingReplacement.Store(ts)
			if pending.pendingStop.Load() {
				_ = ts.requestHardAbort()
			}
		}
	}
}

func (al *AgentLoop) clearActiveTurn(ts *turnState) {
	al.releaseSessionTurnState(ts.sessionKey, ts)
}

func (al *AgentLoop) releaseSessionTurnState(sessionKey string, expected *turnState) {
	if expected == nil {
		al.activeTurnStates.Delete(sessionKey)
		return
	}
	al.activeTurnStates.CompareAndDelete(sessionKey, expected)
}

func (al *AgentLoop) getActiveTurnState(sessionKey string) *turnState {
	if val, ok := al.activeTurnStates.Load(sessionKey); ok {
		if ts, ok := val.(*turnState); ok {
			return ts
		}
		// Unexpected non-*turnState value — treat as "no active turn" to avoid
		// panics. This should not happen under normal operation.
	}
	return nil
}

// getAnyActiveTurnState returns any active turn state (for backward compatibility)
func (al *AgentLoop) getAnyActiveTurnState() *turnState {
	var firstTS *turnState
	al.activeTurnStates.Range(func(key, value any) bool {
		if ts, ok := value.(*turnState); ok {
			firstTS = ts
			return false
		}
		return true
	})
	return firstTS
}

// getSoleActiveTurnState returns the only active turn. When more than one turn
// is active the caller must use a session-scoped API instead of guessing.
func (al *AgentLoop) getSoleActiveTurnState() (*turnState, bool) {
	var firstTS *turnState
	count := 0
	al.activeTurnStates.Range(func(_, value any) bool {
		ts, ok := value.(*turnState)
		if !ok {
			return true
		}
		count++
		if count == 1 {
			firstTS = ts
		}
		return count < 2
	})
	return firstTS, count <= 1
}

func (al *AgentLoop) GetActiveTurn() *ActiveTurnInfo {
	// For backward compatibility, return the first active turn found
	// In the new architecture, there can be multiple concurrent turns
	var firstTS *turnState
	al.activeTurnStates.Range(func(key, value any) bool {
		if ts, ok := value.(*turnState); ok {
			firstTS = ts
			return false
		}
		return true
	})
	if firstTS == nil {
		return nil
	}
	info := firstTS.snapshot()
	return &info
}

func (al *AgentLoop) GetActiveTurnBySession(sessionKey string) *ActiveTurnInfo {
	ts := al.getActiveTurnState(sessionKey)
	if ts == nil {
		return nil
	}
	info := ts.snapshot()
	return &info
}

// GetActiveTurnByConversation finds the active root turn for a channel chat.
func (al *AgentLoop) GetActiveTurnByConversation(channel, chatID string) *ActiveTurnInfo {
	var found *ActiveTurnInfo
	al.activeTurnStates.Range(func(_, value any) bool {
		ts, ok := value.(*turnState)
		if !ok {
			return true
		}
		info := ts.snapshot()
		if info.Depth == 0 && info.Channel == channel && info.ChatID == chatID {
			found = &info
			return false
		}
		return true
	})
	return found
}

// ConversationInterrupted reports whether persisted history ends in an unfinished turn.
func (al *AgentLoop) ConversationInterrupted(channel, chatID, senderID string) (bool, error) {
	msg := bus.InboundMessage{
		Channel: channel, ChatID: chatID, SenderID: senderID,
		Context: bus.InboundContext{Channel: channel, ChatID: chatID, SenderID: senderID, ChatType: "direct"},
	}
	key, agentID, ok := al.resolveSteeringTarget(msg)
	if !ok {
		return false, nil
	}
	agent, ok := al.runtimeSnapshot().registry.GetAgent(agentID)
	if !ok || agent.Sessions == nil {
		return false, nil
	}
	if store, ok := agent.Sessions.(session.TurnCheckpointStore); ok {
		checkpoint, err := store.GetTurnCheckpoint(key)
		if err != nil {
			return false, err
		}
		if checkpoint.Status != "" {
			return checkpoint.Status != "completed", nil
		}
	}
	history, err := session.HistoryChecked(agent.Sessions, key)
	if err != nil {
		return false, err
	}
	if len(history) == 0 {
		return false, nil
	}
	last := history[len(history)-1]
	return last.Role == "user" || last.Role == "tool" ||
		(last.Role == "assistant" && (len(last.ToolCalls) > 0 || strings.HasPrefix(last.Content, "Task stopped. Completed work is retained;"))), nil
}

// ConversationTurnCompletion returns the latest durable completion metadata
// for a conversation. It is available after the active turn has been cleared.
func (al *AgentLoop) ConversationTurnCompletion(channel, chatID, senderID string) (TurnCompletionInfo, bool, error) {
	msg := bus.InboundMessage{
		Channel: channel, ChatID: chatID, SenderID: senderID,
		Context: bus.InboundContext{Channel: channel, ChatID: chatID, SenderID: senderID, ChatType: "direct"},
	}
	key, agentID, ok := al.resolveSteeringTarget(msg)
	if !ok {
		return TurnCompletionInfo{}, false, nil
	}
	agent, ok := al.runtimeSnapshot().registry.GetAgent(agentID)
	if !ok || agent.Sessions == nil {
		return TurnCompletionInfo{}, false, nil
	}
	store, ok := agent.Sessions.(session.TurnCheckpointStore)
	if !ok {
		return TurnCompletionInfo{}, false, nil
	}
	checkpoint, err := store.GetTurnCheckpoint(key)
	if err != nil {
		return TurnCompletionInfo{}, false, err
	}
	if checkpoint.TurnID == "" {
		return TurnCompletionInfo{}, false, nil
	}
	reason := TurnEndReason(checkpoint.EndReason)
	if reason == "" {
		reason = TurnEndReasonCompleted
	}
	return TurnCompletionInfo{
		TurnID:    checkpoint.TurnID,
		Status:    checkpoint.Status,
		EndReason: reason,
	}, true, nil
}

// turnState - getters and setters
