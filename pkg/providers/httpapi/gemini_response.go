package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

func parseGeminiResponse(resp *geminiGenerateContentResponse) *LLMResponse {
	contentParts := make([]string, 0)
	reasoningParts := make([]string, 0)
	toolCalls := make([]ToolCall, 0)
	finishReason := ""

	for _, candidate := range resp.Candidates {
		for _, part := range candidate.Content.Parts {
			if part.Text != "" {
				if part.Thought {
					reasoningParts = append(reasoningParts, part.Text)
				} else {
					contentParts = append(contentParts, part.Text)
				}
			}
			if part.FunctionCall != nil {
				toolCalls = append(toolCalls, buildGeminiToolCall(part))
			}
		}
		if candidate.FinishReason != "" {
			finishReason = candidate.FinishReason
		}
	}

	var usage *UsageInfo
	if resp.UsageMetadata.TotalTokenCount > 0 {
		usage = &UsageInfo{
			PromptTokens:     resp.UsageMetadata.PromptTokenCount,
			CompletionTokens: resp.UsageMetadata.CandidatesTokenCount,
			TotalTokens:      resp.UsageMetadata.TotalTokenCount,
		}
	}

	return &LLMResponse{
		Content:          strings.Join(contentParts, ""),
		ReasoningContent: strings.Join(reasoningParts, ""),
		ToolCalls:        toolCalls,
		FinishReason:     normalizeGeminiFinishReason(finishReason, len(toolCalls)),
		Usage:            usage,
	}
}

func parseGeminiStreamResponse(
	ctx context.Context,
	reader io.Reader,
	onChunk func(StreamChunk),
) (*LLMResponse, error) {
	var contentBuilder strings.Builder
	var reasoningBuilder strings.Builder
	var finishReason string
	var usage *UsageInfo

	toolCallsByID := make(map[string]ToolCall)
	toolCallOrder := make([]string, 0)
	fallbackIndex := 0

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 1024*1024), 10*1024*1024)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data: "))
		if data == "" {
			continue
		}
		if data == "[DONE]" {
			break
		}

		var chunk geminiGenerateContentResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return nil, fmt.Errorf("invalid gemini stream chunk: %w", err)
		}

		for _, candidate := range chunk.Candidates {
			for _, part := range candidate.Content.Parts {
				if part.Text != "" {
					if part.Thought {
						reasoningBuilder.WriteString(part.Text)
						if onChunk != nil {
							onChunk(StreamChunk{ReasoningContent: reasoningBuilder.String()})
						}
					} else {
						contentBuilder.WriteString(part.Text)
						if onChunk != nil {
							onChunk(StreamChunk{Content: contentBuilder.String()})
						}
					}
				}
				if part.FunctionCall != nil {
					tc := buildGeminiToolCall(part)
					if strings.TrimSpace(tc.Name) == "" {
						continue
					}

					key := strings.TrimSpace(part.FunctionCall.ID)
					if key == "" {
						if len(toolCallOrder) > 0 {
							lastKey := toolCallOrder[len(toolCallOrder)-1]
							if lastTC, exists := toolCallsByID[lastKey]; exists && lastTC.Name == tc.Name {
								key = lastKey
							}
						}
						if key == "" {
							fallbackIndex++
							key = fmt.Sprintf("%s#%d", tc.Name, fallbackIndex)
						}
					}

					tc.ID = key
					if _, exists := toolCallsByID[key]; !exists {
						toolCallOrder = append(toolCallOrder, key)
					}
					toolCallsByID[key] = tc
				}
			}
			if candidate.FinishReason != "" {
				finishReason = candidate.FinishReason
			}
		}

		if chunk.UsageMetadata.TotalTokenCount > 0 {
			usage = &UsageInfo{
				PromptTokens:     chunk.UsageMetadata.PromptTokenCount,
				CompletionTokens: chunk.UsageMetadata.CandidatesTokenCount,
				TotalTokens:      chunk.UsageMetadata.TotalTokenCount,
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("streaming read error: %w", err)
	}

	toolCalls := make([]ToolCall, 0, len(toolCallOrder))
	for _, key := range toolCallOrder {
		toolCalls = append(toolCalls, toolCallsByID[key])
	}

	return &LLMResponse{
		Content:          contentBuilder.String(),
		ReasoningContent: reasoningBuilder.String(),
		ToolCalls:        toolCalls,
		FinishReason:     normalizeGeminiFinishReason(finishReason, len(toolCalls)),
		Usage:            usage,
	}, nil
}

