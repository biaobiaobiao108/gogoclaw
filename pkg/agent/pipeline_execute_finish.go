// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"fmt"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/constants"
	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tools"
)

func (s *toolLoopState) finishToolCall(p *Pipeline, i int, tc providers.ToolCall) toolLoopOutcome {
	al := p.al
	cfg := p.Cfg
	ctx := s.ctx
	turnCtx := s.turnCtx
	ts := s.ts
	exec := s.exec
	toolBatchID := s.toolBatchID
	normalizedToolCalls := s.normalizedToolCalls
	preExecutedResults := s.preExecutedResults
	mediaStore := p.MediaStore
	channelManager := p.ChannelManager
	al.pinTurnMedia(ts, s.toolResult.Media)
	if len(s.toolResult.Media) > 0 && s.toolResult.ResponseHandled {
		parts := make([]bus.MediaPart, 0, len(s.toolResult.Media))
		for _, ref := range s.toolResult.Media {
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
				logger.WarnCF("agent", "Failed to deliver handled tool media",
					map[string]any{
						"agent_id": ts.agent.ID,
						"tool":     s.toolName,
						"channel":  ts.channel,
						"chat_id":  ts.chatID,
						"error":    err.Error(),
					})
				s.toolResult = tools.ErrorResult(fmt.Sprintf("failed to deliver attachment: %v", err)).WithError(err)
			} else {
				s.handledAttachments = append(
					s.handledAttachments,
					buildProviderAttachments(mediaStore, s.toolResult.Media)...,
				)
			}
		} else if al.bus != nil {
			s.toolResult.ResponseHandled = false
			if err := al.bus.PublishOutboundMedia(ctx, outboundMedia); err != nil {
				s.toolResult = tools.ErrorResult(fmt.Sprintf("failed to deliver attachment: %v", err)).WithError(err)
			}
		}
	}

	ts.finishToolItemFromResult(al, toolBatchID, i, ts.toolPolicy(s.toolName), s.toolResult, s.duplicateReadOnly)
	if !s.duplicateReadOnly && !s.toolResult.IsError && s.toolPolicy.ReadOnly && s.toolPolicy.Idempotent {
		ts.recordReadOnlyCall(s.readOnlyKey)
	}
	if !s.toolPolicy.ReadOnly {
		ts.invalidateReadOnlyCalls()
	}
	if s.duplicateReadOnly && s.duplicateRepeat >= ts.budget.Progress.ReadOnlyReplayStopAfter {
		ts.setEndReason(TurnEndReasonReadOnlyReplay)
		ts.requestGracefulInterrupt("The model repeated the same read-only tool call. Use the evidence already collected or explain the blocker instead of retrying it.")
	}
	progress := ts.recordToolProgress(s.readOnlyKey, s.toolPolicy, s.toolResult, s.duplicateReadOnly)
	progressDecision := ts.evaluateToolProgress(progress, !s.duplicateReadOnly && s.toolPolicy.Retrieval)
	if progressDecision.Hint != "" {
		s.toolResult.ForLLM = s.toolResult.ContentForLLM() + progressDecision.Hint
	}
	if progressDecision.EndReason != "" {
		ts.setEndReason(progressDecision.EndReason)
		_ = ts.requestGracefulInterrupt(progressDecision.InterruptHint)
	}
	failureKey := s.toolName + "\x00" + string(s.argsJSON)
	failures := ts.recordRepeatedFailure(failureKey, s.toolResult.IsError)
	failureDecision := ts.evaluateRepeatedFailure(failures)
	if failureDecision.Hint != "" {
		s.toolResult.ForLLM = s.toolResult.ContentForLLM() + failureDecision.Hint
	}
	if failureDecision.EndReason != "" {
		ts.setEndReason(failureDecision.EndReason)
		_ = ts.requestGracefulInterrupt(failureDecision.InterruptHint)
	}

	if len(s.toolResult.Media) > 0 && !s.toolResult.ResponseHandled {
		s.toolResult.ArtifactTags = buildArtifactTags(mediaStore, s.toolResult.Media)
	}

	if !s.toolResult.ResponseHandled {
		exec.allResponsesHandled = false
	}

	shouldSendForUser := !s.toolResult.Silent &&
		s.toolResult.ForUser != "" &&
		(ts.opts.SendResponse || s.toolResult.ResponseHandled)
	if shouldSendForUser {
		al.bus.PublishOutbound(ctx, outboundMessageForTurn(ts, cfg.RedactDiagnostic(s.toolResult.ForUser)))
		logger.DebugCF("agent", "Sent tool result to user",
			map[string]any{
				"tool":        s.toolName,
				"content_len": len(s.toolResult.ForUser),
			})
	}
	contentForLLM := s.toolResult.ContentForLLM()

	if cfg.Tools.IsFilterSensitiveDataEnabled() {
		contentForLLM = cfg.FilterSensitiveData(contentForLLM)
	}
	compacted := al.compactToolResultForPrompt(ts, s.toolName, s.toolCallID, contentForLLM)
	contentForLLM = compacted.Content
	if compacted.Artifact != "" {
		s.toolResult.ArtifactTags = append(
			s.toolResult.ArtifactTags,
			"[file:"+compacted.Artifact+"]",
		)
	}

	var toolResultMedia []string
	if len(s.toolResult.Media) > 0 && !s.toolResult.ResponseHandled {
		toolResultMedia = append(toolResultMedia, s.toolResult.Media...)
	}
	toolResultMsg := toolResultPromptMessage(contentForLLM, s.toolCallID, toolResultMedia)
	if preExecutedResults == nil {
		al.emitEvent(
			runtimeevents.KindAgentToolExecEnd,
			ts.eventMeta("runTurn", "turn.tool.end"),
			ToolExecEndPayload{
				CallID:     s.toolCallID,
				Tool:       s.toolName,
				Duration:   s.toolDuration,
				ForLLMLen:  len(contentForLLM),
				ForUserLen: len(s.toolResult.ForUser),
				IsError:    s.toolResult.IsError,
				Async:      s.toolResult.Async,
				Error:      toolErrorSummary(cfg, s.toolResult),
			},
		)
	}
	if s.duplicateReadOnly {
		ts.recordToolKind(s.toolName)
	} else {
		ts.recordToolExecution(
			s.toolName,
			!s.toolResult.IsError,
			toolErrorSummary(cfg, s.toolResult),
			inferSkillNamesFromToolCall(ts, s.toolName, s.toolArgs),
		)
	}
	ts.finishTurnActivity(s.activityID, func(activity *session.TurnActivity) {
		activity.Status = "completed"
		if s.duplicateReadOnly {
			activity.Status = "skipped"
		} else if s.toolResult.IsError {
			activity.Status = "failed"
		}
		filteredForLLM := cfg.RedactDiagnostic(s.toolResult.ForLLM)
		filteredForUser := cfg.RedactDiagnostic(s.toolResult.ForUser)
		activity.Output = boundedActivityOutput(filteredForLLM, filteredForUser)
		activity.Diff = activityDiffPreview(filteredForUser)
		activity.ExitCode = activityExitCode(s.toolResult.ForLLM)
		activity.Artifacts = append([]string(nil), s.toolResult.ArtifactTags...)
	})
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
		if err := ts.saveTurnCheckpoint("running", ""); err != nil {
			exec.executionErr = fmt.Errorf("save tool checkpoint: %w", err)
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
			logger.InfoCF("agent", "Turn checkpoint: skipping remaining tools",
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
