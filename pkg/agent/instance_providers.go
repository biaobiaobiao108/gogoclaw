package agent

import (
	"fmt"
	"slices"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/usage"
)

func buildUsagePricing(cfg *config.Config) map[string]usage.CostRates {
	if cfg == nil {
		return nil
	}
	defaultProvider := effectiveDefaultProvider(cfg.Agents.Defaults.Provider)
	pricing := make(map[string]usage.CostRates)
	for _, modelCfg := range cfg.ModelList {
		if modelCfg == nil {
			continue
		}
		provider, modelID := modelProviderAndIDForResolution(defaultProvider, modelCfg)
		rates := usage.CostRates{
			InputUSDPerMillion:  modelCfg.InputCostPerMillionUSD,
			OutputUSDPerMillion: modelCfg.OutputCostPerMillionUSD,
		}
		if modelID != "" {
			pricing[providers.ModelKey(provider, modelID)] = rates
		}
		if name := strings.TrimSpace(modelCfg.ModelName); name != "" {
			pricing[name] = rates
		}
	}
	return pricing
}

func (agent *AgentInstance) usageRates(provider, model, modelID string) usage.CostRates {
	if agent == nil || len(agent.UsagePricing) == 0 {
		return usage.CostRates{}
	}
	if rates, ok := agent.UsagePricing[providers.ModelKey(provider, modelID)]; ok {
		return rates
	}
	if rates, ok := agent.UsagePricing[providers.ModelKey(provider, model)]; ok {
		return rates
	}
	if rates, ok := agent.UsagePricing[strings.TrimSpace(model)]; ok {
		return rates
	}
	return usage.CostRates{}
}

// populateCandidateProvidersFromNames resolves each model name (alias or
// "provider/model") and creates a dedicated LLMProvider for it. Raw references
// reuse endpoint and credential settings from another model of the same provider.
func populateCandidateProvidersFromNames(
	cfg *config.Config,
	workspace string,
	names []string,
	out map[string]providers.LLMProvider,
) {
	if cfg == nil || len(names) == 0 {
		return
	}
	for _, name := range names {
		candidates := resolveModelCandidates(cfg, cfg.Agents.Defaults.Provider, name, nil)
		populateCandidateProvidersFromCandidates(cfg, workspace, candidates, out)
	}
}

func populateCandidateProvidersFromCandidates(
	cfg *config.Config,
	workspace string,
	candidates []providers.FallbackCandidate,
	out map[string]providers.LLMProvider,
) {
	if cfg == nil {
		return
	}
	for _, candidate := range candidates {
		mc, err := resolvedCandidateModelConfig(cfg, candidate, workspace)
		if err != nil {
			logger.WarnCF("agent",
				"fallback provider: no model_list entry found; will inherit primary provider credentials",
				map[string]any{"name": candidate.DisplayName, "error": err.Error()})
			continue
		}
		key := candidateProviderKey(candidate)
		if _, exists := out[key]; exists {
			continue
		}
		p, _, err := providers.CreateProviderFromConfig(mc)
		if err != nil {
			logger.WarnCF("agent", "fallback provider: failed to create provider",
				map[string]any{"model": mc.Model, "error": err.Error()})
			p = &unavailableLLMProvider{model: candidate.Model, err: err}
		}
		out[key] = p
		runtimeKey := providers.ModelKey(candidate.Provider, candidate.Model)
		if _, exists := out[runtimeKey]; !exists {
			out[runtimeKey] = p
		}
	}
}

func candidateProviderKey(candidate providers.FallbackCandidate) string {
	if candidate.ConfigKey != "" {
		return candidate.ConfigKey
	}
	if candidate.ConfigIndex > 0 {
		return fmt.Sprintf("config_index:%d", candidate.ConfigIndex)
	}
	return providers.ModelKey(candidate.Provider, candidate.Model)
}

