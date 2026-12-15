package agent

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/commands"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/utils"
)

func sleepWithContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func formatMessagesForLog(messages []providers.Message) string {
	if len(messages) == 0 {
		return "[]"
	}

	var sb strings.Builder
	sb.WriteString("[\n")
	for i, msg := range messages {
		fmt.Fprintf(&sb, "  [%d] Role: %s\n", i, msg.Role)
		if len(msg.ToolCalls) > 0 {
			sb.WriteString("  ToolCalls:\n")
			for _, tc := range msg.ToolCalls {
				fmt.Fprintf(&sb, "    - ID: %s, Type: %s, Name: %s\n", tc.ID, tc.Type, tc.Name)
				if tc.Function != nil {
					fmt.Fprintf(
						&sb,
						"      Arguments: %s\n",
						utils.Truncate(tc.Function.Arguments, 200),
					)
				}
			}
		}
		if msg.Content != "" {
			content := utils.Truncate(msg.Content, 200)
			fmt.Fprintf(&sb, "  Content: %s\n", content)
		}
		if msg.ToolCallID != "" {
			fmt.Fprintf(&sb, "  ToolCallID: %s\n", msg.ToolCallID)
		}
		sb.WriteString("\n")
	}
	sb.WriteString("]")
	return sb.String()
}

func formatToolsForLog(toolDefs []providers.ToolDefinition) string {
	if len(toolDefs) == 0 {
		return "[]"
	}

	var sb strings.Builder
	sb.WriteString("[\n")
	for i, tool := range toolDefs {
		fmt.Fprintf(&sb, "  [%d] Type: %s, Name: %s\n", i, tool.Type, tool.Function.Name)
		fmt.Fprintf(&sb, "      Description: %s\n", tool.Function.Description)
		if len(tool.Function.Parameters) > 0 {
			fmt.Fprintf(
				&sb,
				"      Parameters: %s\n",
				utils.Truncate(fmt.Sprintf("%v", tool.Function.Parameters), 200),
			)
		}
	}
	sb.WriteString("]")
	return sb.String()
}

func activeSkillNames(agent *AgentInstance, opts processOptions) []string {
	if agent == nil {
		return nil
	}
	if turnProfileSkillsOff(opts.TurnProfile) {
		return nil
	}

	combined := make([]string, 0, len(agent.SkillsFilter)+len(opts.ForcedSkills))
	combined = append(combined, agent.SkillsFilter...)
	combined = append(combined, opts.ForcedSkills...)
	if len(combined) == 0 {
		return nil
	}

	resolved := combined
	if agent.ContextBuilder != nil {
		resolved = agent.ContextBuilder.ResolveSkillNames(combined)
	} else {
		seen := make(map[string]struct{}, len(combined))
		deduped := make([]string, 0, len(combined))
		for _, name := range combined {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			deduped = append(deduped, name)
		}
		resolved = deduped
	}

	if agent.SkillsFilter != nil {
		resolved = filterNamesByTurnProfile(resolved, agent.SkillsFilter)
	}
	if turnProfileCustomSkills(opts.TurnProfile) {
		return filterNamesByTurnProfile(resolved, opts.TurnProfile.AllowedSkills)
	}
	return resolved
}

func sideQuestionResponseContent(response *providers.LLMResponse) string {
	if response == nil {
		return ""
	}
	if strings.TrimSpace(response.Content) != "" {
		return response.Content
	}
	return responseReasoningContent(response)
}

func responseReasoningContent(response *providers.LLMResponse) string {
	if response == nil {
		return ""
	}
	if strings.TrimSpace(response.Reasoning) != "" {
		return response.Reasoning
	}
	if strings.TrimSpace(response.ReasoningContent) != "" {
		return response.ReasoningContent
	}
	return ""
}

func shallowCloneLLMOptions(opts map[string]any) map[string]any {
	clone := make(map[string]any, len(opts))
	maps.Copy(clone, opts)
	return clone
}

