// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	runtimeevents "github.com/biaobiaobiao108/gogoclaw/pkg/events"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/media"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

const maxTurnCheckpointEvents = 128

func (al *AgentLoop) runTurn(ctx context.Context, ts *turnState, pipeline *Pipeline) (result turnResult, retErr error) {
	mediaStore := pipeline.MediaStore
	if mediaStore == nil {
		mediaStore = al.runtimeSnapshot().mediaStore
	}
	if ts.al == nil {
		ts.al = al
	}
	if err := ts.transitionPhase(TurnPhaseSetup); err != nil {
		return turnResult{}, err
	}
	if ts.concurrencySem == nil {
		ts.concurrencySem = make(chan struct{}, al.getSubTurnConfig().maxConcurrent)
	}
	if ts != nil && ts.agent != nil && ts.agent.Tools != nil {
		ts.tools = ts.agent.Tools.Clone()
		ts.tools.Register(&turnPlanTool{turn: ts})
	}
	if ts != nil && ts.agent != nil {
		modelMu := ts.agent.modelStateMutex()
		modelMu.RLock()
		defer modelMu.RUnlock()
	}
	turnCtx, turnCancel := context.WithCancel(ctx)
	defer turnCancel()
	ts.setTurnCancel(turnCancel)

	// Inject turnState and AgentLoop into context so tools (e.g. spawn) can retrieve them.
	turnCtx = withTurnState(turnCtx, ts)
	turnCtx = WithAgentLoop(turnCtx, al)

	al.registerActiveTurn(ts)
	defer al.flushDeferredFollowUps(ts)
	defer al.clearActiveTurn(ts)
	if receipt := ts.opts.picoUserReceipt; receipt != nil {
		defer func() {
			// An explicit stop consumes a pending input. A canceled worker
			// leaves it pending so Gateway can retry it after restart.
			if ctx.Err() == nil && ts.hardAbortRequested() {
				if _, err := receipt.Cancel(ctx); err != nil {
					logger.Warnf("cancel stopped Pico input: %v", err)
				}
			}
		}()
	}
	turnStatus := TurnEndStatusCompleted
	if ts.agent != nil {
		var providerRefs []providers.LLMProvider
		addProvider := func(provider providers.LLMProvider) {
			if !providerRefComparable(provider) {
				return
			}
			for _, existing := range providerRefs {
				if existing == provider {
					return
				}
			}
			providerRefs = append(providerRefs, provider)
			al.acquireProviderRef(provider)
		}
		addProvider(ts.agent.Provider)
		addProvider(ts.agent.LightProvider)
		defer func() {
			for _, provider := range providerRefs {
				al.releaseProviderRef(provider)
			}
		}()
	}
	defer func() {
		ts.Finish(ts.phaseSnapshot() == TurnPhaseAborted || ts.hardAbortRequested())
	}()
	defer func() {
		if r := recover(); r != nil {
			turnStatus = TurnEndStatusError
			_ = ts.finishLifecycle(TurnPhaseFailed)
			ts.Finish(true)
			panic(r)
		}
	}()
	defer func() {
		ts.mu.Lock()
		refs := ts.steeringMedia
		ts.steeringMedia = nil
		ts.mu.Unlock()
		media.Unpin(mediaStore, refs)
	}()

	defer func() {
		if retErr != nil {
			ts.setEndReason(TurnEndReasonError)
		}
		attemptedSkills := ts.attemptedSkillsSnapshot()
		skillContextSnapshots := ts.skillContextSnapshotsSnapshot()
		finalSuccessfulPath := []string(nil)
		if turnStatus == TurnEndStatusCompleted {
			if latest := ts.latestSkillContextSnapshot(); len(latest) > 0 {
				finalSuccessfulPath = latest
			} else {
				finalSuccessfulPath = append([]string(nil), attemptedSkills...)
			}
		}
		al.emitEvent(
			runtimeevents.KindAgentTurnEnd,
			ts.eventMeta("runTurn", "turn.end"),
			TurnEndPayload{
				Status:                turnStatus,
				Reason:                ts.endReasonSnapshot(),
				Workspace:             ts.workspace,
				Iterations:            ts.currentIteration(),
				Duration:              time.Since(ts.startedAt),
				FinalContentLen:       ts.finalContentLen(),
				UserMessage:           ts.userMessage,
				FinalContent:          ts.finalContentSnapshot(),
				ActiveSkills:          append([]string(nil), ts.activeSkills...),
				AttemptedSkills:       attemptedSkills,
				FinalSuccessfulPath:   finalSuccessfulPath,
				SkillContextSnapshots: skillContextSnapshots,
				ToolKinds:             ts.toolKindsSnapshot(),
				ToolExecutions:        ts.toolExecutionsSnapshot(),
				PhaseHistory:          ts.phaseHistory(),
			},
		)
	}()
	defer func() {
		terminal := TurnPhaseCompleted
		switch {
		case ts.hardAbortRequested() || turnStatus == TurnEndStatusAborted:
			terminal = TurnPhaseAborted
		case retErr != nil || turnStatus == TurnEndStatusError || result.status == TurnEndStatusError:
			terminal = TurnPhaseFailed
		}
		if err := ts.finishLifecycle(terminal); err != nil {
			logger.ErrorCF("agent", "Illegal turn lifecycle transition", map[string]any{
				"turn_id": ts.turnID,
				"phase":   ts.phaseSnapshot(),
				"target":  terminal,
				"error":   err.Error(),
			})
			if retErr == nil {
				retErr = err
			}
		}
	}()
	defer func() {
		if r := recover(); r != nil {
			turnStatus = TurnEndStatusError
			_ = ts.finishLifecycle(TurnPhaseFailed)
			ts.Finish(true)
			panic(r)
		}
	}()
	al.emitEvent(
		runtimeevents.KindAgentTurnStart,
		ts.eventMeta("runTurn", "turn.start"),
		TurnStartPayload{
			UserMessage: ts.userMessage,
			MediaCount:  len(ts.media),
		},
	)
	if !ts.opts.NoHistory {
		if err := ts.saveTurnCheckpoint("running", ""); err != nil {
			turnStatus = TurnEndStatusError
			retErr = fmt.Errorf("save turn checkpoint: %w", err)
			return turnResult{}, retErr
		}
		defer func() {
			retErr = ts.finishTurnCheckpoint(turnStatus, result, retErr)
		}()
	}

	if ts.hardAbortRequested() {
		turnStatus = TurnEndStatusAborted
		return al.abortTurn(ts)
	}

	// SetupTurn extracts the one-time initialization phase.
	exec, err := pipeline.SetupTurn(turnCtx, ts)
	if err != nil {
		turnStatus = TurnEndStatusError
		return turnResult{}, err
	}
	defer exec.closeOwnedProviders()

	if err := ts.transitionPhase(TurnPhaseRunning); err != nil {
		turnStatus = TurnEndStatusError
		return turnResult{}, err
	}

	// Convenience references to exec fields used throughout the turn loop.
	messages := exec.messages
	maxMediaSize := pipeline.Cfg.Agents.Defaults.GetMaxMediaSize()
	finalContent := exec.finalContent
	finalizedEarly := false

turnLoop:
	for {
		switch ts.phaseSnapshot() {
		case TurnPhaseRunning:
			if !ts.canStartModelCall(len(exec.pendingMessages) > 0) {
				if err := ts.transitionPhase(TurnPhaseFinalizing); err != nil {
					turnStatus = TurnEndStatusError
					return turnResult{}, err
				}
				continue
			}
			if ts.hardAbortRequested() {
				turnStatus = TurnEndStatusAborted
				return al.abortTurn(ts)
			}

			iteration := ts.currentIteration() + 1
			ts.setIteration(iteration)
			if !ts.opts.NoHistory {
				if err := ts.saveTurnCheckpoint("running", ""); err != nil {
					turnStatus = TurnEndStatusError
					return turnResult{}, fmt.Errorf("save turn checkpoint: %w", err)
				}
			}

			pendingMessages := exec.pendingMessages
			exec.pendingMessages = nil
			if iteration == 1 && !ts.opts.SkipInitialSteeringPoll {
				if steerMsgs := al.dequeueSteeringMessagesForScopeWithFallback(ts.sessionKey); len(steerMsgs) > 0 {
					defer releaseSteeringReceipts(steerMsgs)
					pendingMessages = append(pendingMessages, steerMsgs...)
				}
			}

			// Check if parent turn has ended (SubTurn support from HEAD)
			if ts.parentTurnState != nil && ts.IsParentEnded() {
				if !ts.critical {
					logger.InfoCF("agent", "Parent turn ended, non-critical SubTurn exiting gracefully", map[string]any{
						"agent_id":  ts.agentID,
						"iteration": iteration,
						"turn_id":   ts.turnID,
					})
					break turnLoop
				}
				logger.InfoCF("agent", "Parent turn ended, critical SubTurn continues running", map[string]any{
					"agent_id":  ts.agentID,
					"iteration": iteration,
					"turn_id":   ts.turnID,
				})
			}

			// Inject pending steering messages
			if len(pendingMessages) > 0 {
				resolvedPending := resolveMediaRefs(pendingMessages, mediaStore, maxMediaSize, 0)
				totalContentLen := 0
				for i, pm := range pendingMessages {
					if ts.channel == "pico" && pm.Role == "user" {
						pm.SteeringTurnID = ts.turnID
						if ts.opts.ResumeReplyTurnID != "" {
							pm.SteeringTurnID = ts.opts.ResumeReplyTurnID
						}
					}
					if pm.InboundReceipt != nil {
						if ts.opts.NoHistory {
							continue
						}
						store, ok := ts.agent.Sessions.(*session.StoreBackend)
						if !ok {
							return turnResult{}, fmt.Errorf("durable steering requires a SQLite session store")
						}
						appended, err := store.AppendPicoSteering(turnCtx, ts.sessionKey, pm)
						if err != nil {
							turnStatus = TurnEndStatusError
							return turnResult{}, fmt.Errorf("commit steering message: %w", err)
						}
						if !appended {
							continue
						}
					} else if !ts.opts.NoHistory {
						if err := session.AppendChecked(ts.agent.Sessions, ts.sessionKey, pm); err != nil {
							turnStatus = TurnEndStatusError
							return turnResult{}, fmt.Errorf("write steering message: %w", err)
						}
					}
					resolvedPending[i].InboundReceipt = nil
					messages = append(messages, resolvedPending[i])
					totalContentLen += len(pm.Content)
					if !ts.opts.NoHistory {
						pm.InboundReceipt = nil
						ts.recordPersistedMessage(pm)
						if err := ts.ingestMessage(turnCtx, al, pm); err != nil {
							turnStatus = TurnEndStatusError
							return turnResult{}, err
						}
					}
					logger.InfoCF("agent", "Injected steering message into context",
						map[string]any{
							"agent_id":    ts.agent.ID,
							"iteration":   iteration,
							"content_len": len(pm.Content),
							"media_count": len(pm.Media),
						})
				}
				al.emitEvent(
					runtimeevents.KindAgentSteeringInjected,
					ts.eventMeta("runTurn", "turn.steering.injected"),
					SteeringInjectedPayload{
						Count:           len(pendingMessages),
						TotalContentLen: totalContentLen,
					},
				)
			}

			// Async completions are consumed exactly once, here, before the
			// next model call. No pipeline stage polls a private result channel.
			if err := al.consumeAsyncDeliveries(turnCtx, ts, &messages); err != nil {
				turnStatus = TurnEndStatusError
				return turnResult{}, err
			}

			if ts.maxContextRunes > 0 {
				before := len(messages)
				messages = trimMessagesToRuneLimit(messages, ts.maxContextRunes)
				if len(messages) != before {
					logger.DebugCF("agent", "Trimmed SubTurn context to rune limit", map[string]any{
						"turn_id":           ts.turnID,
						"messages_before":   before,
						"messages_after":    len(messages),
						"max_context_runes": ts.maxContextRunes,
					})
				}
			}
			exec.messages = messages

			logger.DebugCF("agent", "LLM iteration",
				map[string]any{
					"agent_id":  ts.agent.ID,
					"iteration": iteration,
					"max":       ts.budget.MaxIterations,
				})

			ctrl, callErr := pipeline.CallLLM(ctx, turnCtx, ts, exec, iteration)
			if callErr != nil {
				ts.setEndReason(TurnEndReasonProviderError)
				turnStatus = TurnEndStatusError
				return turnResult{}, callErr
			}
			messages = exec.messages
			finalContent = exec.finalContent

			switch ctrl {
			case ControlContinue:
			case ControlBreak:
				if exec.abortedByHardAbort {
					turnStatus = TurnEndStatusAborted
					return al.abortTurn(ts)
				}
				if exec.abortedByHook {
					turnStatus = TurnEndStatusError
					return turnResult{}, fmt.Errorf("hook requested turn abort")
				}
				if finalContent == "" {
					finalContent = ts.opts.DefaultResponse
				}
				if ts.hasPendingAsyncDeliveries() && !ts.hardAbortRequested() {
					continue
				}
				finalizedEarly = true
				if err := ts.transitionPhase(TurnPhaseFinalizing); err != nil {
					turnStatus = TurnEndStatusError
					return turnResult{}, err
				}
			case ControlToolLoop:
				if err := ts.transitionPhase(TurnPhaseTools); err != nil {
					turnStatus = TurnEndStatusError
					return turnResult{}, err
				}
			}

		case TurnPhaseTools:
			toolCtrl := pipeline.ExecuteTools(ctx, turnCtx, ts, exec, ts.currentIteration())
			switch toolCtrl {
			case ToolControlContinue:
				messages = exec.messages
				if err := ts.transitionPhase(TurnPhaseRunning); err != nil {
					turnStatus = TurnEndStatusError
					return turnResult{}, err
				}
			case ToolControlBreak, ToolControlFinalize:
				if exec.executionErr != nil {
					turnStatus = TurnEndStatusError
					return turnResult{}, exec.executionErr
				}
				if exec.abortedByHardAbort {
					turnStatus = TurnEndStatusAborted
					return al.abortTurn(ts)
				}
				if exec.abortedByHook {
					turnStatus = TurnEndStatusError
					return turnResult{}, fmt.Errorf("hook requested turn abort")
				}
				if exec.allResponsesHandled {
					finalContent = ""
				}
				if ts.hasPendingAsyncDeliveries() && !ts.hardAbortRequested() {
					if err := ts.transitionPhase(TurnPhaseRunning); err != nil {
						turnStatus = TurnEndStatusError
						return turnResult{}, err
					}
					continue
				}
				finalizedEarly = true
				if err := ts.transitionPhase(TurnPhaseFinalizing); err != nil {
					turnStatus = TurnEndStatusError
					return turnResult{}, err
				}
			default:
				turnStatus = TurnEndStatusError
				return turnResult{}, fmt.Errorf("unknown tool control state %d", toolCtrl)
			}

		case TurnPhaseFinalizing:
			break turnLoop

		default:
			turnStatus = TurnEndStatusError
			return turnResult{}, fmt.Errorf("turn entered unexpected phase %s", ts.phaseSnapshot())
		}
	}

	if ts.hardAbortRequested() {
		turnStatus = TurnEndStatusAborted
		return al.abortTurn(ts)
	}

	maxIterationsReached := !finalizedEarly && ts.iterationBudgetReached()
	if maxIterationsReached {
		ts.setEndReason(TurnEndReasonMaxIterations)
	}
	if finalContent == "" && !(finalizedEarly && exec.allResponsesHandled) {
		if maxIterationsReached {
			finalContent = toolLimitResponse
		} else {
			finalContent = ts.opts.DefaultResponse
		}
	}

	if ts.hardAbortRequested() {
		turnStatus = TurnEndStatusAborted
		return al.abortTurn(ts)
	}

	if err := ts.transitionPhase(TurnPhaseFinalizing); err != nil {
		turnStatus = TurnEndStatusError
		return turnResult{}, err
	}
	result, err = pipeline.Finalize(ctx, turnCtx, ts, exec, turnStatus, finalContent)
	if err != nil {
		turnStatus = TurnEndStatusError
	}
	return result, err
}

