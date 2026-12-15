// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func (p *Pipeline) finishLLMCall(turnCtx context.Context, ts *turnState, exec *turnExecution, iteration int) (Control, error) {
	al := p.al

	// AfterLLM hook
	if p.Hooks != nil {
		llmResp, decision := p.Hooks.AfterLLM(turnCtx, &LLMHookResponse{
			Meta:     ts.eventMeta("runTurn", "turn.llm.response"),
			Context:  cloneTurnContext(ts.turnCtx),
			Model:    exec.llmModel,
			Response: exec.response,
		})
		switch decision.normalizedAction() {
		case HookActionContinue, HookActionModify:
			if llmResp != nil && llmResp.Response != nil {
				exec.response = llmResp.Response
			}
		case HookActionAbortTurn:
			cancelConfiguredStreamingLLM(turnCtx, exec)
			exec.abortedByHook = true
			return ControlBreak, nil
		case HookActionHardAbort:
			cancelConfiguredStreamingLLM(turnCtx, exec)
			_ = ts.requestHardAbort()
			exec.abortedByHardAbort = true
			return ControlBreak, nil
		}
	}

	// Save finishReason and usage on the turn state. Use ts directly (the
	// authoritative turn state for this call) rather than a context lookup:
	// the raw ctx passed to CallLLM is not seeded with turnState (only turnCtx
	// is), so turnStateFromContext(ctx) returns nil here and silently dropped
	// both the finish reason and the per-turn token usage. ts is also exactly
	// what the streaming publisher reads via GetLastUsage at finalize.
	if ts != nil {
		ts.SetLastFinishReason(exec.response.FinishReason)
	}

	if exec.suppressReasoning {
		exec.response.Reasoning = ""
		exec.response.ReasoningContent = ""
		exec.response.ReasoningDetails = nil
	}
	exec.normalizedResponse = providers.NormalizeLLMResponse(exec.response)
	reasoningContent := responseReasoningContent(exec.response)
	shouldPublishPicoToolCallInterim := ts.channel == "pico" && len(exec.normalizedResponse.ToolCalls()) > 0
	if shouldPublishPicoToolCallInterim {
		// Pico tool-call turns publish their reasoning/content/tool summary as a
		// structured sequence after the tool-call payload is normalized below.
	} else if ts.channel == "pico" {
		if exec.streamingPublisher != nil && exec.streamingPublisher.ReasoningPublished() {
			if err := exec.streamingPublisher.FinalizeReasoning(turnCtx, reasoningContent); err != nil {
				logger.WarnCF("agent", "Failed to finalize streamed pico reasoning", map[string]any{
					"channel": ts.channel,
					"chat_id": ts.chatID,
					"error":   err.Error(),
				})
			}
		} else {
			// Publish pico thoughts before the turn context is canceled at return time.
			// The async variant can race with turn teardown and intermittently drop the
			// thought message in CI even though the LLM produced reasoning content.
			al.publishPicoReasoning(turnCtx, reasoningContent, ts.chatID, ts.sessionKey, exec.llmModelName, assistantResponseID(ts, exec)+"-thought")
		}
	} else {
		al.startBackground(func() {
			al.handleReasoning(
				turnCtx,
				reasoningContent,
				ts.channel,
				al.targetReasoningChannelID(ts.channel),
			)
		})
	}
	al.emitEvent(
		runtimeevents.KindAgentLLMResponse,
		ts.eventMeta("runTurn", "turn.llm.response"),
		LLMResponsePayload{
			ContentLen:         len(exec.response.Content),
			ToolCalls:          len(exec.response.ToolCalls),
			HasReasoning:       exec.response.Reasoning != "" || exec.response.ReasoningContent != "",
			ItemCount:          len(exec.normalizedResponse.Items),
			StopReason:         string(exec.normalizedResponse.StopReason),
			ProviderStopReason: exec.normalizedResponse.ProviderStopReason,
		},
	)

	llmResponseFields := map[string]any{
		"agent_id":       ts.agent.ID,
		"iteration":      iteration,
		"content_chars":  len(exec.response.Content),
		"tool_calls":     len(exec.response.ToolCalls),
		"turn_id":        ts.turnID,
		"target_channel": al.targetReasoningChannelID(ts.channel),
		"channel":        ts.channel,
	}
	if exec.response.Usage != nil {
		llmResponseFields["prompt_tokens"] = exec.response.Usage.PromptTokens
		llmResponseFields["completion_tokens"] = exec.response.Usage.CompletionTokens
		llmResponseFields["total_tokens"] = exec.response.Usage.TotalTokens
	}
	logger.DebugCF("agent", "LLM response", llmResponseFields)

	stopReason := exec.normalizedResponse.StopReason
	terminalFinish := stopReason.Terminal()

	// No-tool-call path: steering check and direct response. A terminal provider
	// stop must not execute tool calls whose arguments may be incomplete or from
	// a refused/paused turn.
	if !exec.normalizedResponse.AllowsToolExecution() || exec.gracefulTerminal || terminalFinish {
		responseContent := exec.normalizedResponse.Text()
		if responseContent == "" && exec.normalizedResponse.ReasoningText() != "" && ts.channel != "pico" {
			responseContent = exec.normalizedResponse.ReasoningText()
		}
		if steerMsgs := al.dequeueSteeringMessagesForScope(ts.sessionKey); len(steerMsgs) > 0 {
			cancelConfiguredStreamingLLM(turnCtx, exec)
			logger.InfoCF("agent", "Steering arrived after direct LLM response; continuing turn",
				map[string]any{
					"agent_id":       ts.agent.ID,
					"iteration":      iteration,
					"steering_count": len(steerMsgs),
				})
			exec.pendingMessages = append(exec.pendingMessages, steerMsgs...)
			return ControlContinue, nil
		}

		switch stopReason {
		case providers.StopReasonLength:
			ts.setEndReason(TurnEndReasonTruncated)
			responseContent = appendTerminalResponseNotice(responseContent,
				"The response reached the model's output limit and may be incomplete.")
		case providers.StopReasonContentFilter:
			ts.setEndReason(TurnEndReasonContentFiltered)
			responseContent = appendTerminalResponseNotice(responseContent,
				"The response was truncated by the model's safety policy.")
		case providers.StopReasonPaused:
			ts.setEndReason(TurnEndReasonProviderPaused)
			responseContent = appendTerminalResponseNotice(responseContent,
				"The model paused this long-running turn. Continue the task to resume it.")
		case providers.StopReasonError:
			ts.setEndReason(TurnEndReasonProviderError)
			responseContent = appendTerminalResponseNotice(responseContent,
				"The model provider ended the response before it could complete the task.")
		}
		if strings.TrimSpace(responseContent) == "" {
			ts.setEndReason(TurnEndReasonEmptyResponse)
		}

		exec.finalContent = responseContent
		logger.InfoCF("agent", "LLM response without tool calls (direct answer)",
			map[string]any{
				"agent_id":      ts.agent.ID,
				"iteration":     iteration,
				"content_chars": len(exec.finalContent),
			})
		return ControlBreak, nil
	}
	// Tool-call path: normalize and prepare for tool execution
	defer cancelConfiguredStreamingLLM(turnCtx, exec)
	responseToolCalls := exec.normalizedResponse.ToolCalls()
	exec.normalizedToolCalls = make([]providers.ToolCall, 0, len(responseToolCalls))
	for _, tc := range responseToolCalls {
		exec.normalizedToolCalls = append(exec.normalizedToolCalls, providers.NormalizeToolCall(tc))
	}

	toolNames := make([]string, 0, len(exec.normalizedToolCalls))
	for _, tc := range exec.normalizedToolCalls {
		toolNames = append(toolNames, tc.Name)
	}
	logger.InfoCF("agent", "LLM requested tool calls",
		map[string]any{
			"agent_id":  ts.agent.ID,
			"tools":     toolNames,
			"count":     len(exec.normalizedToolCalls),
			"iteration": iteration,
		})

	exec.allResponsesHandled = len(exec.normalizedToolCalls) > 0
	assistantMsg := providers.Message{
		ID:               assistantResponseID(ts, exec),
		Role:             "assistant",
		Content:          exec.response.Content,
		ModelName:        exec.llmModelName,
		ReasoningContent: reasoningContent,
	}
	for _, tc := range exec.normalizedToolCalls {
		argumentsJSON, _ := json.Marshal(tc.Arguments)
		toolFeedbackExplanation := toolFeedbackExplanationForToolCall(
			exec.response,
			tc,
			exec.messages,
		)
		extraContent := tc.ExtraContent
		if strings.TrimSpace(toolFeedbackExplanation) != "" {
			if extraContent == nil {
				extraContent = &providers.ExtraContent{}
			}
			extraContent.ToolFeedbackExplanation = toolFeedbackExplanation
		}
		thoughtSignature := ""
		if tc.Function != nil {
			thoughtSignature = tc.Function.ThoughtSignature
		}
		assistantMsg.ToolCalls = append(assistantMsg.ToolCalls, providers.ToolCall{
			ID:   tc.ID,
			Type: "function",
			Name: tc.Name,
			Function: &providers.FunctionCall{
				Name:             tc.Name,
				Arguments:        string(argumentsJSON),
				ThoughtSignature: thoughtSignature,
			},
			ExtraContent:     extraContent,
			ThoughtSignature: thoughtSignature,
		})
	}
	exec.messages = append(exec.messages, assistantMsg)
	if !ts.opts.NoHistory {
		if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, assistantMsg); err != nil {
			return ControlBreak, fmt.Errorf("save tool calls: %w", err)
		}
		ts.recordPersistedMessage(assistantMsg)
		if err := ts.ingestMessage(turnCtx, al, assistantMsg); err != nil {
			return ControlBreak, err
		}
		// Persist the intent before any tool runs. If the process stops after a
		// side effect, recovery must be able to mark that call as uncertain.
		if err := ts.agent.Sessions.Save(ts.sessionKey); err != nil {
			return ControlBreak, fmt.Errorf("save tool calls before execution: %w", err)
		}
	}
	textStreamed, reasoningStreamed := p.finishToolCallStream(turnCtx, ts, exec, assistantMsg)
	if reasoningStreamed {
		reasoningContent = ""
	}
	exec.interimPublished = al.publishToolCallInterim(
		turnCtx, ts, assistantMsg, reasoningContent, textStreamed,
	)
	if exec.interimPublished && ts.channel != "pico" {
		exec.interimQueued = true
	}

	return ControlToolLoop, nil
}
