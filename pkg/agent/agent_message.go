// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/approval"
	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/constants"
	"github.com/biaobiaobiao108/gogoclaw/pkg/delegation"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/routing"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func (al *AgentLoop) buildContinuationTarget(msg bus.InboundMessage) (*continuationTarget, error) {
	if msg.Channel == "system" {
		return nil, nil
	}

	route, _, err := al.resolveMessageRoute(msg)
	if err != nil {
		return nil, err
	}
	allocation := al.allocateRouteSession(route, msg)

	return &continuationTarget{
		SessionKey: resolveScopeKey(allocation.SessionKey, msg.SessionKey),
		Channel:    msg.Channel,
		ChatID:     msg.ChatID,
	}, nil
}

func (al *AgentLoop) ProcessDirect(
	ctx context.Context,
	content, sessionKey string,
) (string, error) {
	return al.ProcessDirectWithChannel(ctx, content, sessionKey, "cli", "direct")
}

func (al *AgentLoop) ProcessDirectWithChannel(
	ctx context.Context,
	content, sessionKey, channel, chatID string,
) (string, error) {
	return al.processDirectWithChannel(ctx, content, sessionKey, channel, chatID, false)
}

// ProcessDelegationTask executes a durable internal task in its isolated
// target conversation and applies the task policy before tool descriptions are
// exposed to the model.
func (al *AgentLoop) ProcessDelegationTask(ctx context.Context, task delegation.Task) (string, error) {
	msg := bus.InboundMessage{
		Context: bus.InboundContext{
			Channel: "delegation", ChatID: task.Controller, ChatType: "direct", SenderID: "main_bot",
			AuthorType: bus.AuthorMainBot, AuthorID: task.Controller,
			DeliveryScope:    bus.DeliveryScopeInternalModel,
			ToolAllowlist:    append([]string(nil), task.AllowedTools...),
			ProjectAllowlist: append([]string(nil), task.AllowedProjects...),
			Raw:              map[string]string{"agent_id": task.Bot},
		},
		Content:    task.Instruction,
		SessionKey: task.Target,
	}
	return al.processMessageWithClaim(ctx, msg, false)
}

// ProcessDelegationResult returns an internal result to the Main Bot. For a
// channel-originated task the Main Bot turn runs in the original external
// conversation, so its normal reply path remains the only channel delivery.
func (al *AgentLoop) ProcessDelegationResult(ctx context.Context, task delegation.Task, prompt string) (string, error) {
	channel, chatID := "delegation", task.Target
	if bus.IsExternalMessagingChannel(task.OriginChannel) {
		channel, chatID = task.OriginChannel, task.OriginChatID
	}
	msg := bus.InboundMessage{
		Context: bus.InboundContext{
			Channel: channel, ChatID: chatID, ChatType: "direct", SenderID: "main_bot",
			AuthorType: bus.AuthorInternalBot, AuthorID: task.Bot,
			DeliveryScope: bus.DeliveryScopeInternalModel,
			Raw:           map[string]string{"task_id": task.ID},
		},
		Content:    prompt,
		SessionKey: task.Controller,
	}
	return al.processMessageWithClaim(ctx, msg, false)
}

func (al *AgentLoop) processDirectWithChannel(
	ctx context.Context,
	content, sessionKey, channel, chatID string,
	sessionClaimed bool,
) (string, error) {
	if err := al.ensureHooksInitialized(ctx); err != nil {
		return "", err
	}
	if err := al.ensureMCPInitialized(ctx); err != nil {
		return "", err
	}

	msg := bus.InboundMessage{
		Context: bus.InboundContext{
			Channel:  channel,
			ChatID:   chatID,
			ChatType: "direct",
			SenderID: "cron",
		},
		Content:    content,
		SessionKey: sessionKey,
	}

	return al.processMessageWithClaim(ctx, msg, sessionClaimed)
}

func (al *AgentLoop) ProcessHeartbeat(
	ctx context.Context,
	content, channel, chatID string,
) (string, error) {
	if err := al.ensureHooksInitialized(ctx); err != nil {
		return "", err
	}
	if err := al.ensureMCPInitialized(ctx); err != nil {
		return "", err
	}

	runtime, release := al.retainRuntime()
	defer release()
	agent := runtime.registry.GetDefaultAgent()
	if agent == nil {
		return "", fmt.Errorf("no default agent for heartbeat")
	}
	dispatch := DispatchRequest{
		SessionKey:  "heartbeat",
		UserMessage: content,
	}
	if channel != "" || chatID != "" {
		dispatch.InboundContext = &bus.InboundContext{
			Channel:  channel,
			ChatID:   chatID,
			ChatType: "direct",
			SenderID: "heartbeat",
		}
	}
	result, err := al.runAgentLoopClaimed(ctx, agent, processOptions{
		Dispatch:             dispatch,
		DefaultResponse:      defaultResponse,
		EnableSummary:        false,
		SendResponse:         false,
		SuppressToolFeedback: true,
		NoHistory:            true, // Don't load session history for heartbeat
		runtime:              &runtime,
	})
	return result.content, err
}

