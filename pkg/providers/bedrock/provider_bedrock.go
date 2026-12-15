//go:build bedrock

// GoGoClaw - Ultra-lightweight personal AI agent
// License: MIT
//
// Copyright (c) 2026 GoGoClaw contributors

// Package bedrock implements the LLM provider interface for AWS Bedrock.
// It uses the Bedrock Runtime Converse API for unified access to multiple
// model families (Claude, Llama, Mistral, etc.) with tool/function calling support.
package bedrock

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/common"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/protocoltypes"
)

type (
	ToolCall               = protocoltypes.ToolCall
	FunctionCall           = protocoltypes.FunctionCall
	LLMResponse            = protocoltypes.LLMResponse
	UsageInfo              = protocoltypes.UsageInfo
	Message                = protocoltypes.Message
	ToolDefinition         = protocoltypes.ToolDefinition
	ToolFunctionDefinition = protocoltypes.ToolFunctionDefinition
)

// Provider implements the LLM provider interface for AWS Bedrock.
type Provider struct {
	client         *bedrockruntime.Client
	region         string
	requestTimeout time.Duration
}

// Option configures the Bedrock Provider.
type Option func(*providerConfig)

type providerConfig struct {
	region         string
	profile        string
	baseEndpoint   string
	requestTimeout time.Duration
}

// WithRegion sets the AWS region for Bedrock requests.
func WithRegion(region string) Option {
	return func(c *providerConfig) {
		c.region = region
	}
}

// WithProfile sets the AWS profile to use for credentials.
func WithProfile(profile string) Option {
	return func(c *providerConfig) {
		c.profile = profile
	}
}

// WithBaseEndpoint sets a custom Bedrock endpoint URL.
// Example: https://bedrock-runtime.us-east-1.amazonaws.com
func WithBaseEndpoint(endpoint string) Option {
	return func(c *providerConfig) {
		c.baseEndpoint = endpoint
	}
}

// WithRequestTimeout sets the timeout for Bedrock API requests.
func WithRequestTimeout(timeout time.Duration) Option {
	return func(c *providerConfig) {
		c.requestTimeout = timeout
	}
}

// NewProvider creates a new AWS Bedrock provider.
// It uses the default AWS credential chain (env vars, shared config, IAM roles, etc.).
func NewProvider(ctx context.Context, opts ...Option) (*Provider, error) {
	pc := &providerConfig{}
	for _, opt := range opts {
		opt(pc)
	}

	// Build AWS config options
	var configOpts []func(*config.LoadOptions) error

	if pc.region != "" {
		configOpts = append(configOpts, config.WithRegion(pc.region))
	}

	if pc.profile != "" {
		configOpts = append(configOpts, config.WithSharedConfigProfile(pc.profile))
	}

	// Load AWS config with automatic credential discovery
	cfg, err := config.LoadDefaultConfig(ctx, configOpts...)
	if err != nil {
		return nil, fmt.Errorf("loading AWS config: %w", err)
	}

	// Validate region is set - required for Bedrock request signing
	if cfg.Region == "" {
		return nil, fmt.Errorf(
			"AWS region not configured: set AWS_REGION, AWS_DEFAULT_REGION, or use WithRegion option",
		)
	}

	// Build client options
	var clientOpts []func(*bedrockruntime.Options)
	if pc.baseEndpoint != "" {
		clientOpts = append(clientOpts, func(o *bedrockruntime.Options) {
			o.BaseEndpoint = aws.String(pc.baseEndpoint)
		})
	}

	client := bedrockruntime.NewFromConfig(cfg, clientOpts...)

	return &Provider{
		client:         client,
		region:         cfg.Region,
		requestTimeout: pc.requestTimeout,
	}, nil
}

// converseParams holds the shared request parameters for Converse and ConverseStream.
type converseParams struct {
	messages        []types.Message
	system          []types.SystemContentBlock
	inferenceConfig *types.InferenceConfiguration
	toolConfig      *types.ToolConfiguration
}

// modelDeprecatesTemperature reports whether the given Bedrock model rejects the
// temperature inference parameter. Newer Claude models (Opus 4.8 and later) treat
// temperature as deprecated and return a ValidationException if it is supplied:
//
//	ValidationException: The model returned the following errors:
//	temperature is deprecated for this model.
//
// The match is intentionally loose: Bedrock model IDs and inference-profile ARNs
// embed the model name (e.g. "us.anthropic.claude-opus-4-8-20260514-v1:0"), so a
// substring check covers both bare IDs and region-prefixed inference profiles.
func modelDeprecatesTemperature(model string) bool {
	m := strings.ToLower(model)
	return strings.Contains(m, "claude-opus-4-8")
}

