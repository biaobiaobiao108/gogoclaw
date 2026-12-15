// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/constants"
	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
)

func (p *Pipeline) callLLMOnce(turnCtx context.Context, ts *turnState, exec *turnExecution, iteration int, messagesForCall []providers.Message, toolDefsForCall []providers.ToolDefinition) (*providers.LLMResponse, error) {
	al := p.al

	providerCtx, providerCancel := context.WithCancel(turnCtx)
	ts.setProviderCancel(providerCancel)
	defer func() {
		providerCancel()
		ts.clearProviderCancel(providerCancel)
	}()

	al.activeRequestsInc()
	defer al.activeRequestsDec()

	ts.recordRequestContext(messagesForCall, toolDefsForCall)
	if response, handled, streamErr := p.tryConfiguredStreamingLLM(
		providerCtx,
		ts,
		exec,
		messagesForCall,
		toolDefsForCall,
	); handled {
		return response, streamErr
	}

	runCandidate := func(
		ctx context.Context,
		candidate providers.FallbackCandidate,
	) (*providers.LLMResponse, error) {
		candidateProvider, err := providerForFallbackCandidate(
			ts.agent,
			exec.activeProvider,
			exec.activeCandidates,
			candidate,
		)
		if err != nil {
			return nil, err
		}
		callOpts := shallowCloneLLMOptions(exec.llmOpts)
		delete(callOpts, "thinking_level")
		candidateTools := toolDefsForCall
		candidateNativeSearch := exec.webSearchEnabled && p.Cfg.Tools.Web.PreferNative &&
			func() bool {
				if ns, ok := candidateProvider.(providers.NativeSearchCapable); ok {
					return ns.SupportsNativeSearch()
				}
				return false
			}()
		if candidateNativeSearch {
			candidateTools = filterClientWebSearch(candidateTools)
			callOpts["native_search"] = true
		} else {
			delete(callOpts, "native_search")
			if exec.useNativeSearch {
				candidateTools = restoreToolDefinition(
					candidateTools,
					filterToolsByTurnProfile(ts.toolRegistry().ToProviderDefs(), ts.profile),
					"web_search",
				)
			}
		}
		candidateCfg := resolveActiveModelConfig(
			p.Cfg,
			ts.agent.Workspace,
			[]providers.FallbackCandidate{candidate},
			candidate.Model,
			p.Cfg.Agents.Defaults.Provider,
		)
		candidateThinking := thinkingSettingsFromModelConfig(candidateCfg)
		if isConfiguredThinkingLevel(exec.thinkingLevel) {
			candidateThinking = thinkingSettings{level: parseThinkingLevel(exec.thinkingLevel), configured: true}
		}
		applyThinkingOption(callOpts, candidateProvider, candidateThinking, true, ts.agent.ID)
		exec.suppressReasoning = shouldSuppressReasoningFor(candidateThinking)
		ts.recordRequestContext(messagesForCall, candidateTools)
		response, err := ts.runBudgetedModelCall(ctx, messagesForCall, candidateTools, llmOptionTokenLimit(callOpts, ts.agent.MaxTokens),
			func() (*providers.LLMResponse, error) {
				return candidateProvider.Chat(ctx, messagesForCall, candidateTools, candidate.Model, callOpts)
			},
			func(response *providers.LLMResponse) error {
				return ts.recordUsageCall(response.Usage, false, usageCall{
					Provider:  candidate.Provider,
					Model:     resolvedCandidateModelName([]providers.FallbackCandidate{candidate}, candidate.Model),
					ModelID:   candidate.Model,
					CostRates: costRatesFromModelConfig(candidateCfg),
				})
			},
		)
		return response, err
	}

	if len(exec.activeCandidates) > 1 && p.Fallback != nil {
		var (
			fbResult *providers.FallbackResult
			fbErr    error
		)
		if hasMediaRefs(messagesForCall) {
			fbResult, fbErr = p.Fallback.ExecuteImageCandidate(
				providerCtx,
				exec.activeCandidates,
				func(ctx context.Context, candidate providers.FallbackCandidate) (*providers.LLMResponse, error) {
					return runCandidate(ctx, candidate)
				},
			)
		} else {
			fbResult, fbErr = p.Fallback.ExecuteCandidate(
				providerCtx,
				exec.activeCandidates,
				runCandidate,
			)
		}
		if fbErr != nil {
			return nil, fbErr
		}
		if fbResult.Provider != "" && len(fbResult.Attempts) > 0 {
			logger.InfoCF(
				"agent",
				fmt.Sprintf("Fallback: succeeded with %s/%s after %d attempts",
					fbResult.Provider, fbResult.Model, len(fbResult.Attempts)+1),
				map[string]any{"agent_id": ts.agent.ID, "iteration": iteration},
			)
		}
		for _, candidate := range exec.activeCandidates {
			if candidate.StableKey() != fbResult.IdentityKey {
				continue
			}
			exec.llmModelName = resolvedCandidateModelName(
				[]providers.FallbackCandidate{candidate},
				exec.llmModelName,
			)
			break
		}
		return fbResult.Response, nil
	}
	return ts.runBudgetedModelCall(providerCtx, messagesForCall, toolDefsForCall, llmOptionTokenLimit(exec.llmOpts, ts.agent.MaxTokens),
		func() (*providers.LLMResponse, error) {
			return exec.activeProvider.Chat(providerCtx, messagesForCall, toolDefsForCall, exec.llmModel, exec.llmOpts)
		},
		func(response *providers.LLMResponse) error {
			return ts.recordUsageCall(response.Usage, false, executionUsageCall(exec))
		},
	)
}