func hasMediaRefs(messages []providers.Message) bool {
	for _, msg := range messages {
		if len(msg.Media) > 0 {
			return true
		}
	}
	return false
}

func sideQuestionModelName(agent *AgentInstance, usedLight bool) string {
	if usedLight && len(agent.LightCandidates) > 0 {
		if name := resolvedCandidateModelName(agent.LightCandidates, ""); name != "" {
			return name
		}
	}
	return agent.Model
}

func modelNameFromIdentityKey(identityKey string) string {
	identityKey = strings.TrimSpace(identityKey)
	if identityKey == "" {
		return ""
	}
	parts := strings.SplitN(identityKey, "/", 2)
	if len(parts) == 2 {
		return parts[1]
	}
	return identityKey
}

func modelAliasFromCandidateIdentityKey(identityKey string) string {
	const prefix = "model_name:"
	if !strings.HasPrefix(identityKey, prefix) {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(identityKey, prefix))
}

func closeProviderIfStateful(provider providers.LLMProvider) {
	if stateful, ok := provider.(providers.StatefulProvider); ok {
		stateful.Close()
	}
}

// activeRequestsInc atomically increments the active request count.
func (al *AgentLoop) activeRequestsInc() {
	al.activeReqMu.Lock()
	al.activeReqCount++
	if al.activeReqCond == nil {
		al.activeReqCond = sync.NewCond(&al.activeReqMu)
	}
	al.activeReqMu.Unlock()
}

// activeRequestsDec atomically decrements the active request count
// and wakes any goroutine blocked in waitForActiveRequests when the
// count reaches zero.
func (al *AgentLoop) activeRequestsDec() {
	al.activeReqMu.Lock()
	al.activeReqCount--
	if al.activeReqCond == nil {
		al.activeReqCond = sync.NewCond(&al.activeReqMu)
	}
	if al.activeReqCount == 0 {
		al.activeReqCond.Broadcast()
	}
	al.activeReqMu.Unlock()
}

func providerRefComparable(provider providers.LLMProvider) bool {
	if provider == nil {
		return false
	}
	typ := reflect.TypeOf(provider)
	return typ != nil && typ.Comparable()
}

func (al *AgentLoop) acquireProviderRef(provider providers.LLMProvider) {
	if !providerRefComparable(provider) {
		return
	}
	al.activeReqMu.Lock()
	if al.providerRefs == nil {
		al.providerRefs = make(map[providers.LLMProvider]int)
	}
	al.providerRefs[provider]++
	al.activeReqMu.Unlock()
}

func (al *AgentLoop) releaseProviderRef(provider providers.LLMProvider) {
	if !providerRefComparable(provider) {
		return
	}
	al.activeReqMu.Lock()
	refs := al.providerRefs[provider] - 1
	if refs <= 0 {
		delete(al.providerRefs, provider)
		if al.activeReqCond != nil {
			al.activeReqCond.Broadcast()
		}
	} else {
		al.providerRefs[provider] = refs
	}
	al.activeReqMu.Unlock()
}

func (al *AgentLoop) waitForProviderIdle(
	ctx context.Context,
	provider providers.LLMProvider,
	timeout time.Duration,
) bool {
	al.activeReqMu.Lock()
	if al.activeReqCond == nil {
		al.activeReqCond = sync.NewCond(&al.activeReqMu)
	}
	if al.providerRefs[provider] == 0 {
		al.activeReqMu.Unlock()
		return true
	}

	var timedOut bool
	var timer *time.Timer
	if timeout > 0 {
		timer = time.AfterFunc(timeout, func() {
			al.activeReqMu.Lock()
			timedOut = true
			al.activeReqCond.Broadcast()
			al.activeReqMu.Unlock()
		})
		defer timer.Stop()
	}
	waitCtx := ctx
	if ctx != nil && ctx.Done() != nil {
		stopWatch := context.AfterFunc(ctx, func() {
			al.activeReqMu.Lock()
			al.activeReqCond.Broadcast()
			al.activeReqMu.Unlock()
		})
		defer stopWatch()
	}
	for al.providerRefs[provider] > 0 {
		if timedOut || (waitCtx != nil && waitCtx.Err() != nil) {
			break
		}
		al.activeReqCond.Wait()
	}
	result := al.providerRefs[provider] == 0
	al.activeReqMu.Unlock()
	return result
}

