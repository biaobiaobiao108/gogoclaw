// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

// SetupTurn extracts the one-time initialization phase, returning a
// turnExecution populated with history, messages, and candidate selection.
// It replaces lines 56-145 of the original runTurn.
func (p *Pipeline) SetupTurn(ctx context.Context, ts *turnState) (*turnExecution, error) {
	cfg := p.Cfg
	maxMediaSize := cfg.Agents.Defaults.GetMaxMediaSize()
	newUserTurn := !ts.opts.NoHistory && !ts.opts.ResumeAnswer &&
		(strings.TrimSpace(ts.userMessage) != "" || len(ts.media) > 0)
	projectContext, err := p.loadProjectTurnContext(ctx, ts, newUserTurn)
	if err != nil {
		return nil, err
	}

	var history []providers.Message
	var summary string
	if !ts.opts.NoHistory {
		if err := p.al.repairInterruptedToolCalls(ctx, ts); err != nil {
			return nil, err
		}
		resp, err := p.ContextManager.Assemble(ctx, &AssembleRequest{
			SessionKey: ts.sessionKey,
			Budget:     ts.agent.ContextWindow,
			MaxTokens:  ts.agent.MaxTokens,
		})
		if err != nil {
			return nil, fmt.Errorf("assemble session context: %w", err)
		}
		if resp == nil {
			return nil, fmt.Errorf("assemble session context: empty response")
		}
		history = resp.History
		summary = resp.Summary
	}

	contextualSkills := ts.activeSkills
	if ts.agent.ContextBuilder != nil {
		contextualSkills = ts.agent.ContextBuilder.ResolveActiveSkillsForContext(ts.activeSkills)
	}
	ts.recordSkillContextSnapshot(skillContextTriggerInitialBuild, contextualSkills)
	initialPromptReq := promptBuildRequestForTurn(ts, history, summary, ts.userMessage, ts.media, cfg)
	initialPromptReq.ActiveSkills = append([]string(nil), contextualSkills...)
	appendProjectPromptParts(&initialPromptReq, projectContext)
	messages := ts.agent.ContextBuilder.BuildMessagesFromPrompt(initialPromptReq)
	currentTurnStart := len(messages)
	if strings.TrimSpace(ts.userMessage) != "" || len(ts.media) > 0 {
		currentTurnStart = len(messages) - 1
	}

	messages = resolveMediaRefs(messages, p.MediaStore, maxMediaSize, currentTurnStart)

	if !ts.opts.NoHistory {
		toolDefs := filterToolsByTurnProfile(ts.toolRegistry().ToProviderDefs(), ts.profile)
		if isOverContextBudget(ts.agent.ContextWindow, messages, toolDefs, ts.agent.MaxTokens) {
			logger.WarnCF("agent", "Proactive compression: context budget exceeded before LLM call",
				map[string]any{"session_key": ts.sessionKey})
			if err := p.ContextManager.Compact(ctx, &CompactRequest{
				SessionKey: ts.sessionKey,
				Reason:     ContextCompressReasonProactive,
				Budget:     ts.agent.ContextWindow,
			}); err != nil {
				return nil, fmt.Errorf("compact session context: %w", err)
			}
			resp, err := p.ContextManager.Assemble(ctx, &AssembleRequest{
				SessionKey: ts.sessionKey,
				Budget:     ts.agent.ContextWindow,
				MaxTokens:  ts.agent.MaxTokens,
			})
			if err != nil {
				return nil, fmt.Errorf("reassemble session context: %w", err)
			}
			if resp == nil {
				return nil, fmt.Errorf("reassemble session context: empty response")
			}
			history = resp.History
			summary = resp.Summary
			originalHistoryCount := len(history)
			var fit bool
			history, messages, fit = trimHistoryToFitContextWindow(
				history,
				func(trimmedHistory []providers.Message) []providers.Message {
					rebuildPromptReq := promptBuildRequestForTurn(
						ts,
						trimmedHistory,
						summary,
						ts.userMessage,
						ts.media,
						cfg,
					)
					rebuildPromptReq.ActiveSkills = append([]string(nil), contextualSkills...)
					appendProjectPromptParts(&rebuildPromptReq, projectContext)
					rebuilt := ts.agent.ContextBuilder.BuildMessagesFromPrompt(rebuildPromptReq)
					rebuiltCurrentTurnStart := len(rebuilt)
					if strings.TrimSpace(ts.userMessage) != "" || len(ts.media) > 0 {
						rebuiltCurrentTurnStart = len(rebuilt) - 1
					}
					return resolveMediaRefs(rebuilt, p.MediaStore, maxMediaSize, rebuiltCurrentTurnStart)
				},
				ts.agent.ContextWindow,
				toolDefs,
				ts.agent.MaxTokens,
			)
			currentTurnStart = len(messages)
			if strings.TrimSpace(ts.userMessage) != "" || len(ts.media) > 0 {
				currentTurnStart--
			}
			if dropped := originalHistoryCount - len(history); dropped > 0 {
				logger.WarnCF("agent", "Trimmed rebuilt history after proactive compaction", map[string]any{
					"session_key":     ts.sessionKey,
					"dropped_msgs":    dropped,
					"remaining_msgs":  len(history),
					"context_window":  ts.agent.ContextWindow,
					"max_tokens":      ts.agent.MaxTokens,
					"still_overlimit": !fit,
				})
			} else if !fit {
				logger.WarnCF("agent", "Context still exceeds budget "+
					"after proactive compaction rebuild", map[string]any{
					"session_key":    ts.sessionKey,
					"history_msgs":   len(history),
					"context_window": ts.agent.ContextWindow,
					"max_tokens":     ts.agent.MaxTokens,
				})
			}
		}
	}

	if newUserTurn {
		rootMsg := userPromptMessage(ts.userMessage, ts.media)
		if inbound := ts.opts.Dispatch.InboundContext; inbound != nil {
			rootMsg.AuthorType = string(inbound.AuthorType)
			rootMsg.AuthorID = inbound.AuthorID
			rootMsg.DeliveryScope = inbound.DeliveryScope
		}
		rootMsg.Attachments = providerAttachmentsFromInbound(ts.opts.Dispatch.Attachments)
		rootMsg.ID = ts.opts.Dispatch.MessageID()
		if rootMsg.ID == "" {
			rootMsg.ID = ts.turnID + "-user"
		}
		if receipt := ts.opts.picoUserReceipt; receipt != nil {
			store, ok := ts.agent.Sessions.(*session.StoreBackend)
			if !ok {
				return nil, fmt.Errorf("session store does not support Pico inbox")
			}
			claimed, err := store.ClaimPicoUser(ctx, ts.sessionKey, rootMsg, receipt)
			if err != nil {
				return nil, fmt.Errorf("claim Pico input and save user message: %w", err)
			}
			if !claimed {
				return nil, context.Canceled
			}
		} else if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, rootMsg); err != nil {
			return nil, fmt.Errorf("save user message: %w", err)
		}
		ts.recordPersistedMessage(rootMsg)
		if err := ts.ingestMessage(ctx, p.al, rootMsg); err != nil {
			return nil, err
		}
	}

	activeCandidates, activeModel, usedLight := p.al.selectCandidates(ts.agent, ts.userMessage, messages)
	activeProvider := ts.agent.Provider
	if usedLight && ts.agent.LightProvider != nil {
		activeProvider = ts.agent.LightProvider
	}
	activeModelName := strings.TrimSpace(ts.agent.Model)
	if usedLight {
		activeModelName = strings.TrimSpace(sideQuestionModelName(ts.agent, true))
	}
	activeModelName = resolvedCandidateModelName(activeCandidates, activeModelName)

	exec := newTurnExecution(
		ts.agent,
		ts.opts,
		history,
		summary,
		messages,
	)
	exec.currentTurnStart = currentTurnStart
	exec.activeCandidates = activeCandidates
	exec.activeModel = activeModel
	exec.activeModelConfig = resolveActiveModelConfig(
		p.Cfg,
		ts.agent.Workspace,
		activeCandidates,
		activeModel,
		p.Cfg.Agents.Defaults.Provider,
	)
	exec.llmModelName = activeModelName
	exec.activeProvider = activeProvider
	exec.usedLight = usedLight
	p.al.startSessionTitle(ts, exec)

	return exec, nil
}