func (al *AgentLoop) prepareInboundMessageForAgent(
	ctx context.Context,
	msg bus.InboundMessage,
) bus.InboundMessage {
	return al.prepareInboundMessageForAgentWithRuntime(ctx, msg, al.runtimeSnapshot())
}

func (al *AgentLoop) prepareInboundMessageForAgentWithRuntime(
	ctx context.Context,
	msg bus.InboundMessage,
	runtime runtimeSnapshot,
) bus.InboundMessage {
	msg = bus.NormalizeInboundMessage(msg)

	var hadAudio bool
	msg, hadAudio = al.transcribeAudioInMessageWithRuntime(ctx, msg, runtime)

	// For audio messages the placeholder was deferred by the channel.
	// Now that transcription (and optional feedback) is done, send it.
	if hadAudio {
		if channelManager := runtime.channelManager; channelManager != nil {
			channelManager.SendPlaceholder(ctx, msg.Channel, msg.ChatID)
		}
	}

	return msg
}

type processMessageResult struct {
	content           string
	responsePublished bool
}

func (al *AgentLoop) processMessage(ctx context.Context, msg bus.InboundMessage) (string, error) {
	result, err := al.processMessageResult(ctx, msg, false)
	return result.content, err
}

func (al *AgentLoop) processMessageWithClaim(
	ctx context.Context,
	msg bus.InboundMessage,
	sessionClaimed bool,
) (string, error) {
	result, err := al.processMessageResult(ctx, msg, sessionClaimed)
	return result.content, err
}