func (al *AgentLoop) waitForActiveRequests(ctx context.Context, timeout time.Duration) bool {
	al.activeReqMu.Lock()
	if al.activeReqCount == 0 {
		al.activeReqMu.Unlock()
		return true
	}

	// Wake blocked Wait() callers on timeout or context cancellation.
	var timedOut bool
	if timeout > 0 {
		time.AfterFunc(timeout, func() {
			al.activeReqMu.Lock()
			timedOut = true
			al.activeReqCond.Broadcast()
			al.activeReqMu.Unlock()
		})
	}
	stopWake := context.AfterFunc(ctx, func() {
		al.activeReqMu.Lock()
		al.activeReqCond.Broadcast()
		al.activeReqMu.Unlock()
	})
	defer stopWake()

	for al.activeReqCount > 0 && !timedOut && ctx.Err() == nil {
		al.activeReqCond.Wait()
	}
	result := al.activeReqCount == 0
	al.activeReqMu.Unlock()
	return result
}

// Retired registries own their session stores and providers until their users exit.
func (al *AgentLoop) retireRegistry(ctx context.Context, registry *AgentRegistry) {
	if registry == nil {
		return
	}
	retained := al.GetRegistry().providers()
	done := make(chan struct{})
	cleanup := func() {
		defer close(done)
		registry.users.Wait()
		for _, provider := range registry.providers() {
			if !providerRefComparable(provider) || slices.ContainsFunc(retained, func(current providers.LLMProvider) bool {
				return providerRefComparable(current) && current == provider
			}) {
				continue
			}
			al.waitForProviderIdle(context.Background(), provider, 0)
		}
		registry.closeExcept(append(retained, al.GetRegistry().providers()...))
	}
	if !al.startBackground(cleanup) {
		go cleanup()
	}
	waitCtx, cancel := context.WithTimeout(ctx, providerReloadGracePeriod)
	defer cancel()
	select {
	case <-done:
	case <-waitCtx.Done():
		logger.Warnf("retired registry is still draining: %v", waitCtx.Err())
	}
}

func makePendingTurnID(sessionKey string, seq uint64) string {
	return pendingTurnPrefix + sessionKey + "-" + fmt.Sprintf("%d", seq)
}

func commandsUnavailableSkillMessage() string {
	return "Skill selection is unavailable in the current context."
}

func buildUseCommandHelp(agent *AgentInstance) string {
	if agent == nil || agent.ContextBuilder == nil {
		return "Usage: /use <skill> [message]"
	}

	names := agent.ContextBuilder.ListSkillNames()
	if len(names) == 0 {
		return "Usage: /use <skill> [message]\nNo installed skills found."
	}

	return fmt.Sprintf(
		"Usage: /use <skill> [message]\n\nInstalled Skills:\n- %s\n\nUse /use <skill> to apply a skill to your next message, or /use <skill> <message> to force it immediately.",
		strings.Join(names, "\n- "),
	)
}

func mapCommandError(result commands.ExecuteResult) string {
	if result.Command == "" {
		return fmt.Sprintf("Failed to execute command: %v", result.Err)
	}
	return fmt.Sprintf("Failed to execute /%s: %v", result.Command, result.Err)
}

func isNativeSearchProvider(p providers.LLMProvider) bool {
	if ns, ok := p.(providers.NativeSearchCapable); ok {
		return ns.SupportsNativeSearch()
	}
	return false
}

func filterClientWebSearch(tools []providers.ToolDefinition) []providers.ToolDefinition {
	result := make([]providers.ToolDefinition, 0, len(tools))
	for _, t := range tools {
		if strings.EqualFold(t.Function.Name, "web_search") {
			continue
		}
		result = append(result, t)
	}
	return result
}
