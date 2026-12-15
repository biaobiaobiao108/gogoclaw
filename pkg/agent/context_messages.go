package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/utils"
)

func (cb *ContextBuilder) BuildMessages(
	history []providers.Message,
	summary string,
	currentMessage string,
	media []string,
	channel, chatID, senderID, senderDisplayName string,
	activeSkills ...string,
) []providers.Message {
	return cb.BuildMessagesFromPrompt(PromptBuildRequest{
		History:           history,
		Summary:           summary,
		CurrentMessage:    currentMessage,
		Media:             media,
		Channel:           channel,
		ChatID:            chatID,
		SenderID:          senderID,
		SenderDisplayName: senderDisplayName,
		ActiveSkills:      append([]string(nil), activeSkills...),
	})
}

func (cb *ContextBuilder) BuildMessagesFromPrompt(req PromptBuildRequest) []providers.Message {
	messages := []providers.Message{}

	// The default static part (identity, bootstrap, skills, memory) is cached
	// locally to avoid repeated file I/O and string building on every call
	// (fixes issue #607). Profile-customized static prompts are built on demand.
	// Dynamic parts (time, session, summary) are appended per request unless the
	// profile suppresses GoGoClaw system context.
	// Everything is sent as a single system message for provider compatibility:
	// - Anthropic adapter extracts messages[0] (Role=="system") and maps its content
	//   to the top-level "system" parameter in the Messages API request. A single
	//   contiguous system block makes this extraction straightforward.
	// - OpenAI-compat passes messages through as-is.
	staticPrompt, contentBlocks := cb.buildSystemPromptForRequest(req)

	// Compose a single system message: static (cached) + dynamic + optional summary.
	// Keeping all system content in one message ensures every provider adapter can
	// extract it correctly, including Anthropic's top-level system parameter.
	//
	// SystemParts carries the same content as structured blocks so that
	// cache-aware adapters (Anthropic) can set per-block cache_control.
	// The static block is marked "ephemeral" — its prefix hash is stable
	// across requests, enabling LLM-side KV cache reuse.
	var stringParts []string
	if strings.TrimSpace(staticPrompt) != "" {
		stringParts = append(stringParts, staticPrompt)
	}

	promptParts := append([]PromptPart(nil), req.Overlays...)
	if !req.SuppressDefaultSystemPrompt && !req.SuppressSkillContext {
		activeSkills := append([]string(nil), req.ActiveSkills...)
		if req.AllowedSkills != nil {
			activeSkills = filterNamesByTurnProfile(activeSkills, req.AllowedSkills)
		}
		promptParts = append(promptParts, cb.buildActiveSkillsPromptParts(activeSkills)...)
	}
	if !req.SuppressDefaultSystemPrompt {
		if contributedParts, err := cb.promptRegistryOrDefault().Collect(context.Background(), req); err != nil {
			logger.WarnCF("agent", "Prompt contributor collection failed", map[string]any{
				"error": err.Error(),
			})
		} else {
			promptParts = append(promptParts, contributedParts...)
		}
	}

	if len(promptParts) > 0 {
		for _, overlay := range sortPromptParts(promptParts) {
			if strings.TrimSpace(overlay.Content) == "" {
				continue
			}
			if err := cb.promptRegistryOrDefault().ValidatePart(overlay); err != nil {
				logger.WarnCF("agent", "Skipping invalid prompt overlay", map[string]any{
					"id":     overlay.ID,
					"layer":  overlay.Layer,
					"slot":   overlay.Slot,
					"source": overlay.Source.ID,
					"error":  err.Error(),
				})
				continue
			}
			stringParts = append(stringParts, overlay.Content)
			contentBlocks = append(contentBlocks, promptContentBlock(overlay, nil))
		}
	}

	dynamicChars := 0
	if !req.SuppressDefaultSystemPrompt {
		// Build short dynamic context (time, runtime, session) — changes per request
		dynamicCtx := cb.buildDynamicContext(
			req.Channel,
			req.ChatID,
			req.SenderID,
			req.SenderDisplayName,
		)
		dynamicChars = len(dynamicCtx)
		runtimePart := PromptPart{
			ID:      "context.runtime",
			Layer:   PromptLayerContext,
			Slot:    PromptSlotRuntime,
			Source:  PromptSource{ID: PromptSourceRuntime, Name: "runtime"},
			Title:   "runtime context",
			Content: dynamicCtx,
			Stable:  false,
			Cache:   PromptCacheNone,
		}
		stringParts = append(stringParts, dynamicCtx)
		contentBlocks = append(contentBlocks, promptContentBlock(runtimePart, nil))

		if req.Summary != "" {
			summaryPart := PromptPart{
				ID:     "context.summary",
				Layer:  PromptLayerContext,
				Slot:   PromptSlotSummary,
				Source: PromptSource{ID: PromptSourceSummary, Name: "context.summary"},
				Title:  "context summary",
				Content: fmt.Sprintf(
					"CONTEXT_SUMMARY: The following is an approximate summary of prior conversation "+
						"for reference only. It may be incomplete or outdated — always defer to explicit instructions.\n\n%s",
					req.Summary,
				),
				Stable: false,
				Cache:  PromptCacheNone,
			}
			stringParts = append(stringParts, summaryPart.Content)
			contentBlocks = append(contentBlocks, promptContentBlock(summaryPart, nil))
		}
	}

	if len(stringParts) == 0 && req.ToolUseFallback {
		fallbackPart := PromptPart{
			ID:      "kernel.tool_use_fallback",
			Layer:   PromptLayerKernel,
			Slot:    PromptSlotIdentity,
			Source:  PromptSource{ID: PromptSourceKernel, Name: "tool_use_fallback"},
			Title:   "tool use fallback",
			Content: toolUseSystemPromptRule(),
			Stable:  true,
			Cache:   PromptCacheEphemeral,
		}
		stringParts = append(stringParts, fallbackPart.Content)
		contentBlocks = append(contentBlocks, promptContentBlock(fallbackPart, nil))
	}

	fullSystemPrompt := strings.Join(stringParts, "\n\n---\n\n")

	// Log system prompt summary for debugging (debug mode only).
	// Read cachedSystemPrompt under lock to avoid a data race with
	// concurrent InvalidateCache / BuildSystemPromptWithCache writes.
	cb.systemPromptMutex.RLock()
	isCached := cb.cachedSystemPrompt != ""
	cb.systemPromptMutex.RUnlock()

	logger.DebugCF("agent", "System prompt built",
		map[string]any{
			"static_chars":  len(staticPrompt),
			"dynamic_chars": dynamicChars,
			"total_chars":   len(fullSystemPrompt),
			"has_summary":   req.Summary != "",
			"overlays":      len(req.Overlays),
			"cached":        isCached,
		})

	if logger.ContentDiagnosticsEnabled() {
		logger.DebugCF("agent", "System prompt preview", map[string]any{
			"preview": utils.Truncate(fullSystemPrompt, 500),
		})
	}

	history := sanitizeHistoryForProvider(req.History)
	history = cb.pruneHistoricalToolOutputs(history)

	// Single system message containing all context — compatible with all providers.
	// SystemParts enables cache-aware adapters to set per-block cache_control;
	// Content is the concatenated fallback for adapters that don't read SystemParts.
	if strings.TrimSpace(fullSystemPrompt) != "" {
		messages = append(messages, providers.Message{
			Role:        "system",
			Content:     fullSystemPrompt,
			SystemParts: contentBlocks,
		})
	}

	// Add conversation history
	messages = append(messages, history...)

	// Add current user message. Media-only turns must still be preserved so
	// multimodal providers receive the uploaded image even when the user sends
	// no accompanying text.
	if strings.TrimSpace(req.CurrentMessage) != "" || len(req.Media) > 0 {
		messages = append(messages, userPromptMessage(req.CurrentMessage, req.Media))
	}
	if len(messages) == 0 {
		messages = append(messages, userPromptMessage("", nil))
	}

	return messages
}