func (al *AgentLoop) processMessageResult(
	ctx context.Context,
	msg bus.InboundMessage,
	sessionClaimed bool,
) (processMessageResult, error) {
	runtime, release := al.retainRuntime()
	defer release()
	deferUserClaim := sessionClaimed && al.deferPicoUserClaim(msg)
	msg = al.prepareInboundMessageForAgentWithRuntime(ctx, msg, runtime)
	applyChannelPolicyToInbound(runtime.cfg, &msg)

	logger.InfoCF(
		"agent",
		"Processing inbound message",
		map[string]any{
			"channel":       msg.Channel,
			"chat_id":       msg.ChatID,
			"session_key":   msg.SessionKey,
			"content_bytes": len(msg.Content),
		},
	)

	// Route system messages to processSystemMessage
	if msg.Channel == "system" {
		response, err := al.processSystemMessage(ctx, msg, runtime)
		return processMessageResult{content: response}, err
	}

	route, agent, routeErr := al.resolveMessageRouteWithRuntime(msg, runtime)
	if routeErr != nil {
		return processMessageResult{}, routeErr
	}

	allocation := al.allocateRouteSession(route, msg)

	// Resolve session key from the route allocation, while preserving explicit
	// agent-scoped keys supplied by the caller.
	scopeKey := resolveScopeKey(allocation.SessionKey, msg.SessionKey)
	sessionKey := scopeKey
	if isExplicitSessionKey(msg.SessionKey) {
		if reader, ok := agent.Sessions.(interface {
			GetSessionScope(string) *session.SessionScope
		}); ok {
			if stored := reader.GetSessionScope(sessionKey); stored != nil {
				allocation.Scope = *session.CloneScope(stored)
			}
		}
	}
	if route.External {
		if err := maybeSeedMainBotHandoff(ctx, al, agent, msg.Context.Channel, sessionKey, allocation.Scope.Values["chat"]); err != nil {
			return processMessageResult{}, err
		}
	}
	taskAction := msg.Context.Raw["task_action"]
	if msg.Channel == "pico" && taskAction == "stop" {
		return processMessageResult{}, nil
	}
	resumeAnswer := msg.Channel == "pico" && taskAction == "resume_answer"
	var resumeCheckpoint session.TurnCheckpoint
	if resumeAnswer {
		store, hasCheckpointStore := agent.Sessions.(session.TurnCheckpointStore)
		if isExplicitSessionKey(msg.SessionKey) && hasCheckpointStore {
			var err error
			resumeCheckpoint, err = store.GetTurnCheckpoint(sessionKey)
			if err != nil {
				return processMessageResult{}, err
			}
			interrupted := resumeCheckpoint.Status != "" && resumeCheckpoint.Status != "completed"
			if resumeCheckpoint.Approval != nil && resumeCheckpoint.Approval.Status == approval.StatusPending {
				interrupted = false
			}
			if !interrupted {
				return processMessageResult{}, fmt.Errorf("there is no interrupted answer available to continue")
			}
			destination := resumeDestination(resumeCheckpoint, &allocation.Scope)
			if destination.Channel != "" && destination.ChatID != "" {
				msg.Channel, msg.ChatID = destination.Channel, destination.ChatID
				msg.Context = mergeResumeContext(msg.Context, destination)
				applyChannelPolicyToInbound(runtime.cfg, &msg)
			}
		} else {
			interrupted, err := al.ConversationInterrupted(msg.Channel, msg.ChatID, msg.SenderID)
			if err != nil {
				return processMessageResult{}, err
			}
			if !interrupted || al.PendingApprovalByConversation(msg.Channel, msg.ChatID) != nil {
				return processMessageResult{}, fmt.Errorf("there is no interrupted answer available to continue")
			}
			if hasCheckpointStore {
				var err error
				resumeCheckpoint, err = store.GetTurnCheckpoint(sessionKey)
				if err != nil {
					return processMessageResult{}, err
				}
			}
		}
		if resumeCheckpoint.ReplyTurnID == "" {
			resumeCheckpoint.ReplyTurnID = resumeCheckpoint.TurnID
		}
		msg.Content = "Continue the interrupted answer from the saved conversation, including any partial text and recorded tool results. Write only the continuation. For an unfinished operation whose effects are unknown, describe what remains unverified."
	}
	var branchHandled bool
	var branchErr error
	msg, branchHandled, branchErr = al.prepareChatBranchRequest(ctx, msg, agent, sessionKey)
	if branchErr != nil {
		return processMessageResult{}, branchErr
	}
	if branchHandled {
		logger.InfoCF("agent", "Prepared branched chat request", map[string]any{
			"session_key":   sessionKey,
			"branch_action": msg.Context.Raw["regenerate_from_message_id"] + msg.Context.Raw["edit_message_id"],
		})
	}

	// Reset message-tool state for this round so we don't skip publishing due to a previous round.
	if tool, ok := agent.Tools.Get("message"); ok {
		if resetter, ok := tool.(interface{ ResetSentInRound(sessionKey string) }); ok {
			resetter.ResetSentInRound(sessionKey)
		}
	}

	logger.InfoCF("agent", "Routed message",
		map[string]any{
			"agent_id":           agent.ID,
			"scope_key":          scopeKey,
			"session_key":        sessionKey,
			"matched_by":         route.MatchedBy,
			"route_agent":        route.AgentID,
			"route_channel":      route.Channel,
			"route_main_session": allocation.MainSessionKey,
		})

	opts := processOptions{
		Dispatch: DispatchRequest{
			SessionKey:     sessionKey,
			SessionAliases: buildSessionAliases(sessionKey, append(allocation.SessionAliases, msg.SessionKey)...),
			InboundContext: cloneInboundContext(&msg.Context),
			RouteResult:    cloneResolvedRoute(&route),
			SessionScope:   session.CloneScope(&allocation.Scope),
			UserMessage:    msg.Content,
			Media:          append([]string(nil), msg.Media...),
			Attachments:    append([]bus.InboundAttachment(nil), msg.Attachments...),
			ThinkingLevel:  strings.TrimSpace(msg.Context.Raw["thinking_level"]),
		},
		SenderID:              msg.SenderID,
		SenderDisplayName:     msg.Sender.DisplayName,
		DefaultResponse:       defaultResponse,
		EnableSummary:         true,
		SendResponse:          false,
		AllowInterimPublish:   true,
		ResumeAnswer:          resumeAnswer,
		ResumeReplyTurnID:     resumeCheckpoint.ReplyTurnID,
		ResumeIterationOffset: resumeCheckpoint.Iteration,
		runtime:               &runtime,
	}
	opts.ToolAllowlist = append([]string(nil), msg.Context.ToolAllowlist...)
	opts.ProjectAllowlist = append([]string(nil), msg.Context.ProjectAllowlist...)
	var err error
	opts, err = resolveTurnProfileOptions(runtime.cfg, opts)
	if err != nil {
		return processMessageResult{}, err
	}
	if deferUserClaim {
		if opts.NoHistory || (strings.TrimSpace(opts.Dispatch.UserMessage) == "" && len(opts.Dispatch.Media) == 0) {
			// Turns without a user transcript still need a fence before execution.
			if !claimInboundMessage(ctx, msg) {
				return processMessageResult{}, context.Canceled
			}
		} else {
			opts.picoUserReceipt = msg.Receipt
		}
	}

	// Only the submitted text can be a command for durable Pico messages.
	// Transcription and attachment processing run before the transcript commit.
	if !deferUserClaim {
		if response, handled := al.handleCommand(ctx, msg, agent, &opts); handled {
			return processMessageResult{content: response}, nil
		}
	}

	if pending := al.takePendingSkills(opts.Dispatch.SessionKey); len(pending) > 0 {
		opts.ForcedSkills = append(opts.ForcedSkills, pending...)
		logger.InfoCF("agent", "Applying pending skill override",
			map[string]any{
				"session_key": opts.Dispatch.SessionKey,
				"skills":      strings.Join(pending, ","),
			})
	}

	var result agentLoopResult
	if sessionClaimed {
		result, err = al.runAgentLoopResult(ctx, agent, opts)
	} else {
		result, err = al.runAgentLoopClaimed(ctx, agent, opts)
	}
	return processMessageResult{
		content:           result.content,
		responsePublished: result.responsePublished,
	}, err
}