func buildConverseParams(messages []Message, tools []ToolDefinition, model string, options map[string]any) converseParams {
	bedrockMessages, systemPrompts := convertMessages(messages)

	var inferenceConfig *types.InferenceConfiguration

	if maxTokens, ok := common.AsInt(options["max_tokens"]); ok && maxTokens > 0 {
		if inferenceConfig == nil {
			inferenceConfig = &types.InferenceConfiguration{}
		}
		if maxTokens > math.MaxInt32 {
			maxTokens = math.MaxInt32
		}
		inferenceConfig.MaxTokens = aws.Int32(int32(maxTokens))
	}

	if temp, ok := common.AsFloat(options["temperature"]); ok {
		if modelDeprecatesTemperature(model) {
			log.Printf("bedrock: temperature dropped because model %q no longer supports it", model)
		} else {
			if inferenceConfig == nil {
				inferenceConfig = &types.InferenceConfiguration{}
			}
			inferenceConfig.Temperature = aws.Float32(float32(temp))
		}
	}

	var toolConfig *types.ToolConfiguration
	if len(tools) > 0 {
		tc := convertTools(tools)
		if len(tc.Tools) > 0 {
			toolConfig = tc
		}
	}

	return converseParams{
		messages:        bedrockMessages,
		system:          systemPrompts,
		inferenceConfig: inferenceConfig,
		toolConfig:      toolConfig,
	}
}

// Chat sends messages to AWS Bedrock using the Converse API.
func (p *Provider) Chat(
	ctx context.Context,
	messages []Message,
	tools []ToolDefinition,
	model string,
	options map[string]any,
) (*LLMResponse, error) {
	effectiveTimeout := p.requestTimeout
	if effectiveTimeout <= 0 {
		effectiveTimeout = common.DefaultRequestTimeout
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, effectiveTimeout)
		defer cancel()
	}

	params := buildConverseParams(messages, tools, model, options)
	input := &bedrockruntime.ConverseInput{
		ModelId:         aws.String(model),
		Messages:        params.messages,
		InferenceConfig: params.inferenceConfig,
		ToolConfig:      params.toolConfig,
	}
	if len(params.system) > 0 {
		input.System = params.system
	}

	output, err := p.client.Converse(ctx, input)
	if err != nil {
		if isSSOTokenError(err) {
			return nil, fmt.Errorf(
				"bedrock converse: AWS credentials may have expired. If using AWS SSO, run 'aws sso login' to refresh: %w",
				err,
			)
		}
		return nil, fmt.Errorf("bedrock converse: %w", err)
	}

	return parseResponse(output)
}

// ChatStream sends messages to AWS Bedrock using the ConverseStream API.
// It streams the accumulated text so far via the onChunk callback and returns the complete response.
func (p *Provider) ChatStream(
	ctx context.Context,
	messages []Message,
	tools []ToolDefinition,
	model string,
	options map[string]any,
	onChunk func(accumulated string),
) (*LLMResponse, error) {
	if p.requestTimeout > 0 {
		if _, hasDeadline := ctx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, p.requestTimeout)
			defer cancel()
		}
	}

	params := buildConverseParams(messages, tools, model, options)
	input := &bedrockruntime.ConverseStreamInput{
		ModelId:         aws.String(model),
		Messages:        params.messages,
		InferenceConfig: params.inferenceConfig,
		ToolConfig:      params.toolConfig,
	}
	if len(params.system) > 0 {
		input.System = params.system
	}

	output, err := p.client.ConverseStream(ctx, input)
	if err != nil {
		if isSSOTokenError(err) {
			return nil, fmt.Errorf(
				"bedrock conversestream: AWS credentials may have expired. If using AWS SSO, run 'aws sso login' to refresh: %w",
				err,
			)
		}
		return nil, fmt.Errorf("bedrock conversestream: %w", err)
	}

	return parseStreamResponse(ctx, output.GetStream(), onChunk)
}

// converseStreamReader abstracts the Bedrock event stream so parseStreamResponse
// can be unit-tested with a mock event source.
type converseStreamReader interface {
	Events() <-chan types.ConverseStreamOutput
	Err() error
	Close() error
}
