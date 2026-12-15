package config

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"regexp"
	"slices"
	"strings"
)

type AgentsConfig struct {
	Defaults AgentDefaults   `json:"defaults"`
	List     []AgentConfig   `json:"list,omitempty"`
	MainBot  string          `json:"main_bot,omitempty"`
	Dispatch *DispatchConfig `json:"dispatch,omitempty"`
}

// MainBotID returns the single agent exposed to messaging channels. Existing
// installations without main_bot keep their previous default agent.
func (a AgentsConfig) MainBotID() string {
	if id := strings.ToLower(strings.TrimSpace(a.MainBot)); id != "" {
		return id
	}
	for _, agent := range a.List {
		if agent.Archived {
			continue
		}
		if agent.Default && strings.TrimSpace(agent.ID) != "" {
			return strings.ToLower(strings.TrimSpace(agent.ID))
		}
	}
	if len(a.List) > 0 && strings.TrimSpace(a.List[0].ID) != "" {
		for _, agent := range a.List {
			if !agent.Archived && strings.TrimSpace(agent.ID) != "" {
				return strings.ToLower(strings.TrimSpace(agent.ID))
			}
		}
	}
	return "main"
}

// ValidateMainBot rejects a configured main_bot that does not identify one of
// the declared agents.
func (a AgentsConfig) ValidateMainBot() error {
	id := strings.ToLower(strings.TrimSpace(a.MainBot))
	if id == "" {
		return nil
	}
	if len(a.List) == 0 {
		if id == "main" {
			return nil
		}
		return fmt.Errorf("agents.main_bot %q does not exist; only the implicit main agent is available", a.MainBot)
	}
	for _, agent := range a.List {
		if strings.ToLower(strings.TrimSpace(agent.ID)) == id {
			if agent.Archived {
				return fmt.Errorf("agents.main_bot %q cannot be archived", a.MainBot)
			}
			return nil
		}
	}
	return fmt.Errorf("agents.main_bot %q does not exist", a.MainBot)
}

var botIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// BotAvatarPresets is the closed set of server-validated bot avatar keys. The
// console renders each key as a local vector avatar; unknown values never come
// from the network.
var BotAvatarPresets = map[string]struct{}{
	"bolt":    {},
	"cloud":   {},
	"compass": {},
	"ember":   {},
	"gem":     {},
	"leaf":    {},
	"moon":    {},
	"moss":    {},
	"orbit":   {},
	"spark":   {},
	"star":    {},
	"wave":    {},
}

// ValidBotID reports whether id is a canonical bot identifier. IDs are stored
// in session scope and cannot change after creation.
func ValidBotID(id string) bool {
	return botIDPattern.MatchString(strings.TrimSpace(id))
}

// ValidBotAvatar reports whether avatar is one of the built-in presets.
func ValidBotAvatar(avatar string) bool {
	avatar = strings.TrimSpace(avatar)
	if avatar == "" {
		return true
	}
	_, ok := BotAvatarPresets[avatar]
	return ok
}

// AgentModelConfig supports both string and structured model config.
// String format: "gpt-4" (just primary, no fallbacks)
// Object format: {"primary": "gpt-4", "fallbacks": ["claude-haiku"]}
type AgentModelConfig struct {
	Primary   string   `json:"primary,omitempty"`
	Fallbacks []string `json:"fallbacks,omitempty"`
}

func (m *AgentModelConfig) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		m.Primary = s
		m.Fallbacks = nil
		return nil
	}
	type raw struct {
		Primary   string   `json:"primary"`
		Fallbacks []string `json:"fallbacks"`
	}
	var r raw
	if err := json.Unmarshal(data, &r); err != nil {
		return err
	}
	m.Primary = r.Primary
	m.Fallbacks = r.Fallbacks
	return nil
}