func (al *AgentLoop) resolveMessageRoute(msg bus.InboundMessage) (routing.ResolvedRoute, *AgentInstance, error) {
	return al.resolveMessageRouteWithRuntime(msg, al.runtimeSnapshot())
}

func (al *AgentLoop) resolveMessageRouteWithRuntime(
	msg bus.InboundMessage,
	runtime runtimeSnapshot,
) (routing.ResolvedRoute, *AgentInstance, error) {
	registry := runtime.registry
	inboundCtx := normalizedInboundContext(msg)
	route := registry.ResolveRoute(inboundCtx)
	if strings.EqualFold(inboundCtx.Channel, "delegation") {
		selectedBot := strings.ToLower(strings.TrimSpace(inboundCtx.Raw["agent_id"]))
		if selectedBot == "" {
			if parsed := session.ParseLegacyAgentSessionKey(msg.SessionKey); parsed != nil {
				selectedBot = routing.NormalizeAgentID(parsed.AgentID)
			}
		}
		if selectedBot != "" {
			selected, ok := registry.GetAgent(selectedBot)
			if !ok || selected == nil {
				return routing.ResolvedRoute{}, nil, fmt.Errorf("delegation bot %q is not configured", selectedBot)
			}
			route.AgentID = selected.ID
		}
		route.External = false
	}
	if strings.EqualFold(inboundCtx.Channel, "pico") && !isExplicitSessionKey(msg.SessionKey) {
		selectedBot := strings.ToLower(strings.TrimSpace(inboundCtx.Raw["agent_id"]))
		if selectedBot == "" {
			selectedBot = route.MainBotID
		}
		if selected, ok := registry.GetAgent(selectedBot); ok && selected != nil {
			route.AgentID = selected.ID
		}
	}
	if isExplicitSessionKey(msg.SessionKey) {
		for _, agentID := range registry.ListAgentIDs() {
			candidate, ok := registry.GetAgent(agentID)
			if !ok || candidate == nil {
				continue
			}
			resolvedID := session.ResolveAgentID(candidate.Sessions, msg.SessionKey)
			if resolvedID == "" {
				continue
			}
			if scoped, exists := registry.GetAgent(resolvedID); exists && scoped != nil {
				route.AgentID = scoped.ID
				route.External = false
			}
			break
		}
	}

	agent, ok := registry.GetAgent(route.AgentID)
	if !ok {
		agent = registry.GetDefaultAgent()
	}
	if agent == nil {
		return routing.ResolvedRoute{}, nil, fmt.Errorf("no agent available for route (agent_id=%s)", route.AgentID)
	}

	return route, agent, nil
}

func (al *AgentLoop) allocateRouteSession(route routing.ResolvedRoute, msg bus.InboundMessage) session.Allocation {
	return session.AllocateRouteSession(session.AllocationInput{
		AgentID:       route.AgentID,
		Context:       normalizedInboundContext(msg),
		SessionPolicy: route.SessionPolicy,
	})
}

