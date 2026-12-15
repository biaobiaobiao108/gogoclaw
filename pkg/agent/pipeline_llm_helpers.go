package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
)

func appendTerminalResponseNotice(content, notice string) string {
	if strings.Contains(content, notice) {
		return content
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return notice
	}
	return content + "\n\n" + notice
}

func firstMessageContentLen(messages []providers.Message) int {
	if len(messages) == 0 {
		return 0
	}
	return len(messages[0].Content)
}

func validatePostHookContext(
	ctx context.Context,
	provider providers.LLMProvider,
	model string,
	messages []providers.Message,
	currentTurnStart, contextWindow, maxTokens int,
	toolDefs []providers.ToolDefinition,
) ([]providers.Message, int, error) {
	if len(messages) == 0 {
		return nil, currentTurnStart, fmt.Errorf("LLM hook removed all messages from the request")
	}
	if !isOverContextBudget(contextWindow, messages, toolDefs, maxTokens) {
		return messages, currentTurnStart, nil
	}

	trimmed, nextStart, err := fitContextForRequest(
		ctx,
		provider,
		model,
		messages,
		currentTurnStart,
		contextWindow,
		maxTokens,
		toolDefs,
	)
	if err != nil {
		return nil, currentTurnStart, fmt.Errorf("LLM hook expanded context beyond budget: %w", err)
	}
	if isOverContextBudget(contextWindow, trimmed, toolDefs, maxTokens) {
		return nil, currentTurnStart, fmt.Errorf("LLM hook expanded context beyond the model budget")
	}
	return trimmed, nextStart, nil
}

func restoreToolDefinition(
	current,
	available []providers.ToolDefinition,
	name string,
) []providers.ToolDefinition {
	for _, tool := range current {
		if strings.EqualFold(tool.Function.Name, name) {
			return current
		}
	}
	for _, tool := range available {
		if strings.EqualFold(tool.Function.Name, name) {
			return append(current, tool)
		}
	}
	return current
}

func (p *Pipeline) applyBeforeLLMModelRewrite(ts *turnState, exec *turnExecution) error {
	if p == nil || ts == nil || ts.agent == nil || exec == nil {
		return nil
	}
	rawModel := strings.TrimSpace(exec.llmModel)
	if rawModel == "" {
		return nil
	}

	defaultProvider := "openai"
	if p.Cfg != nil {
		if provider := strings.TrimSpace(p.Cfg.Agents.Defaults.Provider); provider != "" {
			defaultProvider = provider
		}
	}
	defaultProvider = effectiveDefaultProvider(defaultProvider)
	candidates := resolveModelCandidates(p.Cfg, defaultProvider, rawModel, nil)
	if len(candidates) == 0 {
		return fmt.Errorf("hook-selected model %q could not be resolved", rawModel)
	}
	candidate := candidates[0]
	provider := ts.agent.CandidateProviders[candidateProviderKey(candidate)]
	if provider == nil {
		if candidate.ConfigKey == "" && candidate.ConfigIndex == 0 {
			if len(exec.activeCandidates) > 0 &&
				providers.NormalizeProvider(exec.activeCandidates[0].Provider) !=
					providers.NormalizeProvider(candidate.Provider) {
				return fmt.Errorf("hook-selected model %q has no configured provider %q", rawModel, candidate.Provider)
			}
			provider = exec.activeProvider
		} else if len(exec.activeCandidates) > 0 &&
			providers.NormalizeProvider(exec.activeCandidates[0].Provider) ==
				providers.NormalizeProvider(candidate.Provider) &&
			candidateCanInheritProvider(p.Cfg, ts.agent.Workspace, candidate) {
			provider = exec.activeProvider
		} else {
			modelCfg, err := resolvedCandidateModelConfig(p.Cfg, candidate, ts.agent.Workspace)
			if err != nil {
				return fmt.Errorf("resolve hook-selected model %q: %w", rawModel, err)
			}
			factory := providers.CreateProviderFromConfig
			if p.al != nil && p.al.providerFactory != nil {
				factory = p.al.providerFactory
			}
			provider, _, err = factory(modelCfg)
			if err != nil {
				return fmt.Errorf("initialize hook-selected model %q: %w", rawModel, err)
			}
			exec.ownedProviders = append(exec.ownedProviders, provider)
		}
	}
	if provider == nil {
		return fmt.Errorf("hook-selected model %q has no active provider", rawModel)
	}
	exec.activeCandidates = candidates
	exec.activeProvider = provider
	exec.activeModel = resolvedCandidateModel(candidates, rawModel)
	exec.llmModel = exec.activeModel
	exec.activeModelConfig = resolveActiveModelConfig(p.Cfg, ts.agent.Workspace, candidates, rawModel, defaultProvider)
	return nil
}

func providerForFallbackCandidate(
	agent *AgentInstance,
	activeProvider providers.LLMProvider,
	activeCandidates []providers.FallbackCandidate,
	candidate providers.FallbackCandidate,
) (providers.LLMProvider, error) {
	if agent != nil {
		if cp, ok := agent.CandidateProviders[candidateProviderKey(candidate)]; ok && cp != nil {
			return cp, nil
		}
	}
	if len(activeCandidates) > 0 &&
		activeCandidates[0].StableKey() == candidate.StableKey() &&
		activeProvider != nil {
		return activeProvider, nil
	}
	if candidate.ConfigKey != "" || candidate.ConfigIndex > 0 {
		return nil, fmt.Errorf("fallback model %q has no initialized configured provider", candidate.Model)
	}
	if len(activeCandidates) > 0 &&
		providers.NormalizeProvider(activeCandidates[0].Provider) != providers.NormalizeProvider(candidate.Provider) {
		return nil, fmt.Errorf("fallback model %q has no configured provider %q", candidate.Model, candidate.Provider)
	}
	if activeProvider == nil {
		return nil, fmt.Errorf("fallback model %q has no active provider", candidate.Model)
	}
	return activeProvider, nil
}

func transientLLMRetryReason(err error) (string, bool) {
	if err == nil {
		return "", false
	}

	if failErr := providers.ClassifyError(err, "", ""); failErr != nil {
		switch failErr.Reason {
		case providers.FailoverTimeout:
			if failErr.Status >= 500 {
				return "server_error", true
			}
			return "timeout", true
		case providers.FailoverNetwork:
			return "network", true
		case providers.FailoverRateLimit, providers.FailoverOverloaded:
			return "rate_limit", true
		}
	}

	errMsg := strings.ToLower(err.Error())
	if errors.Is(err, context.DeadlineExceeded) ||
		strings.Contains(errMsg, "deadline exceeded") ||
		strings.Contains(errMsg, "client.timeout") ||
		strings.Contains(errMsg, "timed out") ||
		strings.Contains(errMsg, "timeout exceeded") {
		return "timeout", true
	}

	if strings.Contains(errMsg, "connection reset") ||
		strings.Contains(errMsg, "connection refused") ||
		strings.Contains(errMsg, "broken pipe") ||
		strings.Contains(errMsg, "no such host") ||
		strings.Contains(errMsg, "network is unreachable") ||
		strings.Contains(errMsg, "read tcp") ||
		strings.Contains(errMsg, "write tcp") ||
		strings.Contains(errMsg, "eof") {
		return "network", true
	}

	return "", false
}
