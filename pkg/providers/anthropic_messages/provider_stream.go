package anthropicmessages

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

type anthropicMessageResponse struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	Role       string         `json:"role"`
	Content    []contentBlock `json:"content"`
	StopReason string         `json:"stop_reason"`
	Model      string         `json:"model"`
	Usage      usageInfo      `json:"usage"`
}

type contentBlock struct {
	Type     string         `json:"type"`
	Text     string         `json:"text,omitempty"`
	Thinking string         `json:"thinking,omitempty"`
	ID       string         `json:"id,omitempty"`
	Name     string         `json:"name,omitempty"`
	Input    map[string]any `json:"input,omitempty"`
}

type usageInfo struct {
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
}

type anthropicStreamEvent struct {
	Type    string `json:"type"`
	Index   int    `json:"index"`
	Message *struct {
		Usage usageInfo `json:"usage"`
	} `json:"message,omitempty"`
	ContentBlock *contentBlock `json:"content_block,omitempty"`
	Delta        *struct {
		Type        string `json:"type"`
		Text        string `json:"text,omitempty"`
		Thinking    string `json:"thinking,omitempty"`
		PartialJSON string `json:"partial_json,omitempty"`
		StopReason  string `json:"stop_reason,omitempty"`
	} `json:"delta,omitempty"`
	Usage *usageInfo `json:"usage,omitempty"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func parseStreamResponse(
	ctx context.Context,
	reader io.Reader,
	onChunk func(StreamChunk),
) (*LLMResponse, error) {
	var content strings.Builder
	var reasoning strings.Builder
	var finishReason string
	var usage usageInfo

	type toolAccum struct {
		id       string
		name     string
		argsJSON strings.Builder
	}
	tools := make(map[int]*toolAccum)

	processEvent := func(data string) error {
		if strings.TrimSpace(data) == "" {
			return nil
		}

		var event anthropicStreamEvent
		if err := json.Unmarshal([]byte(data), &event); err != nil {
			return fmt.Errorf("decoding stream event: %w", err)
		}
		if event.Error != nil {
			return fmt.Errorf("Anthropic stream error: %s", event.Error.Message)
		}
		if event.Message != nil {
			if event.Message.Usage.InputTokens > 0 {
				usage.InputTokens = event.Message.Usage.InputTokens
			}
			if event.Message.Usage.OutputTokens > 0 {
				usage.OutputTokens = event.Message.Usage.OutputTokens
			}
		}
		if event.Usage != nil {
			if event.Usage.InputTokens > 0 {
				usage.InputTokens = event.Usage.InputTokens
			}
			if event.Usage.OutputTokens > 0 {
				usage.OutputTokens = event.Usage.OutputTokens
			}
		}

		switch event.Type {
		case "content_block_start":
			if event.ContentBlock != nil && event.ContentBlock.Type == "tool_use" {
				tools[event.Index] = &toolAccum{
					id:   event.ContentBlock.ID,
					name: event.ContentBlock.Name,
				}
			}
		case "content_block_delta":
			if event.Delta == nil {
				return nil
			}
			if event.Delta.Thinking != "" {
				reasoning.WriteString(event.Delta.Thinking)
				if onChunk != nil {
					onChunk(StreamChunk{ReasoningContent: reasoning.String()})
				}
			}
			if event.Delta.Text != "" {
				content.WriteString(event.Delta.Text)
				if onChunk != nil {
					onChunk(StreamChunk{Content: content.String()})
				}
			}
			if event.Delta.PartialJSON != "" {
				acc := tools[event.Index]
				if acc == nil {
					acc = &toolAccum{}
					tools[event.Index] = acc
				}
				acc.argsJSON.WriteString(event.Delta.PartialJSON)
			}
		case "message_delta":
			if event.Delta != nil && event.Delta.StopReason != "" {
				finishReason = mapStopReason(event.Delta.StopReason)
			}
		}
		return nil
	}

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	var data strings.Builder
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := scanner.Text()
		if line == "" {
			if err := processEvent(data.String()); err != nil {
				return nil, err
			}
			data.Reset()
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		chunk := strings.TrimPrefix(line, "data:")
		chunk = strings.TrimPrefix(chunk, " ")
		if data.Len() > 0 {
			data.WriteByte('\n')
		}
		data.WriteString(chunk)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading stream: %w", err)
	}
	if data.Len() > 0 {
		if err := processEvent(data.String()); err != nil {
			return nil, err
		}
	}

	toolIndexes := make([]int, 0, len(tools))
	for index := range tools {
		toolIndexes = append(toolIndexes, index)
	}
	sort.Ints(toolIndexes)

	toolCalls := make([]ToolCall, 0, len(tools))
	for _, index := range toolIndexes {
		acc := tools[index]
		args := make(map[string]any)
		raw := acc.argsJSON.String()
		if raw != "" {
			if err := json.Unmarshal([]byte(raw), &args); err != nil {
				args = map[string]any{"raw": raw}
			}
		}
		argsJSON, _ := json.Marshal(args)
		toolCalls = append(toolCalls, ToolCall{
			ID:        acc.id,
			Name:      acc.name,
			Arguments: args,
			Function: &FunctionCall{
				Name:      acc.name,
				Arguments: string(argsJSON),
			},
		})
	}
	if finishReason == "" {
		finishReason = "stop"
	}

	return &LLMResponse{
		Content:          content.String(),
		ReasoningContent: reasoning.String(),
		Reasoning:        reasoning.String(),
		ToolCalls:        toolCalls,
		FinishReason:     finishReason,
		Usage: &UsageInfo{
			PromptTokens:     int(usage.InputTokens),
			CompletionTokens: int(usage.OutputTokens),
			TotalTokens:      int(usage.InputTokens + usage.OutputTokens),
		},
	}, nil
}

func mapStopReason(reason string) string {
	switch reason {
	case "tool_use":
		return "tool_calls"
	case "max_tokens", "model_context_window_exceeded":
		return "length"
	case "refusal":
		return "content_filter"
	case "pause_turn":
		return "pause_turn"
	default:
		return "stop"
	}
}