func (m AgentModelConfig) MarshalJSON() ([]byte, error) {
	if len(m.Fallbacks) == 0 && m.Primary != "" {
		return json.Marshal(m.Primary)
	}
	type raw struct {
		Primary   string   `json:"primary,omitempty"`
		Fallbacks []string `json:"fallbacks,omitempty"`
	}
	return json.Marshal(raw{Primary: m.Primary, Fallbacks: m.Fallbacks})
}

type AgentConfig struct {
	ID           string            `json:"id"`
	Default      bool              `json:"default,omitempty"`
	Name         string            `json:"name,omitempty"`
	Avatar       string            `json:"avatar,omitempty"`
	Archived     bool              `json:"archived,omitempty"`
	Workspace    string            `json:"workspace,omitempty"`
	Description  string            `json:"description,omitempty"`
	Instructions string            `json:"instructions,omitempty"`
	Tools        []string          `json:"tools"`
	Model        *AgentModelConfig `json:"model,omitempty"`
	Skills       []string          `json:"skills"`
	Subagents    *SubagentsConfig  `json:"subagents,omitempty"`
}

type SubagentsConfig struct {
	AllowAgents []string          `json:"allow_agents,omitempty"`
	Model       *AgentModelConfig `json:"model,omitempty"`
}

type DispatchConfig struct {
	Rules []DispatchRule `json:"rules,omitempty"`
}

type DispatchRule struct {
	Name              string           `json:"name,omitempty"`
	Agent             string           `json:"agent"`
	When              DispatchSelector `json:"when"`
	SessionDimensions []string         `json:"session_dimensions,omitempty"`
}

type DispatchSelector struct {
	Channel   string `json:"channel,omitempty"`
	Account   string `json:"account,omitempty"`
	Space     string `json:"space,omitempty"`
	Chat      string `json:"chat,omitempty"`
	Topic     string `json:"topic,omitempty"`
	Sender    string `json:"sender,omitempty"`
	Mentioned *bool  `json:"mentioned,omitempty"`
}

type SessionConfig struct {
	Dimensions    []string            `json:"dimensions,omitempty"`
	IdentityLinks map[string][]string `json:"identity_links,omitempty"`
	DmScope       string              `json:"dm_scope,omitempty"`
}

// ApplyDmScope translates the user-facing dm_scope value into the internal
// dimensions array that the routing layer consumes. It is a no-op when
// DmScope is empty or when Dimensions is already set (explicit Dimensions
// take precedence over the derived value).
func (s *SessionConfig) ApplyDmScope() {
	if s.DmScope == "" || len(s.Dimensions) > 0 {
		return
	}
	switch s.DmScope {
	case "per-channel-peer":
		s.Dimensions = []string{"chat", "sender"}
	case "per-channel":
		s.Dimensions = []string{"chat"}
	case "per-peer":
		s.Dimensions = []string{"sender"}
	case "global":
		s.Dimensions = nil
	}
}

// DeriveDmScope sets DmScope based on Dimensions when DmScope is empty.
// This handles legacy/fresh configs that only have explicit Dimensions
// without a corresponding DmScope value, ensuring the API response always
// includes a dm_scope that matches the actual runtime dimensions.
func (s *SessionConfig) DeriveDmScope() {
	if s.DmScope != "" || len(s.Dimensions) == 0 {
		return
	}
	switch {
	case slices.Equal(s.Dimensions, []string{"chat", "sender"}):
		s.DmScope = "per-channel-peer"
	case slices.Equal(s.Dimensions, []string{"chat"}):
		s.DmScope = "per-channel"
	case slices.Equal(s.Dimensions, []string{"sender"}):
		s.DmScope = "per-peer"
	}
	// Dimensions not matching any known scope mapping (custom array)
	// is fine — DmScope stays empty and the UI can handle it.
}