func normalizeGeminiFinishReason(reason string, toolCalls int) string {
	switch strings.ToUpper(strings.TrimSpace(reason)) {
	case "MAX_TOKENS":
		return "length"
	case "", "STOP", "FINISH_REASON_UNSPECIFIED":
		if toolCalls > 0 {
			return "tool_calls"
		}
		return "stop"
	default:
		return strings.ToLower(strings.TrimSpace(reason))
	}
}

func buildGeminiToolCall(part geminiPart) ToolCall {
	if part.FunctionCall == nil {
		return ToolCall{}
	}

	args := part.FunctionCall.Args
	if args == nil {
		args = make(map[string]any)
	}
	argsJSON, _ := json.Marshal(args)
	thoughtSignature := extractPartThoughtSignature(part.ThoughtSignature, part.ThoughtSignatureSnake)

	toolCall := ToolCall{
		ID:               part.FunctionCall.ID,
		Name:             part.FunctionCall.Name,
		Arguments:        args,
		ThoughtSignature: thoughtSignature,
		Function: &FunctionCall{
			Name:             part.FunctionCall.Name,
			Arguments:        string(argsJSON),
			ThoughtSignature: thoughtSignature,
		},
	}

	if thoughtSignature != "" {
		toolCall.ExtraContent = &ExtraContent{
			Google: &GoogleExtra{ThoughtSignature: thoughtSignature},
		}
	}
	if strings.TrimSpace(toolCall.ID) == "" {
		toolCall.ID = fmt.Sprintf("call_%s_%d", toolCall.Name, time.Now().UnixNano())
	}

	return toolCall
}

func buildInlineMediaParts(media []string) []geminiPart {
	parts := make([]geminiPart, 0, len(media))
	for _, mediaURL := range media {
		mimeType, data, ok := parseBase64DataURL(mediaURL)
		if !ok {
			continue
		}
		parts = append(parts, geminiPart{
			InlineData: &geminiInlineData{
				MIMEType: mimeType,
				Data:     data,
			},
		})
	}
	return parts
}

func buildGeminiFunctionResponse(
	toolName string,
	toolCallID string,
	result string,
	media []string,
) *geminiFunctionResponse {
	response := &geminiFunctionResponse{
		ID:   toolCallID,
		Name: toolName,
		Response: map[string]any{
			"result": result,
		},
	}

	if parts := buildFunctionResponseMediaParts(media); len(parts) > 0 {
		response.Parts = parts
	}

	return response
}

func buildFunctionResponseMediaParts(media []string) []geminiFunctionResponsePart {
	parts := make([]geminiFunctionResponsePart, 0, len(media))
	for i, mediaURL := range media {
		mimeType, data, ok := parseBase64DataURL(mediaURL)
		if !ok {
			continue
		}
		parts = append(parts, geminiFunctionResponsePart{
			InlineData: &geminiInlineData{
				MIMEType:    mimeType,
				Data:        data,
				DisplayName: defaultFunctionResponseDisplayName(mimeType, i+1),
			},
		})
	}
	return parts
}

func defaultFunctionResponseDisplayName(mimeType string, index int) string {
	suffix := "bin"
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/png":
		suffix = "png"
	case "image/jpeg":
		suffix = "jpg"
	case "image/webp":
		suffix = "webp"
	case "application/pdf":
		suffix = "pdf"
	case "text/plain":
		suffix = "txt"
	}
	return fmt.Sprintf("attachment-%d.%s", index, suffix)
}

func parseBase64DataURL(mediaURL string) (mimeType string, data string, ok bool) {
	if !strings.HasPrefix(mediaURL, "data:") {
		return "", "", false
	}

	payload := strings.TrimPrefix(mediaURL, "data:")
	header, data, found := strings.Cut(payload, ",")
	if !found {
		return "", "", false
	}
	mimeType, params, _ := strings.Cut(header, ";")
	mimeType = strings.TrimSpace(mimeType)
	data = strings.TrimSpace(data)
	if mimeType == "" || data == "" {
		return "", "", false
	}
	if !strings.Contains(strings.ToLower(params), "base64") {
		return "", "", false
	}
	return mimeType, data, true
}

func cloneAnyMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
