// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tools"
	"github.com/biaobiaobiao108/gogoclaw/pkg/utils"
)

func (s *toolLoopState) executeToolCall(p *Pipeline, i int, tc providers.ToolCall) toolLoopOutcome {
	al := p.al
	cfg := p.Cfg
	turnCtx := s.turnCtx
	ts := s.ts
	exec := s.exec
	iteration := s.iteration
	toolBatchID := s.toolBatchID
	preExecutedResults := s.preExecutedResults
	parallelActivities := s.parallelActivities
	parallelDurations := s.parallelDurations
	s.argsJSON, _ = json.Marshal(s.toolArgs)
	argsPreview := utils.Truncate(cfg.RedactDiagnostic(string(s.argsJSON)), 200)
	executedToolName := s.toolName
	s.toolPolicy = ts.toolPolicy(executedToolName)
	ts.markToolItemRunning(toolBatchID, i, s.toolName, s.toolArgs)
	s.readOnlyKey = toolCallFingerprint(executedToolName, s.toolArgs)
	s.duplicateReadOnly = false
	s.duplicateRepeat = 0
	if preExecutedResults == nil && s.toolPolicy.ReadOnly && s.toolPolicy.Idempotent && ts.readOnlyCallSeen(s.readOnlyKey) {
		s.duplicateReadOnly = true
		s.duplicateRepeat = ts.recordReadOnlyRepeat(s.readOnlyKey)
	}
	logger.InfoCF("agent", "Tool call",
		map[string]any{
			"turn_id":   ts.turnID,
			"agent_id":  ts.agent.ID,
			"tool":      s.toolName,
			"iteration": iteration,
		})
	if preExecutedResults == nil {
		al.emitEvent(
			runtimeevents.KindAgentToolExecStart,
			ts.eventMeta("runTurn", "turn.tool.start"),
			ToolExecStartPayload{
				CallID:    tc.ID,
				Tool:      s.toolName,
				Arguments: cloneEventArguments(s.toolArgs),
			},
		)
	}
	s.activityID = ""
	if preExecutedResults != nil {
		s.activityID = parallelActivities[i]
	} else {
		s.activityID = ts.startTurnActivity("tool", s.toolName, toolCallIDFromCall(tc), s.toolName, argsPreview)
	}

	if !s.duplicateReadOnly && shouldPublishToolFeedback(cfg, ts) {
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
			cfg.RedactDiagnostic(feedbackMsg),
			outboundTurnMessageOptions{kind: messageKindToolFeedback},
		))
		fbCancel()
	}

	s.toolCallID = toolCallIDFromCall(tc)
	asyncToolName := s.toolName
	asyncCallback := func(_ context.Context, result *tools.ToolResult) {
		if result == nil {
			return
		}
		al.deliverAsyncResult(ts, asyncDelivery{
			Origin:         asyncOriginTool,
			Source:         asyncToolName,
			ToolCallID:     s.toolCallID,
			Result:         result,
			PublishForUser: true,
		})
	}

	toolStart := time.Now()
	if !ts.opts.NoHistory {
		if err := ts.saveTurnCheckpoint("running", s.toolName); err != nil {
			exec.executionErr = fmt.Errorf("save tool checkpoint: %w", err)
			return toolLoopReturn
		}
	}
	execCtx := tools.WithToolInboundContext(
		turnCtx,
		ts.channel,
		ts.chatID,
		ts.opts.Dispatch.MessageID(),
		ts.opts.Dispatch.ReplyToMessageID(),
	)
	execCtx = tools.WithToolSessionContext(
		execCtx,
		ts.agent.ID,
		ts.sessionKey,
		ts.opts.Dispatch.SessionScope,
	)
	execCtx = tools.WithToolCallID(execCtx, s.toolCallID)
	s.toolResult = nil
	if s.duplicateReadOnly {
		content := "This exact read-only call already ran successfully earlier in this turn. It was not executed again. Use the earlier result instead of repeating the call."
		if s.duplicateRepeat > 1 {
			content = "This exact read-only call was already skipped once. Do not repeat it again. Use the earlier results or explain what information is still missing."
		}
		s.toolResult = tools.SilentResult(content)
	} else if preExecutedResults != nil && preExecutedResults[i] != nil {
		s.toolResult = preExecutedResults[i]
	} else {
		s.toolResult = ts.toolRegistry().ExecuteWithContext(
			execCtx,
			s.toolName,
			s.toolArgs,
			ts.channel,
			ts.chatID,
			asyncCallback,
		)
	}
	s.toolDuration = time.Since(toolStart)
	if preExecutedResults != nil {
		s.toolDuration = parallelDurations[i]
	}

	if ts.hardAbortRequested() {
		ts.markToolItemTerminal(toolBatchID, i, toolItemStatusEffectsUnknown, toolItemSideEffectUnknown, "The turn was stopped during tool execution; external effects could not be verified.")
		ts.finishTurnActivity(s.activityID, func(activity *session.TurnActivity) {
			activity.Status = "effects_unknown"
			if s.toolResult != nil {
				activity.Output = boundedActivityOutput(
					cfg.RedactDiagnostic(s.toolResult.ContentForLLM()),
					cfg.RedactDiagnostic(s.toolResult.ForUser),
				)
			}
			activity.Detail = strings.TrimSpace(activity.Detail +
				"\nThe turn was stopped during tool execution; external effects could not be verified.")
		})
		exec.abortedByHardAbort = true
		return toolLoopReturn
	}

	if !s.duplicateReadOnly && al.hooks != nil {
		toolResp, decision := al.hooks.AfterTool(turnCtx, &ToolResultHookResponse{
			Meta:      ts.eventMeta("runTurn", "turn.tool.after"),
			Context:   cloneTurnContext(ts.turnCtx),
			Tool:      s.toolName,
			Arguments: s.toolArgs,
			Result:    s.toolResult,
			Duration:  s.toolDuration,
		})
		switch decision.normalizedAction() {
		case HookActionContinue, HookActionModify:
			if toolResp != nil {
				if toolResp.Tool != "" {
					s.toolName = toolResp.Tool
				}
				if toolResp.Result != nil {
					s.toolResult = toolResp.Result
				}
			}
		case HookActionAbortTurn:
			ts.finishToolItemFromResult(al, toolBatchID, i, ts.toolPolicy(s.toolName), s.toolResult, s.duplicateReadOnly)
			exec.abortedByHook = true
			return toolLoopReturn
		case HookActionHardAbort:
			ts.finishToolItemFromResult(al, toolBatchID, i, ts.toolPolicy(s.toolName), s.toolResult, s.duplicateReadOnly)
			_ = ts.requestHardAbort()
			exec.abortedByHardAbort = true
			return toolLoopReturn
		}
	}

	if s.toolResult == nil {
		s.toolResult = tools.ErrorResult("hook returned nil tool result")
	}
	return toolLoopNextStage
}