// RoutingConfig controls the intelligent model routing feature.
// When enabled, each incoming message is scored against structural features
// (message length, code blocks, tool call history, conversation depth, attachments).
// Messages scoring below Threshold are sent to LightModel; all others use the
// agent's primary model. This reduces cost and latency for simple tasks without
// requiring any keyword matching — all scoring is language-agnostic.
type RoutingConfig struct {
	Enabled    bool    `json:"enabled"`
	LightModel string  `json:"light_model"` // model_name from model_list to use for simple tasks
	Threshold  float64 `json:"threshold"`   // complexity score in [0,1]; score >= threshold → primary model
}

// SubTurnConfig configures the SubTurn execution system.
type SubTurnConfig struct {
	MaxDepth              int `json:"max_depth"               env:"GOGOCLAW_AGENTS_DEFAULTS_SUBTURN_MAX_DEPTH"`
	MaxConcurrent         int `json:"max_concurrent"          env:"GOGOCLAW_AGENTS_DEFAULTS_SUBTURN_MAX_CONCURRENT"`
	DefaultTimeoutMinutes int `json:"default_timeout_minutes" env:"GOGOCLAW_AGENTS_DEFAULTS_SUBTURN_DEFAULT_TIMEOUT_MINUTES"`
	DefaultTokenBudget    int `json:"default_token_budget"    env:"GOGOCLAW_AGENTS_DEFAULTS_SUBTURN_DEFAULT_TOKEN_BUDGET"`
	ConcurrencyTimeoutSec int `json:"concurrency_timeout_sec" env:"GOGOCLAW_AGENTS_DEFAULTS_SUBTURN_CONCURRENCY_TIMEOUT_SEC"`
}

type ToolFeedbackConfig struct {
	Enabled          bool `json:"enabled"           env:"GOGOCLAW_AGENTS_DEFAULTS_TOOL_FEEDBACK_ENABLED"`
	MaxArgsLength    int  `json:"max_args_length"   env:"GOGOCLAW_AGENTS_DEFAULTS_TOOL_FEEDBACK_MAX_ARGS_LENGTH"`
	SeparateMessages bool `json:"separate_messages" env:"GOGOCLAW_AGENTS_DEFAULTS_TOOL_FEEDBACK_SEPARATE_MESSAGES"`
}

