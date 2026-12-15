package httpapi

import (
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/common"
)

func (p *GeminiProvider) buildRequestBody(
	messages []Message,
	tools []ToolDefinition,
	model string,
	options map[string]any,
) map[string]any {
	contents := make([]geminiContent, 0, len(messages))
	toolCallNames := make(map[string]string)
	systemPrompts := make([]string, 0, 1)

	for _, msg := range messages {
		switch msg.Role {
		case "system":
			if strings.TrimSpace(msg.Content) != "" {
				systemPrompts = append(systemPrompts, msg.Content)
			}

		case "user":
			if msg.ToolCallID != "" {
				toolName := common.ResolveToolResponseName(msg.ToolCallID, toolCallNames)
				contents = append(contents, geminiContent{
					Role: "user",
					Parts: []geminiPart{{
						FunctionResponse: buildGeminiFunctionResponse(toolName, msg.ToolCallID, msg.Content, msg.Media),
					}},
				})
				continue
			}

			parts := make([]geminiPart, 0, 1+len(msg.Media))
			if strings.TrimSpace(msg.Content) != "" {
				parts = append(parts, geminiPart{Text: msg.Content})
			}
			parts = append(parts, buildInlineMediaParts(msg.Media)...)
			if len(parts) > 0 {
				contents = append(contents, geminiContent{Role: "user", Parts: parts})
			}

		case "assistant":
			content := geminiContent{Role: "model"}
			if strings.TrimSpace(msg.Content) != "" {
				content.Parts = append(content.Parts, geminiPart{Text: msg.Content})
			}
			for _, tc := range msg.ToolCalls {
				toolName, toolArgs, thoughtSignature := common.NormalizeStoredToolCall(tc)
				if toolName == "" {
					continue
				}
				if tc.ID != "" {
					toolCallNames[tc.ID] = toolName
				}
				part := geminiPart{
					FunctionCall: &geminiFunctionCall{
						Name: toolName,
						Args: toolArgs,
						ID:   tc.ID,
					},
				}
				if thoughtSignature != "" {
					part.ThoughtSignature = thoughtSignature
					part.ThoughtSignatureSnake = thoughtSignature
				}
				content.Parts = append(content.Parts, part)
			}
			if len(content.Parts) > 0 {
				contents = append(contents, content)
			}

		case "tool":
			toolName := common.ResolveToolResponseName(msg.ToolCallID, toolCallNames)
			contents = append(contents, geminiContent{
				Role: "user",
				Parts: []geminiPart{{
					FunctionResponse: buildGeminiFunctionResponse(toolName, msg.ToolCallID, msg.Content, msg.Media),
				}},
			})
		}
	}

	body := map[string]any{
		"contents": contents,
	}
	if len(systemPrompts) > 0 {
		systemParts := make([]geminiPart, 0, len(systemPrompts))
		for _, prompt := range systemPrompts {
			systemParts = append(systemParts, geminiPart{Text: prompt})
		}
		body["systemInstruction"] = &geminiContent{Parts: systemParts}
	}

	if len(tools) > 0 {
		funcDecls := make([]geminiFunctionDeclaration, 0, len(tools))
		for _, t := range tools {
			if t.Type != "function" {
				continue
			}
			funcDecls = append(funcDecls, geminiFunctionDeclaration{
				Name:        t.Function.Name,
				Description: t.Function.Description,
				Parameters:  t.Function.Parameters,
			})
		}
		if len(funcDecls) > 0 {
			body["tools"] = []geminiTool{{FunctionDeclarations: funcDecls}}
		}
	}

	generationConfig := make(map[string]any)
	if val, ok := options["max_tokens"]; ok {
		if maxTokens, ok := val.(int); ok && maxTokens > 0 {
			generationConfig["maxOutputTokens"] = maxTokens
		} else if maxTokens, ok := val.(float64); ok && maxTokens > 0 {
			generationConfig["maxOutputTokens"] = int(maxTokens)
		}
	}
	if temp, ok := options["temperature"].(float64); ok {
		generationConfig["temperature"] = temp
	}

	if thinkingConfig := buildGeminiThinkingConfig(model, options); len(thinkingConfig) > 0 {
		generationConfig["thinkingConfig"] = thinkingConfig
	}

	if len(generationConfig) > 0 {
		body["generationConfig"] = generationConfig
	}

	for k, v := range p.extraBody {
		body[k] = v
	}

	return body
}

func normalizeGeminiModel(model string) string {
	model = strings.TrimSpace(model)
	model = strings.TrimPrefix(model, "models/")
	if strings.Contains(model, "/") {
		_, modelID := extractProtocol(model)
		if modelID != "" {
			return modelID
		}
	}
	if model == "" {
		return geminiDefaultModel
	}
	return model
}

func mapGeminiThinkingLevel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "minimal", "off":
		return "minimal"
	case "low":
		return "low"
	case "medium":
		return "medium"
	case "high", "xhigh", "adaptive":
		return "high"
	default:
		return ""
	}
}

func buildGeminiThinkingConfig(model string, options map[string]any) map[string]any {
	if !geminiModelSupportsThinkingConfig(model) {
		return nil
	}

	config := map[string]any{}
	rawLevel, _ := options["thinking_level"].(string)
	rawLevel = strings.ToLower(strings.TrimSpace(rawLevel))
	if rawLevel == "" {
		// Align with agent-level default: unset means ThinkingOff.
		rawLevel = "off"
	}

	includeThoughts := rawLevel != "off" && rawLevel != "minimal"
	config["includeThoughts"] = includeThoughts

	if isGemini25Model(model) {
		if isGemini25ProModel(model) && (rawLevel == "off" || rawLevel == "minimal") {
			// Gemini 2.5 Pro cannot disable thinking; keep model-default thinking.
			return config
		}
		if budget, ok := mapGeminiThinkingBudget(rawLevel); ok {
			config["thinkingBudget"] = budget
		}
		return config
	}

	if isGemini3ProModel(model) && (rawLevel == "off" || rawLevel == "minimal") {
		// Gemini 3.x Pro does not support minimal thinking level.
		return config
	}

	if thinkingLevel := mapGeminiThinkingLevel(rawLevel); thinkingLevel != "" {
		config["thinkingLevel"] = thinkingLevel
	}
	return config
}

func geminiModelSupportsThinkingConfig(model string) bool {
	lowerModel := strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(lowerModel, "gemini-3") || isGemini25Model(lowerModel)
}

func isGemini25Model(model string) bool {
	lowerModel := strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(lowerModel, "gemini-2.5") || strings.Contains(lowerModel, "gemini-25")
}

func isGemini25ProModel(model string) bool {
	lowerModel := strings.ToLower(strings.TrimSpace(model))
	return isGemini25Model(lowerModel) && strings.Contains(lowerModel, "pro")
}

func isGemini3ProModel(model string) bool {
	lowerModel := strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(lowerModel, "gemini-3") && strings.Contains(lowerModel, "pro")
}

func mapGeminiThinkingBudget(level string) (int, bool) {
	level = strings.ToLower(strings.TrimSpace(level))
	if level == "" {
		return 0, false
	}

	switch level {
	case "adaptive":
		return -1, true
	case "minimal":
		return 0, true
	case "off":
		return 0, true
	case "low":
		return 1024, true
	case "medium":
		return 4096, true
	case "high":
		return 8192, true
	case "xhigh":
		return 16384, true
	default:
		return 0, false
	}
}