func inheritPrimaryProviderForCandidates(
	cfg *config.Config,
	workspace string,
	primaryCandidate providers.FallbackCandidate,
	candidates []providers.FallbackCandidate,
	primaryProvider providers.LLMProvider,
	out map[string]providers.LLMProvider,
) {
	if primaryProvider == nil {
		return
	}
	primaryProtocol := providers.NormalizeProvider(primaryCandidate.Provider)
	for _, candidate := range candidates {
		key := candidateProviderKey(candidate)
		if out[key] != nil || providers.NormalizeProvider(candidate.Provider) != primaryProtocol {
			continue
		}
		if !candidateCanInheritProvider(cfg, workspace, candidate) {
			continue
		}
		out[key] = primaryProvider
		runtimeKey := providers.ModelKey(candidate.Provider, candidate.Model)
		if out[runtimeKey] == nil {
			out[runtimeKey] = primaryProvider
		}
	}
}

func candidateCanInheritProvider(
	cfg *config.Config,
	workspace string,
	candidate providers.FallbackCandidate,
) bool {
	modelCfg, err := resolvedCandidateModelConfig(cfg, candidate, workspace)
	return err == nil &&
		strings.TrimSpace(modelCfg.APIBase) == "" &&
		modelCfg.APIKey() == "" &&
		strings.TrimSpace(modelCfg.AuthMethod) == "" &&
		strings.TrimSpace(modelCfg.ConnectMode) == ""
}

func resolvedCandidateModelConfig(
	cfg *config.Config,
	candidate providers.FallbackCandidate,
	workspace string,
) (*config.ModelConfig, error) {
	if candidate.ConfigIndex > 0 && candidate.ConfigIndex <= len(cfg.ModelList) {
		modelCfg := cfg.ModelList[candidate.ConfigIndex-1]
		if modelCfg != nil && !modelCfg.IsVirtual() &&
			(candidate.ConfigKey == "" ||
				modelConfigResolutionKey(cfg.Agents.Defaults.Provider, modelCfg) == candidate.ConfigKey) {
			return resolvedCandidateModelConfigClone(modelCfg, candidate, workspace), nil
		}
	}
	if candidate.ConfigKey != "" {
		for _, modelCfg := range cfg.ModelList {
			if modelCfg == nil || modelCfg.IsVirtual() ||
				modelConfigResolutionKey(cfg.Agents.Defaults.Provider, modelCfg) != candidate.ConfigKey {
				continue
			}
			return resolvedCandidateModelConfigClone(modelCfg, candidate, workspace), nil
		}
	}
	alias := modelAliasFromCandidateIdentityKey(candidate.IdentityKey)
	for _, modelCfg := range cfg.ModelList {
		if modelCfg == nil || modelCfg.IsVirtual() {
			continue
		}
		if alias != "" && modelCfg.ModelName != alias {
			continue
		}
		provider, modelID := modelProviderAndIDForResolution(cfg.Agents.Defaults.Provider, modelCfg)
		if providers.ModelKey(provider, modelID) != providers.ModelKey(candidate.Provider, candidate.Model) {
			continue
		}
		return resolvedCandidateModelConfigClone(modelCfg, candidate, workspace), nil
	}
	return resolvedRuntimeModelConfig(cfg, candidate.DisplayName, workspace)
}

func resolvedCandidateModelConfigClone(
	modelCfg *config.ModelConfig,
	candidate providers.FallbackCandidate,
	workspace string,
) *config.ModelConfig {
	clone := *modelCfg
	if strings.TrimSpace(clone.Provider) == "" {
		inferredProvider, _ := providers.SplitModelProviderAndID(clone.Model, "")
		if inferredProvider == "" {
			clone.Provider = candidate.Provider
		}
	}
	if clone.Workspace == "" {
		clone.Workspace = workspace
	}
	return &clone
}

