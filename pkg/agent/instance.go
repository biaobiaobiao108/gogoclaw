package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/biaobiaobiao108/gogoclaw/pkg/config"
	"github.com/biaobiaobiao108/gogoclaw/pkg/isolation"
	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/routing"
	"github.com/biaobiaobiao108/gogoclaw/pkg/session"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tools"
	"github.com/biaobiaobiao108/gogoclaw/pkg/usage"
)

// AgentInstance represents a configured agent using the shared workspace.
type AgentInstance struct {
	modelMu                   *sync.RWMutex
	ID                        string
	Name                      string
	Description               string
	Model                     string
	Fallbacks                 []string
	Workspace                 string
	MaxIterations             int
	MaxTokens                 int
	Temperature               float64
	ThinkingLevel             ThinkingLevel
	ThinkingLevelConfigured   bool
	ContextWindow             int
	SummarizeMessageThreshold int
	SummarizeTokenPercent     int
	Provider                  providers.LLMProvider
	Sessions                  session.SessionStore
	ContextBuilder            *ContextBuilder
	Tools                     *tools.ToolRegistry
	Definition                AgentContextDefinition
	Subagents                 *config.SubagentsConfig
	SkillsFilter              []string
	MCPServerAllowlist        map[string]struct{}
	Candidates                []providers.FallbackCandidate
	ImageCandidates           []providers.FallbackCandidate

	// Router is non-nil when model routing is configured and the light model
	// was successfully resolved. It scores each incoming message and decides
	// whether to route to LightCandidates or stay with Candidates.
	Router *routing.Router
	// LightCandidates holds the resolved provider candidates for the light model.
	// Pre-computed at agent creation to avoid repeated model_list lookups at runtime.
	LightCandidates []providers.FallbackCandidate
	// LightProvider is the concrete provider instance for the configured light model.
	// It is only used when routing selects the light tier for a turn.
	LightProvider providers.LLMProvider
	// CandidateProviders maps candidate identity keys to per-candidate LLMProvider
	// instances. Config-index keys preserve duplicate model_list entries while
	// provider/model keys remain available for callers without a config identity.
	CandidateProviders map[string]providers.LLMProvider
	UsageGovernance    config.UsageGovernanceConfig
	UsagePricing       map[string]usage.CostRates
	usageStore         usage.Store
	usageLedger        usage.Store
	usageGuard         *usage.Guard
}

var fallbackAgentModelMu sync.RWMutex

type unavailableLLMProvider struct {
	model string
	err   error
}

func (p *unavailableLLMProvider) Chat(
	context.Context,
	[]providers.Message,
	[]providers.ToolDefinition,
	string,
	map[string]any,
) (*providers.LLMResponse, error) {
	return nil, &providers.FailoverError{
		Reason:  providers.FailoverNetwork,
		Model:   p.model,
		Wrapped: p.err,
	}
}

func (p *unavailableLLMProvider) GetDefaultModel() string { return p.model }

// mustNewAgentInstance is the test-only counterpart of newAgentInstance: it
// panics on error instead of returning one.
func mustNewAgentInstance(
	agentCfg *config.AgentConfig, defaults *config.AgentDefaults, cfg *config.Config, provider providers.LLMProvider,
) *AgentInstance {
	instance, err := newAgentInstance(agentCfg, defaults, cfg, provider)
	if err != nil {
		panic(err)
	}
	return instance
}