type AgentDefaults struct {
	Workspace                 string                `json:"workspace"                        env:"GOGOCLAW_AGENTS_DEFAULTS_WORKSPACE"`
	RestrictToWorkspace       bool                  `json:"restrict_to_workspace"            env:"GOGOCLAW_AGENTS_DEFAULTS_RESTRICT_TO_WORKSPACE"`
	AllowReadOutsideWorkspace bool                  `json:"allow_read_outside_workspace"     env:"GOGOCLAW_AGENTS_DEFAULTS_ALLOW_READ_OUTSIDE_WORKSPACE"`
	Provider                  string                `json:"provider"                         env:"GOGOCLAW_AGENTS_DEFAULTS_PROVIDER"`
	ModelName                 string                `json:"model_name"                       env:"GOGOCLAW_AGENTS_DEFAULTS_MODEL_NAME"`
	ModelFallbacks            []string              `json:"model_fallbacks,omitempty"`
	ImageModel                string                `json:"image_model,omitempty"            env:"GOGOCLAW_AGENTS_DEFAULTS_IMAGE_MODEL"`
	ImageModelFallbacks       []string              `json:"image_model_fallbacks,omitempty"`
	MaxTokens                 int                   `json:"max_tokens"                       env:"GOGOCLAW_AGENTS_DEFAULTS_MAX_TOKENS"`
	ContextWindow             int                   `json:"context_window,omitempty"         env:"GOGOCLAW_AGENTS_DEFAULTS_CONTEXT_WINDOW"`
	Temperature               *float64              `json:"temperature,omitempty"            env:"GOGOCLAW_AGENTS_DEFAULTS_TEMPERATURE"`
	MaxToolIterations         int                   `json:"max_tool_iterations"              env:"GOGOCLAW_AGENTS_DEFAULTS_MAX_TOOL_ITERATIONS"`
	SummarizeMessageThreshold int                   `json:"summarize_message_threshold"      env:"GOGOCLAW_AGENTS_DEFAULTS_SUMMARIZE_MESSAGE_THRESHOLD"`
	SummarizeTokenPercent     int                   `json:"summarize_token_percent"          env:"GOGOCLAW_AGENTS_DEFAULTS_SUMMARIZE_TOKEN_PERCENT"`
	MaxMediaSize              int                   `json:"max_media_size,omitempty"         env:"GOGOCLAW_AGENTS_DEFAULTS_MAX_MEDIA_SIZE"`
	MemoryContextTokens       int                   `json:"memory_context_tokens,omitempty" env:"GOGOCLAW_AGENTS_DEFAULTS_MEMORY_CONTEXT_TOKENS"`
	Routing                   *RoutingConfig        `json:"routing,omitempty"`
	SteeringMode              string                `json:"steering_mode,omitempty"          env:"GOGOCLAW_AGENTS_DEFAULTS_STEERING_MODE"`      // "one-at-a-time" (default) or "all"
	MaxParallelTurns          int                   `json:"max_parallel_turns,omitempty"     env:"GOGOCLAW_AGENTS_DEFAULTS_MAX_PARALLEL_TURNS"` // Max concurrent turns (0 or 1 = sequential)
	SubTurn                   SubTurnConfig         `json:"subturn"                                                                                      envPrefix:"GOGOCLAW_AGENTS_DEFAULTS_SUBTURN_"`
	ToolFeedback              ToolFeedbackConfig    `json:"tool_feedback,omitempty"`
	SplitOnMarker             bool                  `json:"split_on_marker"                  env:"GOGOCLAW_AGENTS_DEFAULTS_SPLIT_ON_MARKER"` // split messages on <|[SPLIT]|> marker
	ContextManager            string                `json:"context_manager,omitempty"        env:"GOGOCLAW_AGENTS_DEFAULTS_CONTEXT_MANAGER"`
	ContextManagerConfig      json.RawMessage       `json:"context_manager_config,omitempty" env:"GOGOCLAW_AGENTS_DEFAULTS_CONTEXT_MANAGER_CONFIG"`
	TurnProfile               TurnProfileConfig     `json:"turn_profile,omitempty"`
	MaxLLMRetries             int                   `json:"max_llm_retries,omitempty"        env:"GOGOCLAW_AGENTS_DEFAULTS_MAX_LLM_RETRIES"`
	LLMRetryBackoffSecs       int                   `json:"llm_retry_backoff_secs,omitempty" env:"GOGOCLAW_AGENTS_DEFAULTS_LLM_RETRY_BACKOFF_SECS"`
	UsageGovernance           UsageGovernanceConfig `json:"usage_governance,omitempty"`
}

// UsageGovernanceConfig controls preflight token budgets. Zero disables the
// corresponding budget. The default response to an exceeded budget is to stop
// before the next model call; warn only exists for explicitly relaxed installs.
type UsageGovernanceConfig struct {
	SessionTokenBudget int    `json:"session_token_budget,omitempty" env:"GOGOCLAW_AGENTS_DEFAULTS_USAGE_GOVERNANCE_SESSION_TOKEN_BUDGET"`
	DailyTokenBudget   int    `json:"daily_token_budget,omitempty" env:"GOGOCLAW_AGENTS_DEFAULTS_USAGE_GOVERNANCE_DAILY_TOKEN_BUDGET"`
	OnBudgetExceeded   string `json:"on_budget_exceeded,omitempty" env:"GOGOCLAW_AGENTS_DEFAULTS_USAGE_GOVERNANCE_ON_BUDGET_EXCEEDED"`
}

func (c UsageGovernanceConfig) EffectiveOnBudgetExceeded() string {
	switch strings.ToLower(strings.TrimSpace(c.OnBudgetExceeded)) {
	case "warn":
		return "warn"
	default:
		return "stop"
	}
}

