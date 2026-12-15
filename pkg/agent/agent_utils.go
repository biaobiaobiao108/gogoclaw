// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"fmt"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/bus"
	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
)

func mainBotID(cfg *config.Config) string {
	if cfg == nil {
		return "main"
	}
	return strings.ToLower(strings.TrimSpace(cfg.Agents.MainBotID()))
}

func isMainBotAgent(cfg *config.Config, agentID string) bool {
	return strings.ToLower(strings.TrimSpace(agentID)) == mainBotID(cfg)
}

func deliveryAuthorType(cfg *config.Config, channel, agentID string) bus.AuthorType {
	if bus.IsExternalMessagingChannel(channel) {
		return bus.AuthorMainBot
	}
	if isMainBotAgent(cfg, agentID) {
		return bus.AuthorMainBot
	}
	return bus.AuthorInternalBot
}

func outboundContextFromInbound(
	inbound *bus.InboundContext,
	channel, chatID, replyToMessageID string,
) bus.InboundContext {
	if inbound == nil {
		return bus.NewOutboundContext(channel, chatID, replyToMessageID)
	}

	outboundCtx := *cloneInboundContext(inbound)
	if outboundCtx.Channel == "" {
		outboundCtx.Channel = channel
	}
	if outboundCtx.ChatID == "" {
		outboundCtx.ChatID = chatID
	}
	if outboundCtx.ReplyToMessageID == "" {
		outboundCtx.ReplyToMessageID = replyToMessageID
	}
	return outboundCtx
}

func outboundScopeFromSessionScope(scope *session.SessionScope) *bus.OutboundScope {
	if scope == nil {
		return nil
	}
	outboundScope := &bus.OutboundScope{
		Version: scope.Version,
		AgentID: scope.AgentID,
		Channel: scope.Channel,
		Account: scope.Account,
	}
	if len(scope.Dimensions) > 0 {
		outboundScope.Dimensions = append([]string(nil), scope.Dimensions...)
	}
	if len(scope.Values) > 0 {
		outboundScope.Values = make(map[string]string, len(scope.Values))
		for key, value := range scope.Values {
			outboundScope.Values[key] = value
		}
	}
	return outboundScope
}

func outboundTurnMetadata(
	agentID, sessionKey string,
	scope *session.SessionScope,
) (string, string, *bus.OutboundScope) {
	return agentID, sessionKey, outboundScopeFromSessionScope(scope)
}

func outboundMessageForTurn(ts *turnState, content string) bus.OutboundMessage {
	agentID, sessionKey, scope := outboundTurnMetadata(ts.agent.ID, ts.sessionKey, ts.opts.Dispatch.SessionScope)
	msg := bus.OutboundMessage{
		Channel: ts.channel,
		ChatID:  ts.chatID,
		Context: outboundContextFromInbound(
			ts.opts.Dispatch.InboundContext,
			ts.channel,
			ts.chatID,
			ts.opts.Dispatch.ReplyToMessageID(),
		),
		AgentID:    agentID,
		SessionKey: sessionKey,
		Scope:      scope,
		Content:    content,
	}
	if bus.IsExternalMessagingChannel(ts.channel) {
		msg.AuthorType = bus.AuthorMainBot
		msg.AuthorID = agentID
	}
	return msg
}

func markFinalOutbound(msg *bus.OutboundMessage) {
	if msg == nil {
		return
	}
	if msg.Context.Raw == nil {
		msg.Context.Raw = make(map[string]string, 1)
	}
	msg.Context.Raw[metadataKeyOutboundKind] = outboundKindFinal
}

type outboundTurnMessageOptions struct {
	messageID string
	kind      string
	modelName string
	raw       map[string]string
}

func outboundMessageForTurnWithOptions(
	ts *turnState,
	content string,
	opts outboundTurnMessageOptions,
) bus.OutboundMessage {
	msg := outboundMessageForTurn(ts, content)
	msg.ID = opts.messageID
	trimmedKind := strings.TrimSpace(opts.kind)
	trimmedModelName := strings.TrimSpace(opts.modelName)
	rawCount := len(opts.raw)
	if trimmedKind != "" {
		rawCount++
	}
	if trimmedModelName != "" {
		rawCount++
	}
	if rawCount == 0 {
		return msg
	}

	if msg.Context.Raw == nil {
		msg.Context.Raw = make(map[string]string, rawCount)
	}
	if trimmedKind != "" {
		msg.Context.Raw[metadataKeyMessageKind] = trimmedKind
	}
	if trimmedModelName != "" {
		msg.Context.Raw["model_name"] = trimmedModelName
	}
	for key, value := range opts.raw {
		if strings.TrimSpace(key) == "" {
			continue
		}
		msg.Context.Raw[key] = value
	}
	return msg
}

func assistantResponseID(ts *turnState, exec *turnExecution) string {
	if exec != nil && exec.streamingDelivery != nil {
		return exec.streamingDelivery.ID
	}
	if ts.opts.ResumeReplyTurnID != "" {
		return fmt.Sprintf("%s-llm-%d", ts.opts.ResumeReplyTurnID, ts.opts.ResumeIterationOffset+ts.currentIteration())
	}
	return fmt.Sprintf("%s-llm-%d", ts.turnID, ts.currentIteration())
}

func latestUserContent(messages []providers.Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg.Role != "user" {
			continue
		}
		if content := strings.TrimSpace(msg.Content); content != "" {
			return content
		}
	}
	return ""
}