// resolvePrimaryProviderForAgent resolves a dedicated provider for the active
// primary model when the model points at a model_list entry. This keeps the
// agent's single-candidate path aligned with the selected model's own
// provider/api_base/api_key instead of inheriting the process default provider.
func resolvePrimaryProviderForAgent(
	cfg *config.Config,
	workspace string,
	agentID string,
	model string,
	fallback providers.LLMProvider,
) providers.LLMProvider {
	model = strings.TrimSpace(model)
	if cfg == nil || model == "" {
		return fallback
	}

	modelCfg, err := resolvedRuntimeModelConfig(cfg, model, workspace)
	if err != nil {
		return fallback
	}

	resolvedProvider, _, err := providers.CreateProviderFromConfig(modelCfg)
	if err != nil {
		logger.WarnCF("agent", "Primary model provider init failed",
			map[string]any{
				"agent_id": agentID,
				"model":    model,
				"error":    err.Error(),
			})
		return &unavailableLLMProvider{model: model, err: err}
	}
	if resolvedProvider == nil {
		return &unavailableLLMProvider{
			model: model,
			err:   fmt.Errorf("primary model %q initialized without a provider", model),
		}
	}
	return resolvedProvider
}

func resolvePrimaryProviderForCandidate(
	cfg *config.Config,
	workspace string,
	agentID string,
	candidate providers.FallbackCandidate,
	fallback providers.LLMProvider,
) providers.LLMProvider {
	if candidate.ConfigKey == "" && candidate.ConfigIndex == 0 {
		return fallback
	}
	modelCfg, err := resolvedCandidateModelConfig(cfg, candidate, workspace)
	if err != nil {
		return &unavailableLLMProvider{model: candidate.Model, err: err}
	}
	resolvedProvider, _, err := providers.CreateProviderFromConfig(modelCfg)
	if err != nil {
		logger.WarnCF("agent", "Primary model provider init failed",
			map[string]any{"agent_id": agentID, "model": candidate.DisplayName, "error": err.Error()})
		return &unavailableLLMProvider{model: candidate.Model, err: err}
	}
	if resolvedProvider == nil {
		return &unavailableLLMProvider{
			model: candidate.Model,
			err:   fmt.Errorf("primary model %q initialized without a provider", candidate.DisplayName),
		}
	}
	return resolvedProvider
}

// resolveAgentModel resolves the primary model for an agent.
func resolveAgentModel(
	agentCfg *config.AgentConfig,
	defaults *config.AgentDefaults,
	definition AgentContextDefinition,
) string {
	if agentCfg != nil && agentCfg.Model != nil && strings.TrimSpace(agentCfg.Model.Primary) != "" {
		return strings.TrimSpace(agentCfg.Model.Primary)
	}
	if definition.Agent != nil && strings.TrimSpace(definition.Agent.Frontmatter.Model) != "" {
		return strings.TrimSpace(definition.Agent.Frontmatter.Model)
	}
	return defaults.GetModelName()
}

// resolveAgentFallbacks resolves the fallback models for an agent.
func resolveAgentFallbacks(agentCfg *config.AgentConfig, defaults *config.AgentDefaults) []string {
	if agentCfg != nil && agentCfg.Model != nil && agentCfg.Model.Fallbacks != nil {
		return agentCfg.Model.Fallbacks
	}
	return defaults.ModelFallbacks
}

func resolveAgentSkillsFilter(agentCfg *config.AgentConfig, definition AgentContextDefinition) []string {
	var global []string
	if definition.Agent != nil && definition.Agent.Frontmatter.Skills != nil {
		global = definition.Agent.Frontmatter.Skills
	}
	if agentCfg == nil || agentCfg.Skills == nil {
		if global == nil {
			return nil
		}
		return append(make([]string, 0, len(global)), global...)
	}
	selected := make([]string, 0, len(agentCfg.Skills))
	for _, skill := range agentCfg.Skills {
		if global == nil || slices.Contains(global, skill) {
			selected = append(selected, skill)
		}
	}
	return selected
}