func (c UsageGovernanceConfig) Enabled() bool {
	return c.SessionTokenBudget > 0 || c.DailyTokenBudget > 0
}

func (c UsageGovernanceConfig) Validate() error {
	if c.SessionTokenBudget < 0 || c.DailyTokenBudget < 0 {
		return fmt.Errorf("usage governance token budgets must be non-negative")
	}
	switch strings.ToLower(strings.TrimSpace(c.OnBudgetExceeded)) {
	case "", "stop", "warn":
		return nil
	default:
		return fmt.Errorf("usage_governance.on_budget_exceeded must be stop or warn")
	}
}

const DefaultMaxMediaSize = 20 * 1024 * 1024 // 20 MB

func (d *AgentDefaults) GetMemoryContextTokens() int {
	if d.MemoryContextTokens > 0 {
		return d.MemoryContextTokens
	}
	return 2048
}

func (d *AgentDefaults) GetMaxMediaSize() int {
	if d.MaxMediaSize > 0 {
		return d.MaxMediaSize
	}
	return DefaultMaxMediaSize
}

// GetToolFeedbackMaxArgsLength returns the max visible text length for tool argument previews.
func (d *AgentDefaults) GetToolFeedbackMaxArgsLength() int {
	if d.ToolFeedback.MaxArgsLength > 0 {
		return d.ToolFeedback.MaxArgsLength
	}
	return 300
}

// IsToolFeedbackEnabled returns true when tool feedback messages should be sent to the chat.
func (d *AgentDefaults) IsToolFeedbackEnabled() bool {
	return d.ToolFeedback.Enabled
}

// IsToolFeedbackSeparateMessagesEnabled returns true when each tool feedback
// update should be sent as its own chat message instead of editing a single
// in-place progress message.
func (d *AgentDefaults) IsToolFeedbackSeparateMessagesEnabled() bool {
	return d.ToolFeedback.SeparateMessages
}

// GetModelName returns the effective model name for the agent defaults.
// It prefers the new "model_name" field but falls back to "model" for backward compatibility.
func (d *AgentDefaults) GetModelName() string {
	return d.ModelName
}

// GroupTriggerConfig controls when the bot responds in group chats.
type GroupTriggerConfig struct {
	MentionOnly bool     `json:"mention_only,omitempty"`
	Prefixes    []string `json:"prefixes,omitempty"`
}

// TypingConfig controls typing indicator behavior.
type TypingConfig struct {
	Enabled bool `json:"enabled,omitempty"`
}

// PlaceholderConfig controls placeholder message behavior.
type PlaceholderConfig struct {
	Enabled bool                `json:"enabled"`
	Text    FlexibleStringSlice `json:"text,omitempty"`
}

// GetRandomText returns a random placeholder text, or default if none set.
func (p *PlaceholderConfig) GetRandomText() string {
	if len(p.Text) == 0 {
		return "Thinking..."
	}
	if len(p.Text) == 1 {
		return p.Text[0]
	}
	idx := rand.Intn(len(p.Text))
	return p.Text[idx]
}

type StreamingConfig struct {
	Enabled         bool `json:"enabled,omitempty"`
	ThrottleSeconds int  `json:"throttle_seconds,omitempty"`
	MinGrowthChars  int  `json:"min_growth_chars,omitempty"`
}

func (c StreamingConfig) IsZero() bool {
	return !c.Enabled && c.ThrottleSeconds == 0 && c.MinGrowthChars == 0
}

func (c StreamingConfig) WithDefaults(throttleSeconds, minGrowthChars int) StreamingConfig {
	if c.Enabled {
		if c.ThrottleSeconds == 0 {
			c.ThrottleSeconds = throttleSeconds
		}
		if c.MinGrowthChars == 0 {
			c.MinGrowthChars = minGrowthChars
		}
	}
	return c
}
