//go:build bedrock

package bedrock

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
)

// parseStreamResponse processes the ConverseStream event stream and accumulates the response.
func parseStreamResponse(
	ctx context.Context,
	stream converseStreamReader,
	onChunk func(accumulated string),
) (resp *LLMResponse, err error) {
	if stream == nil {
		return nil, fmt.Errorf("bedrock conversestream: nil event stream")
	}
	defer func() {
		if closeErr := stream.Close(); closeErr != nil {
			if err == nil {
				err = fmt.Errorf("bedrock conversestream: close event stream: %w", closeErr)
			} else {
				log.Printf("bedrock conversestream: close event stream: %v", closeErr)
			}
		}
	}()

	var textContent strings.Builder
	finishReason := "stop"
	var usage *UsageInfo
	toolCalls := make([]ToolCall, 0)

	// Track active tool use blocks by index
	type toolAccum struct {
		id       string
		name     string
		argsJSON strings.Builder
	}
	activeTools := map[int]*toolAccum{}

	events := stream.Events()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case event, ok := <-events:
			if !ok {
				// Stream closed
				goto done
			}

			switch e := event.(type) {
			case *types.ConverseStreamOutputMemberContentBlockStart:
				// New content block starting
				if toolUse, ok := e.Value.Start.(*types.ContentBlockStartMemberToolUse); ok {
					activeTools[int(aws.ToInt32(e.Value.ContentBlockIndex))] = &toolAccum{
						id:   aws.ToString(toolUse.Value.ToolUseId),
						name: aws.ToString(toolUse.Value.Name),
					}
				}

			case *types.ConverseStreamOutputMemberContentBlockDelta:
				// Content delta
				switch delta := e.Value.Delta.(type) {
				case *types.ContentBlockDeltaMemberText:
					textContent.WriteString(delta.Value)
					if onChunk != nil {
						onChunk(textContent.String())
					}
				case *types.ContentBlockDeltaMemberToolUse:
					idx := int(aws.ToInt32(e.Value.ContentBlockIndex))
					if tool, exists := activeTools[idx]; exists {
						tool.argsJSON.WriteString(aws.ToString(delta.Value.Input))
					}
				}

			case *types.ConverseStreamOutputMemberContentBlockStop:
				// Content block finished - finalize tool if it was a tool use
				idx := int(aws.ToInt32(e.Value.ContentBlockIndex))
				if tool, exists := activeTools[idx]; exists {
					args := make(map[string]any)
					argsStr := tool.argsJSON.String()
					if argsStr != "" {
						if err := json.Unmarshal([]byte(argsStr), &args); err != nil {
							log.Printf("bedrock: stream: failed to parse tool arguments for %q: %v", tool.name, err)
							args = map[string]any{"raw": argsStr}
						}
					}
					funcArgs := argsStr
					if argsJSON, marshalErr := json.Marshal(args); marshalErr == nil {
						funcArgs = string(argsJSON)
					}
					toolCalls = append(toolCalls, ToolCall{
						ID:        tool.id,
						Name:      tool.name,
						Arguments: args,
						Function: &FunctionCall{
							Name:      tool.name,
							Arguments: funcArgs,
						},
					})
					delete(activeTools, idx)
				}

			case *types.ConverseStreamOutputMemberMessageStop:
				// Message complete
				switch e.Value.StopReason {
				case types.StopReasonToolUse:
					finishReason = "tool_calls"
				case types.StopReasonMaxTokens:
					finishReason = "length"
				case types.StopReasonEndTurn:
					finishReason = "stop"
				case types.StopReasonStopSequence:
					finishReason = "stop"
				case types.StopReasonContentFiltered:
					finishReason = "content_filter"
				default:
					finishReason = "stop"
				}

			case *types.ConverseStreamOutputMemberMetadata:
				// Usage metadata
				if e.Value.Usage != nil {
					usage = &UsageInfo{
						PromptTokens:     int(aws.ToInt32(e.Value.Usage.InputTokens)),
						CompletionTokens: int(aws.ToInt32(e.Value.Usage.OutputTokens)),
						TotalTokens: int(
							aws.ToInt32(e.Value.Usage.InputTokens),
						) + int(
							aws.ToInt32(e.Value.Usage.OutputTokens),
						),
					}
				}
			}
		}
	}

done:
	if err := stream.Err(); err != nil {
		return nil, fmt.Errorf("bedrock conversestream: %w", err)
	}

	return &LLMResponse{
		Content:      textContent.String(),
		ToolCalls:    toolCalls,
		FinishReason: finishReason,
		Usage:        usage,
	}, nil
}

// GetDefaultModel returns an empty string as Bedrock models are user-configured.
func (p *Provider) GetDefaultModel() string {
	return ""
}

// Region returns the AWS region configured for this Provider.
func (p *Provider) Region() string {
	return p.region
}
