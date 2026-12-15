// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"fmt"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/constants"
	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tools"
	"github.com/biaobiaobiao108/gogoclaw/pkg/utils"
)

func (s *toolLoopState) denyByTurnProfile(p *Pipeline, i int, tc providers.ToolCall) bool {
	al := p.al
	ts := s.ts
	exec := s.exec
	toolBatchID := s.toolBatchID
	if turnProfileToolAllowed(ts.profile, s.toolName) {
		return false
	}
	exec.allResponsesHandled = false
	denyContent := fmt.Sprintf("Tool %q is not allowed by the active turn profile.", s.toolName)
	ts.markToolItemTerminal(toolBatchID, i, toolItemStatusDenied, toolItemSideEffectNone, denyContent)
	al.emitEvent(
		runtimeevents.KindAgentToolExecSkipped,
		ts.eventMeta("runTurn", "turn.tool.skipped"),
		ToolExecSkippedPayload{
			CallID: tc.ID,
			Tool:   s.toolName,
			Reason: denyContent,
		},
	)
	deniedMsg := providers.Message{
		Role:       "tool",
		Content:    denyContent,
		ToolCallID: tc.ID,
	}
	s.messages = append(s.messages, deniedMsg)
	if !ts.opts.NoHistory {
		if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, deniedMsg); err != nil {
			exec.executionErr = fmt.Errorf("write denied tool result: %w", err)
			return true
		}
		ts.recordPersistedMessage(deniedMsg)
	}
	return true
}