func newAgentInstance(
	agentCfg *config.AgentConfig,
	defaults *config.AgentDefaults,
	cfg *config.Config,
	provider providers.LLMProvider,
) (*AgentInstance, error) {
	if cfg != nil {
		// Keep the subprocess isolation runtime aligned with the latest loaded config
		// before any tools or providers start spawning child processes.
		isolation.Configure(cfg)
	}

	workspace := expandHome(defaults.Workspace)
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		return nil, fmt.Errorf("create workspace: %w", err)
	}
	sessionsDir := filepath.Join(workspace, "sessions")
	sessions, err := initSessionStore(sessionsDir)
	if err != nil {
		return nil, err
	}

	definition := loadAgentDefinition(workspace)

	model := resolveAgentModel(agentCfg, defaults, definition)
	fallbacks := resolveAgentFallbacks(agentCfg, defaults)

	restrict := defaults.RestrictToWorkspace
	readRestrict := restrict && !defaults.AllowReadOutsideWorkspace

	// Compile path whitelist patterns from config.
	allowReadPaths := buildAllowReadPatterns(cfg)
	allowWritePaths := compilePatterns(cfg.Tools.AllowWritePaths)
	agentToolAllowlist := resolveAgentToolAllowlist(definition)
	if agentCfg != nil && agentCfg.Tools != nil {
		allowed := make(map[string]bool, len(agentToolAllowlist))
		for _, name := range agentToolAllowlist {
			allowed[name] = true
		}
		selected := make([]string, 0, len(agentCfg.Tools))
		for _, name := range agentCfg.Tools {
			name = strings.ToLower(strings.TrimSpace(name))
			if name != "" && (agentToolAllowlist == nil || allowed[name]) {
				selected = append(selected, name)
			}
		}
		agentToolAllowlist = selected
	}
	agentMCPServerAllowlist := resolveAgentMCPServerAllowlist(definition)

	toolsRegistry := tools.NewToolRegistry()
	toolsRegistry.SetAllowlist(agentToolAllowlist)

	if cfg.Tools.IsToolEnabled("read_file") {
		maxReadFileSize := cfg.Tools.ReadFile.MaxReadFileSize
		switch cfg.Tools.ReadFile.EffectiveMode() {
		case config.ReadFileModeLines:
			toolsRegistry.Register(tools.NewReadFileLinesTool(workspace, readRestrict, maxReadFileSize, allowReadPaths))
		default:
			toolsRegistry.Register(tools.NewReadFileBytesTool(workspace, readRestrict, maxReadFileSize, allowReadPaths))
		}
	}
	if cfg.Tools.IsToolEnabled("edit_file") {
		toolsRegistry.Register(tools.NewEditFileToolWithLimit(
			workspace,
			restrict,
			int64(cfg.Tools.EditFile.MaxFileSize),
			allowWritePaths,
		))
	}
	if cfg.Tools.IsToolEnabled("append_file") {
		toolsRegistry.Register(tools.NewAppendFileToolWithLimit(
			workspace,
			restrict,
			int64(cfg.Tools.AppendFile.MaxFileSize),
			allowWritePaths,
		))
	}
	// Build write_file's copy from the registered editors so it steers the agent
	// to edit_file/append_file only when those tools are actually available.
	if cfg.Tools.IsToolEnabled("write_file") {
		writeTool := tools.NewWriteFileTool(workspace, restrict, allowWritePaths)
		var altTools []string
		if toolsRegistry.HasRegistered("append_file") {
			altTools = append(altTools, "append_file")
		}
		if toolsRegistry.HasRegistered("edit_file") {
			altTools = append(altTools, "edit_file")
		}
		writeTool.SetAlternativeTools(altTools)
		toolsRegistry.Register(writeTool)
	}
	if cfg.Tools.IsToolEnabled("list_dir") {
		toolsRegistry.Register(tools.NewListDirTool(workspace, readRestrict, allowReadPaths))
	}
	if cfg.Tools.IsToolEnabled("search_files") {
		toolsRegistry.Register(tools.NewSearchFilesTool(workspace, readRestrict, allowReadPaths))
	}
	if cfg.Tools.IsToolEnabled("extract_document") {
		toolsRegistry.Register(tools.NewExtractDocumentTool(workspace, readRestrict, allowReadPaths))
	}
	if cfg.Tools.IsToolEnabled("exec") {
		execTool, err := tools.NewExecToolWithConfig(workspace, restrict, cfg, allowWritePaths)
		if err != nil {
			logger.ErrorCF("agent", "Failed to initialize exec tool; continuing without exec",
				map[string]any{"error": err.Error()})
		} else {
			toolsRegistry.Register(execTool)
		}
	}

	mcpDiscoveryActive := agentHasDiscoverableMCPServers(cfg, agentMCPServerAllowlist)
	contextBuilder := NewContextBuilder(workspace).
		WithToolDiscovery(mcpDiscoveryActive).
		WithSplitOnMarker(cfg.Agents.Defaults.SplitOnMarker)

	agentID := routing.DefaultAgentID
	agentName := ""
	var subagents *config.SubagentsConfig
	var skillsFilter []string
	var agentDescription string

	if agentCfg != nil {
		agentID = routing.NormalizeAgentID(agentCfg.ID)
		agentName = agentCfg.Name
		agentDescription = agentCfg.Description
		contextBuilder.roleInstructions = agentCfg.Instructions
		if agentName == "" && (agentCfg.Default || agentID == routing.DefaultAgentID) && definition.Agent != nil && strings.TrimSpace(definition.Agent.Frontmatter.Name) != "" {
			agentName = strings.TrimSpace(definition.Agent.Frontmatter.Name)
		}
		subagents = agentCfg.Subagents
		skillsFilter = resolveAgentSkillsFilter(agentCfg, definition)
	}
	warnOnUnknownAgentMCPServerDeclarations(agentID, workspace, cfg, definition)

	maxIter := defaults.MaxToolIterations
	if maxIter == 0 {
		maxIter = 20
	}

	maxTokens := defaults.MaxTokens
	if maxTokens == 0 {
		maxTokens = 8192
	}

	contextWindow := defaults.ContextWindow
	if contextWindow == 0 {
		// Default heuristic: 4x the output token limit.
		// Most models have context windows well above their output limits
		// (e.g., GPT-4o 128k ctx / 16k out, Claude 200k ctx / 8k out).
		// 4x is a conservative lower bound that avoids premature
		// summarization while remaining safe — the reactive
		// forceCompression handles any overshoot.
		contextWindow = maxTokens * 4
	}
	contextBuilder.WithMemoryContextBudget(min(defaults.GetMemoryContextTokens(), max(1, (contextWindow-maxTokens)/8)))

	temperature := 0.7
	if defaults.Temperature != nil {
		temperature = *defaults.Temperature
	}

	var thinkingLevelStr string
	if mc, err := cfg.GetModelConfig(model); err == nil {
		thinkingLevelStr = mc.ThinkingLevel
	}
	thinkingLevel := parseThinkingLevel(thinkingLevelStr)
	thinkingLevelConfigured := isConfiguredThinkingLevel(thinkingLevelStr)

	summarizeMessageThreshold := defaults.SummarizeMessageThreshold
	if summarizeMessageThreshold == 0 {
		summarizeMessageThreshold = 20
	}

	summarizeTokenPercent := defaults.SummarizeTokenPercent
	if summarizeTokenPercent == 0 {
		summarizeTokenPercent = 75
	}

	// Resolve fallback candidates
	candidates := resolveModelCandidates(cfg, defaults.Provider, model, fallbacks)
	usesInjectedPrimary := provider != nil &&
		strings.TrimSpace(model) == strings.TrimSpace(defaults.GetModelName())
	if !usesInjectedPrimary && len(candidates) > 0 {
		provider = resolvePrimaryProviderForCandidate(
			cfg,
			workspace,
			agentID,
			candidates[0],
			provider,
		)
	} else if !usesInjectedPrimary {
		provider = resolvePrimaryProviderForAgent(cfg, workspace, agentID, model, provider)
	}
	imageCandidates := resolveModelCandidates(
		cfg,
		defaults.Provider,
		defaults.ImageModel,
		defaults.ImageModelFallbacks,
	)

	candidateProviders := make(map[string]providers.LLMProvider)
	if len(candidates) > 1 {
		inheritPrimaryProviderForCandidates(
			cfg,
			workspace,
			candidates[0],
			candidates[1:],
			provider,
			candidateProviders,
		)
		populateCandidateProvidersFromCandidates(cfg, workspace, candidates[1:], candidateProviders)
	}
	if strings.TrimSpace(defaults.ImageModel) != "" {
		if len(candidates) > 0 {
			inheritPrimaryProviderForCandidates(
				cfg,
				workspace,
				candidates[0],
				imageCandidates,
				provider,
				candidateProviders,
			)
		}
		populateCandidateProvidersFromCandidates(cfg, workspace, imageCandidates, candidateProviders)
	}

	// Model routing setup: pre-resolve light model candidates at creation time
	// to avoid repeated model_list lookups on every incoming message.
	var router *routing.Router
	var lightCandidates []providers.FallbackCandidate
	var lightProvider providers.LLMProvider
	if rc := defaults.Routing; rc != nil && rc.Enabled && rc.LightModel != "" {
		resolved := resolveModelCandidates(cfg, defaults.Provider, rc.LightModel, nil)
		if len(resolved) > 0 {
			lightModelCfg, err := resolvedCandidateModelConfig(cfg, resolved[0], workspace)
			if err != nil {
				logger.WarnCF(
					"agent",
					"Routing light model config invalid; routing disabled",
					map[string]any{
						"light_model": rc.LightModel,
						"agent_id":    agentID,
						"error":       err.Error(),
					},
				)
			} else {
				lp, _, err := providers.CreateProviderFromConfig(lightModelCfg)
				if err != nil {
					logger.WarnCF("agent", "Routing light model provider init failed; routing disabled",
						map[string]any{"light_model": rc.LightModel, "agent_id": agentID, "error": err.Error()})
				} else {
					router = routing.New(routing.RouterConfig{
						LightModel: rc.LightModel,
						Threshold:  rc.Threshold,
					})
					lightCandidates = resolved
					lightProvider = lp
					populateCandidateProvidersFromCandidates(cfg, workspace, resolved, candidateProviders)
				}
			}
		} else {
			logger.WarnCF("agent", "Routing light model not found; routing disabled",
				map[string]any{"light_model": rc.LightModel, "agent_id": agentID})
		}
	}

	instance := &AgentInstance{
		modelMu:                   &sync.RWMutex{},
		ID:                        agentID,
		Name:                      agentName,
		Description:               agentDescription,
		Model:                     model,
		Fallbacks:                 fallbacks,
		Workspace:                 workspace,
		MaxIterations:             maxIter,
		MaxTokens:                 maxTokens,
		Temperature:               temperature,
		ThinkingLevel:             thinkingLevel,
		ThinkingLevelConfigured:   thinkingLevelConfigured,
		ContextWindow:             contextWindow,
		SummarizeMessageThreshold: summarizeMessageThreshold,
		SummarizeTokenPercent:     summarizeTokenPercent,
		Provider:                  provider,
		Sessions:                  sessions,
		ContextBuilder:            contextBuilder,
		Tools:                     toolsRegistry,
		Definition:                definition,
		Subagents:                 subagents,
		SkillsFilter:              skillsFilter,
		MCPServerAllowlist:        agentMCPServerAllowlist,
		Candidates:                candidates,
		ImageCandidates:           imageCandidates,
		Router:                    router,
		LightCandidates:           lightCandidates,
		LightProvider:             lightProvider,
		CandidateProviders:        candidateProviders,
		UsageGovernance:           defaults.UsageGovernance,
		UsagePricing:              buildUsagePricing(cfg),
	}
	if store, ok := sessions.(usage.Store); ok {
		instance.usageStore = store
		instance.usageLedger = store
	}
	instance.usageGuard = usage.NewGuard()
	return instance, nil
}