func trimMessagesToRuneLimit(messages []providers.Message, limit int) []providers.Message {
	if limit <= 0 || len(messages) == 0 {
		return messages
	}
	total := messagesRuneCount(messages)
	if total <= limit {
		return messages
	}

	out := append([]providers.Message(nil), messages...)
	for total > limit && len(out) > 1 {
		start := 0
		if out[0].Role == "system" {
			start = 1
		}
		if start >= len(out)-1 {
			break
		}
		dropCount := 1
		switch {
		case out[start].Role == "assistant" && len(out[start].ToolCalls) > 0:
			callIDs := make(map[string]struct{}, len(out[start].ToolCalls))
			for _, call := range out[start].ToolCalls {
				if strings.TrimSpace(call.ID) != "" {
					callIDs[call.ID] = struct{}{}
				}
			}
			for start+dropCount < len(out) && out[start+dropCount].Role == "tool" {
				if _, ok := callIDs[out[start+dropCount].ToolCallID]; !ok {
					break
				}
				dropCount++
			}
		case out[start].Role == "tool":
			for start+dropCount < len(out) && out[start+dropCount].Role == "tool" {
				dropCount++
			}
		}
		removed := messagesRuneCount(out[start : start+dropCount])
		out = append(out[:start], out[start+dropCount:]...)
		total -= removed
	}
	if total <= limit || len(out) == 0 {
		return out
	}

	last := &out[len(out)-1]
	runes := []rune(last.Content)
	excess := total - limit
	if excess >= len(runes) {
		last.Content = ""
		return out
	}
	last.Content = string(runes[:len(runes)-excess])
	return out
}

func messagesRuneCount(messages []providers.Message) int {
	total := 0
	for _, msg := range messages {
		total += utf8.RuneCountInString(msg.Content)
		for _, call := range msg.ToolCalls {
			total += utf8.RuneCountInString(call.Name)
			total += utf8.RuneCountInString(fmt.Sprint(call.Arguments))
		}
	}
	return total
}