func (s *toolLoopState) applyBeforeToolHooks(p *Pipeline, i int, tc providers.ToolCall) toolLoopOutcome {
	al := p.al
	cfg := p.Cfg
	ctx := s.ctx
	turnCtx := s.turnCtx
	ts := s.ts
	exec := s.exec
	iteration := s.iteration
	toolBatchID := s.toolBatchID
	normalizedToolCalls := s.normalizedToolCalls
	preExecutedResults := s.preExecutedResults
	mediaStore := p.MediaStore
	channelManager := p.ChannelManager
	if ts.hardAbortRequested() {
		ts.markToolItemTerminal(toolBatchID, i, toolItemStatusCancelled, toolItemSideEffectNone, "Tool cancelled before execution.")
		exec.abortedByHardAbort = true
		return toolLoopReturn
	}

	s.toolName = tc.Name
	s.toolArgs = cloneStringAnyMap(tc.Arguments)
	if s.denyByTurnProfile(p, i, tc) {
		if exec.executionErr != nil {
			return toolLoopReturn
		}
		return toolLoopContinue
	}
	if al.hooks != nil {
		toolReq, decision := al.hooks.BeforeTool(turnCtx, &ToolCallHookRequest{
			Meta:      ts.eventMeta("runTurn", "turn.tool.before"),
			Context:   cloneTurnContext(ts.turnCtx),
			Tool:      s.toolName,
			Arguments: s.toolArgs,
		})
		switch decision.normalizedAction() {
		case HookActionContinue, HookActionModify:
			if toolReq != nil {
				s.toolName = toolReq.Tool
				s.toolArgs = toolReq.Arguments
			}
		case HookActionRespond:
			if toolReq != nil && toolReq.HookResult != nil {
				hookResult := toolReq.HookResult
				toolPolicy := ts.toolPolicy(s.toolName)
				ts.markToolItemRunning(toolBatchID, i, s.toolName, s.toolArgs)

				logger.InfoCF("agent", "Tool call handled by hook",
					map[string]any{
						"turn_id":   ts.turnID,
						"agent_id":  ts.agent.ID,
						"tool":      s.toolName,
						"iteration": iteration,
					})

				al.emitEvent(
					runtimeevents.KindAgentToolExecStart,
					ts.eventMeta("runTurn", "turn.tool.start"),
					ToolExecStartPayload{
						CallID:    tc.ID,
						Tool:      s.toolName,
						Arguments: cloneEventArguments(s.toolArgs),
					},
				)

				if shouldPublishToolFeedback(cfg, ts) {
					toolFeedbackMaxLen := cfg.Agents.Defaults.GetToolFeedbackMaxArgsLength()
					toolFeedbackExplanation := exec.toolFeedbackExplanation(tc, s.messages)
					feedbackMsg := utils.FormatToolFeedbackMessage(
						s.toolName,
						toolFeedbackExplanation,
						toolFeedbackArgsPreview(s.toolArgs, toolFeedbackMaxLen),
					)
					fbCtx, fbCancel := context.WithTimeout(turnCtx, 3*time.Second)
					_ = al.bus.PublishOutbound(fbCtx, outboundMessageForTurnWithOptions(
						ts,
						feedbackMsg,
						outboundTurnMessageOptions{kind: messageKindToolFeedback},
					))
					fbCancel()
				}

				toolDuration := time.Duration(0)

				shouldSendForUser := !hookResult.Silent && hookResult.ForUser != "" &&
					(ts.opts.SendResponse || hookResult.ResponseHandled)
				if shouldSendForUser {
					al.bus.PublishOutbound(ctx, bus.OutboundMessage{
						Context: bus.InboundContext{
							Channel: ts.channel,
							ChatID:  ts.chatID,
							Raw: map[string]string{
								"is_tool_call": "true",
							},
						},
						Content: cfg.RedactDiagnostic(hookResult.ForUser),
					})
				}

				al.pinTurnMedia(ts, hookResult.Media)
				if len(hookResult.Media) > 0 && hookResult.ResponseHandled {
					parts := make([]bus.MediaPart, 0, len(hookResult.Media))
					for _, ref := range hookResult.Media {
						part := bus.MediaPart{Ref: ref}
						if mediaStore != nil {
							if _, meta, err := mediaStore.ResolveWithMeta(ref); err == nil {
								part.Filename = meta.Filename
								part.ContentType = meta.ContentType
								part.Type = inferMediaType(meta.Filename, meta.ContentType)
							}
						}
						parts = append(parts, part)
					}
					outboundMedia := bus.OutboundMediaMessage{
						Channel: ts.channel,
						ChatID:  ts.chatID,
						Context: outboundContextFromInbound(
							ts.opts.Dispatch.InboundContext,
							ts.channel,
							ts.chatID,
							ts.opts.Dispatch.ReplyToMessageID(),
						),
						AgentID:    ts.agent.ID,
						SessionKey: ts.sessionKey,
						Scope:      outboundScopeFromSessionScope(ts.opts.Dispatch.SessionScope),
						Parts:      parts,
					}
					if channelManager != nil && ts.channel != "" && !constants.IsInternalChannel(ts.channel) {
						if err := channelManager.SendMedia(ctx, outboundMedia); err != nil {
							logger.WarnCF("agent", "Failed to deliver hook media",
								map[string]any{
									"agent_id": ts.agent.ID,
									"tool":     s.toolName,
									"channel":  ts.channel,
									"chat_id":  ts.chatID,
									"error":    err.Error(),
								})
							hookResult = tools.ErrorResult(fmt.Sprintf("failed to deliver attachment: %v", err)).WithError(err)
						} else {
							s.handledAttachments = append(
								s.handledAttachments,
								buildProviderAttachments(mediaStore, hookResult.Media)...,
							)
						}
					} else if al.bus != nil {
						hookResult.ResponseHandled = false
						if err := al.bus.PublishOutboundMedia(ctx, outboundMedia); err != nil {
							hookResult = tools.ErrorResult(fmt.Sprintf("failed to deliver attachment: %v", err)).WithError(err)
						}
					}
				}

				if !hookResult.ResponseHandled {
					exec.allResponsesHandled = false
				}

				contentForLLM := hookResult.ContentForLLM()
				if cfg.Tools.IsFilterSensitiveDataEnabled() {
					contentForLLM = cfg.FilterSensitiveData(contentForLLM)
				}

				var toolResultMedia []string
				if len(hookResult.Media) > 0 && !hookResult.ResponseHandled {
					hookResult.ArtifactTags = buildArtifactTags(mediaStore, hookResult.Media)
					contentForLLM = hookResult.ContentForLLM()
					if cfg.Tools.IsFilterSensitiveDataEnabled() {
						contentForLLM = cfg.FilterSensitiveData(contentForLLM)
					}
					toolResultMedia = append(toolResultMedia, hookResult.Media...)
				}
				toolResultMsg := toolResultPromptMessage(contentForLLM, tc.ID, toolResultMedia)

				al.emitEvent(
					runtimeevents.KindAgentToolExecEnd,
					ts.eventMeta("runTurn", "turn.tool.end"),
					ToolExecEndPayload{
						CallID:     tc.ID,
						Tool:       s.toolName,
						Duration:   toolDuration,
						ForLLMLen:  len(contentForLLM),
						ForUserLen: len(hookResult.ForUser),
						IsError:    hookResult.IsError,
						Async:      hookResult.Async,
						Error:      toolErrorSummary(cfg, hookResult),
					},
				)
				ts.recordToolExecution(
					s.toolName,
					!hookResult.IsError,
					toolErrorSummary(cfg, hookResult),
					inferSkillNamesFromToolCall(ts, s.toolName, s.toolArgs),
				)
				ts.finishToolItemFromResult(al, toolBatchID, i, toolPolicy, hookResult, false)

				s.messages = append(s.messages, toolResultMsg)
				if !ts.opts.NoHistory {
					if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, toolResultMsg); err != nil {
						exec.executionErr = fmt.Errorf("write tool result: %w", err)
						return toolLoopReturn
					}
					ts.recordPersistedMessage(toolResultMsg)
					if err := ts.ingestMessage(turnCtx, al, toolResultMsg); err != nil {
						exec.executionErr = err
						return toolLoopReturn
					}
					if err := ts.agent.Sessions.Save(ts.sessionKey); err != nil {
						exec.executionErr = fmt.Errorf("save tool result: %w", err)
						return toolLoopReturn
					}
				}

				if steerMsgs := al.dequeueSteeringMessagesForScope(ts.sessionKey); len(steerMsgs) > 0 {
					exec.pendingMessages = append(exec.pendingMessages, steerMsgs...)
				}

				skipReason := ""
				skipMessage := ""
				if len(exec.pendingMessages) > 0 {
					skipReason = "queued user steering message"
					skipMessage = "Skipped due to queued user message."
				} else if gracefulPending, _ := ts.gracefulInterruptRequested(); gracefulPending {
					skipReason = "graceful interrupt requested"
					skipMessage = "Skipped due to graceful interrupt."
				}

				if skipReason != "" && preExecutedResults == nil {
					remaining := len(normalizedToolCalls) - i - 1
					if remaining > 0 {
						logger.InfoCF("agent", "Turn checkpoint: skipping remaining tools after hook respond",
							map[string]any{
								"agent_id":  ts.agent.ID,
								"completed": i + 1,
								"skipped":   remaining,
								"reason":    skipReason,
							})
						for j := i + 1; j < len(normalizedToolCalls); j++ {
							skippedTC := normalizedToolCalls[j]
							ts.markToolItemTerminal(toolBatchID, j, toolItemStatusSkipped, toolItemSideEffectNone, skipMessage)
							al.emitEvent(
								runtimeevents.KindAgentToolExecSkipped,
								ts.eventMeta("runTurn", "turn.tool.skipped"),
								ToolExecSkippedPayload{
									CallID: skippedTC.ID,
									Tool:   skippedTC.Name,
									Reason: skipReason,
								},
							)
							skippedMsg := providers.Message{
								Role:       "tool",
								Content:    skipMessage,
								ToolCallID: skippedTC.ID,
							}
							s.messages = append(s.messages, skippedMsg)
							if !ts.opts.NoHistory {
								if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, skippedMsg); err != nil {
									exec.executionErr = fmt.Errorf("write skipped tool result: %w", err)
									return toolLoopReturn
								}
								ts.recordPersistedMessage(skippedMsg)
							}
						}
					}
					return toolLoopBreak
				}

				return toolLoopContinue
			}
			logger.WarnCF("agent", "Hook returned respond action but no HookResult provided",
				map[string]any{
					"agent_id": ts.agent.ID,
					"tool":     s.toolName,
					"action":   "respond",
				})
		case HookActionDenyTool:
			exec.allResponsesHandled = false
			denyContent := hookDeniedToolContent("Tool execution denied by hook", decision.Reason)
			ts.markToolItemTerminal(toolBatchID, i, toolItemStatusDenied, toolItemSideEffectNone, denyContent)
			al.emitEvent(
				runtimeevents.KindAgentToolExecSkipped,
				ts.eventMeta("runTurn", "turn.tool.skipped"),
				ToolExecSkippedPayload{
					CallID: tc.ID,
					Tool:   s.toolName,
					Reason: denyContent,
				},
			)
			deniedMsg := providers.Message{
				Role:       "tool",
				Content:    denyContent,
				ToolCallID: tc.ID,
			}
			s.messages = append(s.messages, deniedMsg)
			if !ts.opts.NoHistory {
				if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, deniedMsg); err != nil {
					exec.executionErr = fmt.Errorf("write denied tool result: %w", err)
					return toolLoopReturn
				}
				ts.recordPersistedMessage(deniedMsg)
			}
			return toolLoopContinue
		case HookActionAbortTurn:
			ts.markToolItemTerminal(toolBatchID, i, toolItemStatusCancelled, toolItemSideEffectNone, "Tool cancelled by hook.")
			exec.abortedByHook = true
			return toolLoopReturn
		case HookActionHardAbort:
			ts.markToolItemTerminal(toolBatchID, i, toolItemStatusCancelled, toolItemSideEffectNone, "Tool cancelled by hook.")
			_ = ts.requestHardAbort()
			exec.abortedByHardAbort = true
			return toolLoopReturn
		}
	}
	return toolLoopNextStage
}