// resumeDestination restores the conversation that owned an interrupted turn.
// New checkpoints persist the original destination; older checkpoints fall back
// to the durable session scope.
func resumeDestination(checkpoint session.TurnCheckpoint, scope *session.SessionScope) bus.InboundContext {
	destination := bus.InboundContext{
		Channel:  checkpoint.Channel,
		ChatID:   checkpoint.ChatID,
		ChatType: checkpoint.ChatType,
		Account:  checkpoint.AccountID,
	}
	if destination.Channel == "" && scope != nil {
		destination.Channel = strings.TrimSpace(scope.Channel)
		destination.Account = strings.TrimSpace(scope.Account)
		if chatValue := strings.TrimSpace(scope.Values["chat"]); chatValue != "" {
			if chatType, chatID, ok := strings.Cut(chatValue, ":"); ok {
				destination.ChatType = strings.ToLower(strings.TrimSpace(chatType))
				destination.ChatID = strings.TrimSpace(chatID)
			} else {
				destination.ChatID = chatValue
			}
		}
		destination.TopicID = strings.TrimSpace(scope.Values["topic"])
	}
	return destination
}

func mergeResumeContext(original, destination bus.InboundContext) bus.InboundContext {
	original.Channel = destination.Channel
	original.ChatID = destination.ChatID
	original.Account = destination.Account
	if destination.ChatType != "" {
		original.ChatType = destination.ChatType
	}
	if destination.TopicID != "" {
		original.TopicID = destination.TopicID
	}
	return original
}

func (al *AgentLoop) processSystemMessage(
	ctx context.Context,
	msg bus.InboundMessage,
	runtime runtimeSnapshot,
) (string, error) {
	if msg.Channel != "system" {
		return "", fmt.Errorf(
			"processSystemMessage called with non-system message channel: %s",
			msg.Channel,
		)
	}

	logger.InfoCF("agent", "Processing system message",
		map[string]any{
			"sender_id": msg.SenderID,
			"chat_id":   msg.ChatID,
		})

	// Parse origin channel from chat_id (format: "channel:chat_id")
	var originChannel, originChatID string
	if idx := strings.Index(msg.ChatID, ":"); idx > 0 {
		originChannel = msg.ChatID[:idx]
		originChatID = msg.ChatID[idx+1:]
	} else {
		originChannel = "cli"
		originChatID = msg.ChatID
	}

	// Extract subagent result from message content
	// Format: "Task 'label' completed.\n\nResult:\n<actual content>"
	content := msg.Content
	if idx := strings.Index(content, "Result:\n"); idx >= 0 {
		content = content[idx+8:] // Extract just the result part
	}

	// Skip internal channels - only log, don't send to user
	if constants.IsInternalChannel(originChannel) {
		logger.InfoCF("agent", "Subagent completed (internal channel)",
			map[string]any{
				"sender_id":   msg.SenderID,
				"content_len": len(content),
				"channel":     originChannel,
			})
		return "", nil
	}

	// Preserve the conversation that scheduled the async work. Falling back to
	// the default agent's main session would write the result into an unrelated
	// conversation in multi-agent deployments.
	sessionKey := strings.TrimSpace(msg.SessionKey)
	var agent *AgentInstance
	if sessionKey != "" {
		agent = al.agentForSessionWithRuntime(sessionKey, runtime)
	}
	if agent == nil {
		agent = runtime.registry.GetDefaultAgent()
	}
	if agent == nil {
		return "", fmt.Errorf("no default agent for system message")
	}

	if sessionKey == "" {
		sessionKey = session.BuildMainSessionKey(agent.ID)
	}
	if active := al.getActiveTurnState(sessionKey); active != nil {
		if err := al.SteerForSession(sessionKey, providers.Message{
			Role:    "user",
			Content: fmt.Sprintf("[System: %s] %s", msg.SenderID, msg.Content),
		}); err != nil {
			return "", err
		}
		return "", nil
	}
	dispatch := DispatchRequest{
		SessionKey:  sessionKey,
		UserMessage: fmt.Sprintf("[System: %s] %s", msg.SenderID, msg.Content),
	}
	if originChannel != "" || originChatID != "" {
		dispatch.InboundContext = &bus.InboundContext{
			Channel:  originChannel,
			ChatID:   originChatID,
			ChatType: "direct",
			SenderID: msg.SenderID,
		}
	}

	result, err := al.runAgentLoopClaimed(ctx, agent, processOptions{
		Dispatch:        dispatch,
		DefaultResponse: "Background task completed.",
		EnableSummary:   false,
		SendResponse:    true,
		runtime:         &runtime,
	})
	return result.content, err
}