func (p *Pipeline) invokeLLMWithRetry(ctx context.Context, turnCtx context.Context, ts *turnState, exec *turnExecution, iteration int) (Control, error) {
	al := p.al
	maxMediaSize := p.Cfg.Agents.Defaults.GetMaxMediaSize()

	// Retry loop
	var err error
	maxRetries := p.Cfg.Agents.Defaults.MaxLLMRetries
	if maxRetries <= 0 {
		maxRetries = 2
	}
	backoffSecs := p.Cfg.Agents.Defaults.LLMRetryBackoffSecs
	if backoffSecs <= 0 {
		backoffSecs = 2
	}
	for retry := 0; retry <= maxRetries; retry++ {
		exec.response, err = p.callLLMOnce(turnCtx, ts, exec, iteration, exec.callMessages, exec.providerToolDefs)
		if exceeded, ok := isUsageBudgetExceeded(err); ok {
			exec.finalContent = exceeded.message
			return ControlBreak, nil
		}
		if err == nil {
			break
		}
		if ts.hardAbortRequested() && errors.Is(err, context.Canceled) {
			_ = ts.requestHardAbort()
			exec.abortedByHardAbort = true
			return ControlBreak, nil
		}
		if isConfiguredStreamingVisibleError(err) {
			break
		}

		if hasMediaRefs(exec.callMessages) && isVisionUnsupportedError(err) {
			return ControlBreak, visionUnsupportedModelError(
				exec.llmModelName,
				len(ts.agent.ImageCandidates) > 0,
			)
		}

		errMsg := strings.ToLower(err.Error())
		retryReason, isTransientError := transientLLMRetryReason(err)
		classified := providers.ClassifyError(err, exec.activeModel, exec.llmModelName)
		isContextError := !isTransientError && ((classified != nil && classified.Reason == providers.FailoverContextOverflow) ||
			strings.Contains(errMsg, "context_length_exceeded") ||
			strings.Contains(errMsg, "context window") ||
			strings.Contains(errMsg, "context_window") ||
			strings.Contains(errMsg, "maximum context length") ||
			strings.Contains(errMsg, "token limit") ||
			strings.Contains(errMsg, "too many tokens") ||
			strings.Contains(errMsg, "max_tokens") ||
			strings.Contains(errMsg, "invalidparameter") ||
			strings.Contains(errMsg, "prompt is too long") ||
			strings.Contains(errMsg, "request too large"))

		if isTransientError && retry < maxRetries {
			backoff := time.Duration(retry+1) * time.Duration(backoffSecs) * time.Second
			if retryAfter := providers.RetryAfter(err); retryAfter > backoff {
				backoff = retryAfter
			}
			al.emitEvent(
				runtimeevents.KindAgentLLMRetry,
				ts.eventMeta("runTurn", "turn.llm.retry"),
				LLMRetryPayload{
					Attempt:    retry + 1,
					MaxRetries: maxRetries,
					Reason:     retryReason,
					Error:      err.Error(),
					Backoff:    backoff,
				},
			)
			logger.WarnCF("agent", "Transient LLM error, retrying after backoff", map[string]any{
				"error":   err.Error(),
				"reason":  retryReason,
				"retry":   retry,
				"backoff": backoff.String(),
			})
			if sleepErr := sleepWithContext(turnCtx, backoff); sleepErr != nil {
				if ts.hardAbortRequested() {
					_ = ts.requestHardAbort()
					return ControlBreak, nil
				}
				err = sleepErr
				break
			}
			continue
		}

		if isContextError && retry < maxRetries && !ts.opts.NoHistory {
			al.emitEvent(
				runtimeevents.KindAgentLLMRetry,
				ts.eventMeta("runTurn", "turn.llm.retry"),
				LLMRetryPayload{
					Attempt:    retry + 1,
					MaxRetries: maxRetries,
					Reason:     "context_limit",
					Error:      err.Error(),
				},
			)
			logger.WarnCF(
				"agent",
				"Context window error detected, attempting compression",
				map[string]any{
					"error": err.Error(),
					"retry": retry,
				},
			)

			if retry == 0 && !constants.IsInternalChannel(ts.channel) {
				al.bus.PublishOutbound(ctx, outboundMessageForTurn(
					ts,
					"Context window exceeded. Compressing history and retrying...",
				))
			}

			if compactErr := p.ContextManager.Compact(turnCtx, &CompactRequest{
				SessionKey: ts.sessionKey,
				Reason:     ContextCompressReasonRetry,
				Budget:     ts.agent.ContextWindow,
			}); compactErr != nil {
				if exceeded, ok := isUsageBudgetExceeded(compactErr); ok {
					exec.finalContent = exceeded.message
					return ControlBreak, nil
				}
				return ControlBreak, fmt.Errorf("compact session context: %w", compactErr)
			}
			asmResp, asmErr := p.ContextManager.Assemble(turnCtx, &AssembleRequest{
				SessionKey: ts.sessionKey,
				Budget:     ts.agent.ContextWindow,
				MaxTokens:  ts.agent.MaxTokens,
			})
			if asmErr != nil {
				if exceeded, ok := isUsageBudgetExceeded(asmErr); ok {
					exec.finalContent = exceeded.message
					return ControlBreak, nil
				}
				return ControlBreak, fmt.Errorf("reassemble session context: %w", asmErr)
			}
			if asmResp == nil {
				return ControlBreak, fmt.Errorf("reassemble session context: empty response")
			}
			exec.history = asmResp.History
			exec.summary = asmResp.Summary
			contextualSkills := ts.activeSkills
			if ts.agent.ContextBuilder != nil {
				contextualSkills = ts.agent.ContextBuilder.ResolveActiveSkillsForContext(ts.activeSkills)
			}
			ts.recordSkillContextSnapshot(skillContextTriggerContextRetryRebuild, contextualSkills)
			stableHistory, protectedTurnTail := splitHistoryForActiveTurn(
				exec.history,
				ts.persistedMessagesSnapshot(),
			)
			buildMessages := func(trimmedHistory []providers.Message) []providers.Message {
				fullHistory := append(append([]providers.Message(nil), trimmedHistory...), protectedTurnTail...)
				rebuildPromptReq := promptBuildRequestForTurn(ts, fullHistory, exec.summary, "", nil, p.Cfg)
				rebuildPromptReq.ActiveSkills = append([]string(nil), contextualSkills...)
				rebuilt := ts.agent.ContextBuilder.BuildMessagesFromPrompt(rebuildPromptReq)
				return resolveMediaRefs(
					rebuilt,
					p.MediaStore,
					maxMediaSize,
					len(rebuilt)-len(protectedTurnTail),
				)
			}
			originalHistoryCount := len(exec.history)
			var fit bool
			var trimmedStableHistory []providers.Message
			trimmedStableHistory, exec.callMessages, fit = trimHistoryToFitContextWindow(
				stableHistory,
				func(trimmedHistory []providers.Message) []providers.Message {
					rebuilt := buildMessages(trimmedHistory)
					if exec.gracefulTerminal {
						return append(append([]providers.Message(nil), rebuilt...), ts.interruptHintMessage())
					}
					return rebuilt
				},
				ts.agent.ContextWindow,
				exec.providerToolDefs,
				ts.agent.MaxTokens,
			)
			exec.history = append(trimmedStableHistory, protectedTurnTail...)
			exec.messages = buildMessages(trimmedStableHistory)
			exec.currentTurnStart = len(exec.messages) - len(protectedTurnTail)
			if exec.gracefulTerminal {
				msgs := append([]providers.Message(nil), exec.messages...)
				exec.callMessages = append(msgs, ts.interruptHintMessage())
			}
			if dropped := originalHistoryCount - len(exec.history); dropped > 0 {
				logger.WarnCF("agent", "Trimmed rebuilt history after context retry compaction", map[string]any{
					"session_key":     ts.sessionKey,
					"retry":           retry,
					"dropped_msgs":    dropped,
					"remaining_msgs":  len(exec.history),
					"context_window":  ts.agent.ContextWindow,
					"max_tokens":      ts.agent.MaxTokens,
					"still_overlimit": !fit,
				})
			} else if !fit {
				logger.WarnCF("agent", "Context still exceeds budget after retry compaction rebuild", map[string]any{
					"session_key":         ts.sessionKey,
					"retry":               retry,
					"history_msgs":        len(exec.history),
					"protected_turn_msgs": len(protectedTurnTail),
					"context_window":      ts.agent.ContextWindow,
					"max_tokens":          ts.agent.MaxTokens,
				})
			}
			if !fit {
				err = fmt.Errorf(
					"context window still exceeded after retry compaction; refusing to drop active turn messages: %w",
					err,
				)
				break
			}
			continue
		}
		break
	}

	if err != nil {
		al.emitEvent(
			runtimeevents.KindAgentError,
			ts.eventMeta("runTurn", "turn.error"),
			ErrorPayload{
				Stage:   "llm",
				Message: err.Error(),
			},
		)
		logger.ErrorCF("agent", "LLM call failed",
			map[string]any{
				"agent_id":  ts.agent.ID,
				"iteration": iteration,
				"model":     exec.llmModel,
				"error":     err.Error(),
			})
		return ControlBreak, fmt.Errorf("LLM call failed after retries: %w", err)
	}
	return ControlContinue, nil
}