func (s *toolLoopState) applyApprovalGate(p *Pipeline, i int, tc providers.ToolCall) toolLoopOutcome {
	al := p.al
	cfg := p.Cfg
	turnCtx := s.turnCtx
	ts := s.ts
	exec := s.exec
	toolBatchID := s.toolBatchID
	humanApprovalRequired, _, humanApprovalReason := tools.StaticApprovalPolicy(
		cfg.Tools.Approval, al.publicExposure, s.toolName, s.toolArgs,
	)
	if al.hooks != nil {
		approval := al.hooks.ApproveTool(turnCtx, &ToolApprovalRequest{
			Meta:       ts.eventMeta("runTurn", "turn.tool.approve"),
			Context:    cloneTurnContext(ts.turnCtx),
			Tool:       s.toolName,
			ToolCallID: tc.ID,
			Arguments:  s.toolArgs,
		})
		if approval.RequiresHuman {
			humanApprovalRequired = true
			humanApprovalReason = approval.Reason
		} else if !approval.Approved {
			exec.allResponsesHandled = false
			denyContent := hookDeniedToolContent("Tool execution denied by approval hook", approval.Reason)
			ts.markToolItemTerminal(toolBatchID, i, toolItemStatusDenied, toolItemSideEffectNone, denyContent)
			al.emitEvent(
				runtimeevents.KindAgentToolExecSkipped,
				ts.eventMeta("runTurn", "turn.tool.skipped"),
				ToolExecSkippedPayload{
					CallID: tc.ID,
					Tool:   s.toolName,
					Reason: denyContent,
				},
			)
			deniedMsg := providers.Message{
				Role:       "tool",
				Content:    denyContent,
				ToolCallID: tc.ID,
			}
			s.messages = append(s.messages, deniedMsg)
			if !ts.opts.NoHistory {
				if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, deniedMsg); err != nil {
					exec.executionErr = fmt.Errorf("write denied tool result: %w", err)
					return toolLoopReturn
				}
				ts.recordPersistedMessage(deniedMsg)
			}
			return toolLoopContinue
		}
	}
	// Applied after hook deny handling so explicit denials still win.
	if cfg.Tools.Approval.SkipsAllApproval() {
		humanApprovalRequired = false
	}
	if humanApprovalRequired {
		ts.markToolItemAwaitingApproval(toolBatchID, i, s.toolName, s.toolArgs)
		if !ts.opts.NoHistory {
			if err := ts.saveTurnCheckpoint("awaiting_approval", s.toolName); err != nil {
				exec.executionErr = fmt.Errorf("save approval checkpoint: %w", err)
				return toolLoopReturn
			}
		}
		decision, err := al.requestHumanApproval(turnCtx, ts, s.toolName, tc.ID, s.toolArgs, humanApprovalReason)
		if err != nil {
			exec.executionErr = fmt.Errorf("wait for human approval: %w", err)
			return toolLoopReturn
		}
		if !decision.Approved {
			exec.allResponsesHandled = false
			denyContent := hookDeniedToolContent("Tool execution denied by human approval", decision.Reason)
			ts.markToolItemTerminal(toolBatchID, i, toolItemStatusDenied, toolItemSideEffectNone, denyContent)
			al.emitEvent(
				runtimeevents.KindAgentToolExecSkipped,
				ts.eventMeta("runTurn", "turn.tool.skipped"),
				ToolExecSkippedPayload{CallID: tc.ID, Tool: s.toolName, Reason: denyContent},
			)
			deniedMsg := providers.Message{Role: "tool", Content: denyContent, ToolCallID: tc.ID}
			s.messages = append(s.messages, deniedMsg)
			if !ts.opts.NoHistory {
				if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, deniedMsg); err != nil {
					exec.executionErr = fmt.Errorf("write denied tool result: %w", err)
					return toolLoopReturn
				}
				ts.recordPersistedMessage(deniedMsg)
			}
			return toolLoopContinue
		}
	}

	if s.denyByTurnProfile(p, i, tc) {
		if exec.executionErr != nil {
			return toolLoopReturn
		}
		return toolLoopContinue
	}
	return toolLoopNextStage
}
