package config

import (
	"fmt"
	"strings"

	providercommon "github.com/biaobiaobiao108/gogoclaw/pkg/providers/common"
)

// ModelConfig represents a model-centric provider configuration.
// It allows adding new providers (especially OpenAI-compatible ones) via configuration only.
// The Model field may be either a plain model identifier or a provider-prefixed
// identifier such as "openai/gpt-5.4" or "nvidia/z-ai/glm-5.1".
// Supported providers include openai, anthropic-messages, gemini,
// and named OpenAI-compatible protocols such as
// groq, deepseek, modelscope, and novita.
type ModelConfig struct {
	// Required fields
	ModelName string `json:"model_name"` // User-facing alias for the model
	Provider  string `json:"provider"`   // Provider name for routing and selection. When empty, provider resolution infers it from Model.
	Model     string `json:"model"`      // Model identifier, optionally provider-prefixed.

	// HTTP-based providers
	APIBase   string   `json:"api_base,omitempty"`  // API endpoint URL
	Proxy     string   `json:"proxy,omitempty"`     // HTTP proxy URL
	Fallbacks []string `json:"fallbacks,omitempty"` // Fallback model names for failover

	// Provider connection settings
	AuthMethod  string `json:"auth_method,omitempty"`  // Connection hint (local forces a reachability probe)
	ConnectMode string `json:"connect_mode,omitempty"` // Connection mode: stdio, grpc
	Workspace   string `json:"workspace,omitempty"`    // Workspace path for CLI-based providers

	// Optional optimizations
	RPM                 int                  `json:"rpm,omitempty"`              // Requests per minute limit
	MaxTokensField      string               `json:"max_tokens_field,omitempty"` // Field name for max tokens (e.g., "max_completion_tokens")
	RequestTimeout      int                  `json:"request_timeout,omitempty"`
	ThinkingLevel       string               `json:"thinking_level,omitempty"`        // Extended thinking: off|low|medium|high|xhigh|adaptive
	ToolSchemaTransform string               `json:"tool_schema_transform,omitempty"` // Optional tool schema compatibility transform (e.g. "simple")
	Streaming           ModelStreamingConfig `json:"streaming"`                       // Provider streaming defaults on; an explicit false disables it
	ExtraBody           map[string]any       `json:"extra_body,omitempty"`            // Additional fields to inject into request body
	CustomHeaders       map[string]string    `json:"custom_headers,omitempty"`        // Additional headers to inject into every HTTP request
	// Optional accounting prices in USD per one million tokens. They are used
	// only for local usage reporting and are never sent to providers.
	InputCostPerMillionUSD  float64 `json:"input_cost_per_million_usd,omitempty"`
	OutputCostPerMillionUSD float64 `json:"output_cost_per_million_usd,omitempty"`

	APIKeys SecureStrings `json:"api_keys,omitzero" yaml:"api_keys,omitempty"` // API authentication keys (multiple keys for failover)

	// Enabled indicates whether this model entry is active. When omitted in an
	// existing config, load treats the entry as enabled to preserve its previous
	// behavior. New writes always persist the field so disabled stays disabled.
	Enabled bool `json:"enabled" yaml:"enabled"`
	// enabledExplicit distinguishes an omitted field, which is enabled for
	// compatibility, from an explicit false.
	enabledExplicit bool
	// UserAgent is the user agent string to use for HTTP requests.
	UserAgent string `json:"user_agent,omitempty" yaml:"-"`

	// isVirtual marks this model as a virtual model generated from multi-key expansion.
	// Virtual models should not be persisted to config files.
	isVirtual bool
}

// APIKey returns the first API key from apiKeys
func (c *ModelConfig) APIKey() string {
	if len(c.APIKeys) > 0 {
		return c.APIKeys[0].String()
	}
	return ""
}

// IsVirtual returns true if this model was generated from multi-key expansion.
func (c *ModelConfig) IsVirtual() bool {
	return c.isVirtual
}

// IsEnabled reports whether the model may be used for resolution. Historically
// the enabled field was optional, so an unset programmatic value remains enabled.
func (c *ModelConfig) IsEnabled() bool {
	return c != nil && (c.Enabled || !c.enabledExplicit)
}

// SetEnabled records an explicit model enable/disable choice.
func (c *ModelConfig) SetEnabled(enabled bool) {
	if c == nil {
		return
	}
	c.Enabled = enabled
	c.enabledExplicit = true
}

// UsesRemovedLogin identifies models configured for the removed provider login paths.
func (c *ModelConfig) UsesRemovedLogin() bool {
	switch strings.ToLower(strings.TrimSpace(c.AuthMethod)) {
	case "oauth", "token":
		return true
	}
	provider := strings.TrimSpace(c.Provider)
	if provider == "" {
		if prefix, _, found := strings.Cut(strings.TrimSpace(c.Model), "/"); found {
			provider = strings.TrimSpace(prefix)
		}
	}
	return strings.EqualFold(provider, "antigravity") || strings.EqualFold(provider, "google-antigravity")
}

// Validate checks if the ModelConfig has all required fields.
func (c *ModelConfig) Validate() error {
	if c.ModelName == "" {
		return fmt.Errorf("model_name is required")
	}
	if c.Model == "" {
		return fmt.Errorf("model is required")
	}
	if c.IsEnabled() && c.UsesRemovedLogin() {
		return fmt.Errorf("saved model login is no longer supported; configure an API key")
	}
	if _, err := providercommon.NormalizeToolSchemaTransform(c.ToolSchemaTransform); err != nil {
		return err
	}

	// Reject whitespace in model identifier
	if strings.ContainsAny(c.Model, " \t\n\r") {
		return fmt.Errorf("model identifier contains whitespace")
	}

	// Reject leading slash
	if strings.HasPrefix(c.Model, "/") {
		return fmt.Errorf("model identifier must not start with /")
	}

	// Reject consecutive slashes
	if strings.Contains(c.Model, "//") {
		return fmt.Errorf("model identifier must not contain //")
	}
	if c.InputCostPerMillionUSD < 0 || c.OutputCostPerMillionUSD < 0 {
		return fmt.Errorf("model token prices must be non-negative")
	}
	return nil
}

func (c *ModelConfig) SetAPIKey(value string) {
	if len(c.APIKeys) > 0 {
		c.APIKeys[0].Set(value)
	} else {
		c.APIKeys = append(c.APIKeys, NewSecureString(value))
	}
}
