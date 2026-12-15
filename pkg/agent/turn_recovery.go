package agent

import (
	"context"
	"fmt"

	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func (al *AgentLoop) abortTurn(ts *turnState) (turnResult, error) {
	if err := ts.transitionPhase(TurnPhaseAborted); err != nil {
		return turnResult{}, err
	}
	if !ts.opts.NoHistory {
		// Close any unfinished tool call with an explicitly uncertain result.
		// A canceled tool may already have performed its side effect, so it must
		// not be silently discarded or represented as safe to replay.
		history, err := session.HistoryChecked(ts.agent.Sessions, ts.sessionKey)
		if err != nil {
			return turnResult{}, fmt.Errorf("read interrupted turn: %w", err)
		}
		persisted := ts.persistedMessagesSnapshot()
		_, activeHistory := splitHistoryForActiveTurn(history, persisted)
		for i := len(activeHistory) - 1; i >= 0; i-- {
			if activeHistory[i].Role != "assistant" || len(activeHistory[i].ToolCalls) == 0 {
				continue
			}
			completed := make(map[string]bool)
			for _, msg := range activeHistory[i+1:] {
				if msg.Role == "tool" {
					completed[msg.ToolCallID] = true
				}
			}
			for _, call := range activeHistory[i].ToolCalls {
				if !completed[call.ID] {
					msg := providers.Message{Role: "tool", ToolCallID: call.ID, Content: "Task interrupted before this tool returned. Its effects are unknown; inspect the current state before retrying."}
					if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, msg); err != nil {
						return turnResult{}, fmt.Errorf("write interrupted tool result: %w", err)
					}
					if err := ts.ingestMessage(context.Background(), al, msg); err != nil {
						return turnResult{}, err
					}
				}
			}
			break
		}
		if len(persisted) > 0 && ts.channel != "pico" {
			msg := providers.Message{Role: "assistant", Content: "Task stopped. Completed work is retained; unfinished tool effects may be unknown. Ask me to continue when ready."}
			if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, msg); err != nil {
				return turnResult{}, fmt.Errorf("write interrupted turn: %w", err)
			}
			if err := ts.ingestMessage(context.Background(), al, msg); err != nil {
				return turnResult{}, err
			}
		}
		if err := ts.agent.Sessions.Save(ts.sessionKey); err != nil {
			al.emitEvent(
				runtimeevents.KindAgentError,
				ts.eventMeta("abortTurn", "turn.error"),
				ErrorPayload{
					Stage:   "session_save",
					Message: err.Error(),
				},
			)
			return turnResult{}, err
		}
	}
	return turnResult{status: TurnEndStatusAborted}, nil
}

// repairInterruptedToolCalls closes an incomplete trailing tool batch left by
// an interrupted process before the next user-initiated turn starts.
func (al *AgentLoop) repairInterruptedToolCalls(ctx context.Context, ts *turnState) error {
	history, err := session.HistoryChecked(ts.agent.Sessions, ts.sessionKey)
	if err != nil {
		return fmt.Errorf("read interrupted turn: %w", err)
	}
	i := len(history) - 1
	completed := make(map[string]bool)
	for i >= 0 && history[i].Role == "tool" {
		completed[history[i].ToolCallID] = true
		i--
	}
	if i < 0 || history[i].Role != "assistant" || len(history[i].ToolCalls) == 0 {
		return nil
	}
	repaired := false
	for _, call := range history[i].ToolCalls {
		if completed[call.ID] {
			continue
		}
		msg := providers.Message{Role: "tool", ToolCallID: call.ID, Content: "Execution was interrupted before this tool returned. Its effects are unknown; inspect the current state before retrying."}
		if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, msg); err != nil {
			return fmt.Errorf("write interrupted tool result: %w", err)
		}
		if err := ts.ingestMessage(ctx, al, msg); err != nil {
			return err
		}
		repaired = true
	}
	if ts.channel == "pico" {
		if !repaired {
			return nil
		}
		return ts.agent.Sessions.Save(ts.sessionKey)
	}
	content := "The previous task was interrupted after the recorded tool results. Inspect the current state before continuing."
	if repaired {
		content = "The previous task was interrupted. Unfinished tool effects may be unknown; inspect the current state before continuing."
	}
	msg := providers.Message{Role: "assistant", Content: content}
	if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, msg); err != nil {
		return fmt.Errorf("write interrupted turn: %w", err)
	}
	if err := ts.ingestMessage(ctx, al, msg); err != nil {
		return err
	}
	if err := ts.agent.Sessions.Save(ts.sessionKey); err != nil {
		return fmt.Errorf("save interrupted task history: %w", err)
	}
	return nil
}

func (al *AgentLoop) selectCandidates(
	agent *AgentInstance,
	userMsg string,
	history []providers.Message,
) (candidates []providers.FallbackCandidate, model string, usedLight bool) {
	if agent.Router == nil || len(agent.LightCandidates) == 0 {
		return agent.Candidates, resolvedCandidateModel(agent.Candidates, agent.Model), false
	}

	_, usedLight, score := agent.Router.SelectModel(userMsg, history, agent.Model)
	if !usedLight {
		logger.DebugCF("agent", "Model routing: primary model selected",
			map[string]any{
				"agent_id":  agent.ID,
				"score":     score,
				"threshold": agent.Router.Threshold(),
			})
		return agent.Candidates, resolvedCandidateModel(agent.Candidates, agent.Model), false
	}

	logger.InfoCF("agent", "Model routing: light model selected",
		map[string]any{
			"agent_id":    agent.ID,
			"light_model": agent.Router.LightModel(),
			"score":       score,
			"threshold":   agent.Router.Threshold(),
		})
	return agent.LightCandidates, resolvedCandidateModel(agent.LightCandidates, agent.Router.LightModel()), true
}

func (al *AgentLoop) resolveContextManager() ContextManager {
	runtime := al.runtimeSnapshot()
	cfg := runtime.cfg
	name := cfg.Agents.Defaults.ContextManager
	if name == "" || name == "legacy" {
		return &legacyContextManager{al: al}
	}
	factory, ok := lookupContextManager(name)
	if !ok {
		logger.WarnCF("agent", "Unknown context manager, falling back to legacy", map[string]any{
			"name": name,
		})
		return &legacyContextManager{al: al}
	}
	cm, err := factory(cfg.Agents.Defaults.ContextManagerConfig, al)
	if err != nil {
		logger.WarnCF("agent", "Failed to create context manager, falling back to legacy", map[string]any{
			"name":  name,
			"error": err.Error(),
		})
		return &legacyContextManager{al: al}
	}
	return cm
}
