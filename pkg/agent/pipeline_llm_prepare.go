// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"strings"

	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
)

func (p *Pipeline) prepareLLMCall(turnCtx context.Context, ts *turnState, exec *turnExecution, iteration int) (Control, error) {
	al := p.al
	maxMediaSize := p.Cfg.Agents.Defaults.GetMaxMediaSize()

	// PreLLM: resolve media refs (except on iteration 1 where user media is already resolved)
	if iteration > 1 {
		exec.messages = resolveMediaRefs(exec.messages, p.MediaStore, maxMediaSize, exec.currentTurnStart)
	}

	// PreLLM: graceful terminal handling
	exec.gracefulTerminal, _ = ts.gracefulInterruptRequested()
	exec.providerToolDefs = ts.toolRegistry().ToProviderDefs()
	exec.providerToolDefs = filterToolsByTurnProfile(exec.providerToolDefs, ts.profile)
	if iteration >= 1 {
		var fitErr error
		exec.messages, exec.currentTurnStart, fitErr = fitContextForRequest(
			turnCtx,
			exec.activeProvider,
			exec.activeModel,
			exec.messages,
			exec.currentTurnStart,
			ts.agent.ContextWindow,
			ts.agent.MaxTokens,
			exec.providerToolDefs,
		)
		if fitErr != nil {
			if exceeded, ok := isUsageBudgetExceeded(fitErr); ok {
				exec.finalContent = exceeded.message
				return ControlBreak, nil
			}
			return ControlBreak, fitErr
		}
	}

	// Native web search support
	exec.webSearchEnabled = p.Cfg.Tools.IsToolEnabled("web") && ts.toolRegistry().Allows("web_search") && turnProfileToolAllowed(ts.profile, "web_search")
	exec.useNativeSearch = exec.webSearchEnabled && p.Cfg.Tools.Web.PreferNative &&
		func() bool {
			if ns, ok := exec.activeProvider.(providers.NativeSearchCapable); ok {
				return ns.SupportsNativeSearch()
			}
			return false
		}()
	if exec.useNativeSearch {
		filtered := make([]providers.ToolDefinition, 0, len(exec.providerToolDefs))
		for _, td := range exec.providerToolDefs {
			if td.Function.Name != "web_search" {
				filtered = append(filtered, td)
			}
		}
		exec.providerToolDefs = filtered
	}

	exec.callMessages = exec.messages
	if exec.gracefulTerminal {
		exec.callMessages = append(append([]providers.Message(nil), exec.messages...), ts.interruptHintMessage())
		exec.providerToolDefs = nil
		ts.markGracefulTerminalUsed()
	}
	if err := p.routeMediaTurn(ts, exec); err != nil {
		return ControlBreak, err
	}

	exec.llmOpts = map[string]any{
		"max_tokens":       ts.agent.MaxTokens,
		"temperature":      ts.agent.Temperature,
		"prompt_cache_key": ts.agent.ID,
	}
	if exec.useNativeSearch {
		exec.llmOpts["native_search"] = true
	}
	applyTurnThinkingOptions(exec, ts.agent, exec.activeProvider, true)

	exec.llmModel = exec.activeModel
	nativeSearchBeforeHook := exec.useNativeSearch

	// BeforeLLM hook
	if p.Hooks != nil {
		llmReq, decision := p.Hooks.BeforeLLM(turnCtx, &LLMHookRequest{
			Meta:             ts.eventMeta("runTurn", "turn.llm.request"),
			Context:          cloneTurnContext(ts.turnCtx),
			Model:            exec.llmModel,
			Messages:         exec.callMessages,
			Tools:            exec.providerToolDefs,
			Options:          exec.llmOpts,
			GracefulTerminal: exec.gracefulTerminal,
		})
		switch decision.normalizedAction() {
		case HookActionContinue, HookActionModify:
			if llmReq != nil {
				prevModel := exec.llmModel
				exec.llmModel = llmReq.Model
				exec.callMessages = llmReq.Messages
				exec.providerToolDefs = filterToolsByTurnProfile(llmReq.Tools, ts.profile)
				exec.llmOpts = llmReq.Options
				if strings.TrimSpace(exec.llmModel) != "" && exec.llmModel != prevModel {
					if err := p.applyBeforeLLMModelRewrite(ts, exec); err != nil {
						return ControlBreak, err
					}
					applyTurnThinkingOptions(exec, ts.agent, exec.activeProvider, true)
				}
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
	var contextErr error
	exec.callMessages, exec.currentTurnStart, contextErr = validatePostHookContext(
		turnCtx,
		exec.activeProvider,
		exec.activeModel,
		exec.callMessages,
		exec.currentTurnStart,
		ts.agent.ContextWindow,
		ts.agent.MaxTokens,
		exec.providerToolDefs,
	)
	if contextErr != nil {
		if exceeded, ok := isUsageBudgetExceeded(contextErr); ok {
			exec.finalContent = exceeded.message
			return ControlBreak, nil
		}
		return ControlBreak, contextErr
	}
	exec.useNativeSearch = exec.webSearchEnabled && p.Cfg.Tools.Web.PreferNative &&
		func() bool {
			if ns, ok := exec.activeProvider.(providers.NativeSearchCapable); ok {
				return ns.SupportsNativeSearch()
			}
			return false
		}()
	if nativeSearchBeforeHook && !exec.useNativeSearch {
		exec.providerToolDefs = restoreToolDefinition(
			exec.providerToolDefs,
			filterToolsByTurnProfile(ts.toolRegistry().ToProviderDefs(), ts.profile),
			"web_search",
		)
	}
	if exec.useNativeSearch {
		exec.providerToolDefs = filterClientWebSearch(exec.providerToolDefs)
		if exec.llmOpts == nil {
			exec.llmOpts = make(map[string]any)
		}
		exec.llmOpts["native_search"] = true
	} else {
		delete(exec.llmOpts, "native_search")
	}
	al.emitEvent(
		runtimeevents.KindAgentLLMRequest,
		ts.eventMeta("runTurn", "turn.llm.request"),
		LLMRequestPayload{
			Model:         exec.llmModel,
			MessagesCount: len(exec.callMessages),
			ToolsCount:    len(exec.providerToolDefs),
			MaxTokens:     ts.agent.MaxTokens,
			Temperature:   ts.agent.Temperature,
		},
	)

	logger.DebugCF("agent", "LLM request",
		map[string]any{
			"agent_id":          ts.agent.ID,
			"turn_id":           ts.turnID,
			"iteration":         iteration,
			"model":             exec.llmModel,
			"messages_count":    len(exec.callMessages),
			"tools_count":       len(exec.providerToolDefs),
			"max_tokens":        ts.agent.MaxTokens,
			"temperature":       ts.agent.Temperature,
			"system_prompt_len": firstMessageContentLen(exec.callMessages),
		})
	if logger.ContentDiagnosticsEnabled() {
		logger.DebugCF("agent", "LLM request preview", map[string]any{
			"turn_id":       ts.turnID,
			"iteration":     iteration,
			"messages_json": formatMessagesForLog(exec.callMessages),
			"tools_json":    formatToolsForLog(exec.providerToolDefs),
		})
	}
	return ControlContinue, nil
}
