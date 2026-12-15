package seahorse

import (
	"context"
	"sort"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tokenizer"
)

// compactCondensed compresses multiple summaries into one higher-level summary.
func (e *CompactionEngine) compactCondensed(ctx context.Context, convID int64) (*string, error) {
	// Try ordinal-aware selection first (respects consecutive ordering)
	var candidates []Summary

	depths, err := e.store.GetDistinctDepthsInContext(ctx, convID, 0)
	if err != nil {
		return nil, err
	}
	for _, depth := range depths {
		var chunkAtDepth []Summary
		var err2 error
		chunkAtDepth, err2 = e.selectOldestChunkAtDepth(ctx, convID, depth)
		if err2 != nil {
			continue
		}
		if len(chunkAtDepth) > 0 {
			candidates = chunkAtDepth
			break
		}
	}

	// Fallback to depth-grouping selection
	if len(candidates) == 0 {
		candidates, err = e.selectShallowestCondensationCandidate(ctx, convID, false)
		if err != nil {
			return nil, err
		}
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	// Generate condensed summary
	content, err := e.generateCondensedSummary(ctx, candidates)
	if err != nil {
		return nil, err
	}

	// Merge metadata
	maxDepth := 0
	descendantCount := 0
	descendantTokenCount := 0
	sourceMessageTokens := 0
	var earliestAt, latestAt *time.Time

	parentIDs := make([]string, len(candidates))
	for i, c := range candidates {
		parentIDs[i] = c.SummaryID
		if c.Depth > maxDepth {
			maxDepth = c.Depth
		}
		descendantCount += c.DescendantCount + 1
		descendantTokenCount += c.TokenCount + c.DescendantTokenCount
		sourceMessageTokens += c.SourceMessageTokenCount
		if c.EarliestAt != nil {
			if earliestAt == nil || c.EarliestAt.Before(*earliestAt) {
				earliestAt = c.EarliestAt
			}
		}
		if c.LatestAt != nil {
			if latestAt == nil || c.LatestAt.After(*latestAt) {
				latestAt = c.LatestAt
			}
		}
	}

	tokenCount := tokenizer.EstimateMessageTokens(providers.Message{Content: content})

	summary, err := e.store.CreateSummary(ctx, CreateSummaryInput{
		ConversationID:       convID,
		Kind:                 SummaryKindCondensed,
		Depth:                maxDepth + 1,
		Content:              content,
		TokenCount:           tokenCount,
		EarliestAt:           earliestAt,
		LatestAt:             latestAt,
		DescendantCount:      descendantCount,
		DescendantTokenCount: descendantTokenCount,
		SourceMessageTokens:  sourceMessageTokens,
		ParentIDs:            parentIDs,
	})
	if err != nil {
		return nil, err
	}

	// Find the ordinal range for the candidate summaries in context
	items, err := e.store.GetContextItems(ctx, convID)
	if err != nil {
		return nil, err
	}

	candidateSet := make(map[string]bool)
	for _, c := range candidates {
		candidateSet[c.SummaryID] = true
	}

	startOrd := -1
	endOrd := -1
	hasNonCandidate := false
	for _, item := range items {
		if item.ItemType == "summary" && candidateSet[item.SummaryID] {
			if startOrd == -1 {
				startOrd, endOrd = item.Ordinal, item.Ordinal
			} else {
				// Check for non-candidate items between endOrd and current ordinal
				for _, it := range items {
					if it.Ordinal > endOrd && it.Ordinal <= item.Ordinal {
						if it.ItemType != "summary" || !candidateSet[it.SummaryID] {
							hasNonCandidate = true
							break
						}
					}
				}
				if hasNonCandidate {
					break
				}
				if item.Ordinal < startOrd {
					startOrd = item.Ordinal
				}
				if item.Ordinal > endOrd {
					endOrd = item.Ordinal
				}
			}
		}
	}

	if startOrd == -1 || endOrd == -1 {
		return nil, nil
	}

	// Collect candidate summary IDs
	candidateIDs := make([]string, 0, len(candidates))
	for _, c := range candidates {
		candidateIDs = append(candidateIDs, c.SummaryID)
	}

	if hasNonCandidate {
		// Use safe per-item deletion to avoid deleting non-candidate items
		if err := e.store.ReplaceContextItemsWithSummary(ctx, convID, candidateIDs, summary.SummaryID); err != nil {
			return nil, err
		}
	} else {
		// Candidates are consecutive, use efficient range deletion
		if err := e.store.ReplaceContextRangeWithSummary(ctx, convID, startOrd, endOrd, summary.SummaryID); err != nil {
			return nil, err
		}
	}

	return &summary.SummaryID, nil
}

// selectShallowestCondensationCandidate finds the shallowest consecutive summary group.
func (e *CompactionEngine) selectShallowestCondensationCandidate(
	ctx context.Context, convID int64, forced bool,
) ([]Summary, error) {
	items, err := e.store.GetContextItems(ctx, convID)
	if err != nil {
		return nil, err
	}

	// Group by depth, find consecutive runs
	tailStartIdx := len(items) - FreshTailCount
	if tailStartIdx < 0 {
		tailStartIdx = 0
	}

	minFanout := CondensedMinFanout
	if forced {
		minFanout = CondensedMinFanoutHard
	}

	// Track depth groups
	depthGroups := make(map[int][]ContextItem)
	for i := 0; i < tailStartIdx; i++ {
		item := items[i]
		if item.ItemType != "summary" {
			continue
		}
		sum, err := e.store.GetSummary(ctx, item.SummaryID)
		if err != nil {
			continue
		}
		depthGroups[sum.Depth] = append(depthGroups[sum.Depth], item)
	}

	// Find shallowest depth with enough candidates
	// Collect all depths and sort to handle non-consecutive depths
	var depths []int
	for depth := range depthGroups {
		depths = append(depths, depth)
	}
	sort.Ints(depths)

	for _, depth := range depths {
		group := depthGroups[depth]
		if len(group) >= minFanout {
			// Load summaries
			var result []Summary
			for _, item := range group[:minFanout] {
				sum, err := e.store.GetSummary(ctx, item.SummaryID)
				if err != nil {
					continue
				}
				result = append(result, *sum)
			}
			return result, nil
		}
	}

	return nil, nil
}

// selectOldestChunkAtDepth scans context_items from oldest ordinal, collecting consecutive
// summaries at the given depth. Stops at non-summary items, different depth, fresh tail, or
// token overflow. Returns contiguous chunk of summaries.
func (e *CompactionEngine) selectOldestChunkAtDepth(
	ctx context.Context, convID int64, targetDepth int,
) ([]Summary, error) {
	items, err := e.store.GetContextItems(ctx, convID)
	if err != nil {
		return nil, err
	}

	tailStartIdx := len(items) - FreshTailCount
	if tailStartIdx < 0 {
		tailStartIdx = 0
	}

	var chunk []Summary
	accumTokens := 0

	for i := 0; i < tailStartIdx; i++ {
		item := items[i]
		if item.ItemType != "summary" {
			// Non-summary breaks the chunk
			break
		}
		sum, err := e.store.GetSummary(ctx, item.SummaryID)
		if err != nil {
			break
		}
		if sum.Depth != targetDepth {
			// Different depth breaks the chunk
			break
		}
		if accumTokens+sum.TokenCount > LeafChunkTokens {
			// Token overflow stops collection
			break
		}
		chunk = append(chunk, *sum)
		accumTokens += sum.TokenCount
	}

	// Min tokens check: spec line 808
	// chunk tokens must be >= max(CondensedTargetTokens, LeafChunkTokens × 0.1) = 2000
	minTokens := CondensedTargetTokens // 2000
	if accumTokens < minTokens {
		return nil, nil
	}

	return chunk, nil
}

// generateLeafSummary calls the LLM to generate a leaf summary with 3-level escalation.
// Level 1: normal LLM prompt. Level 2: aggressive prompt. Level 3: deterministic truncation.
func (e *CompactionEngine) generateLeafSummary(
	ctx context.Context,
	messages []Message,
	previousSummary string,
) (string, error) {
	if e.complete == nil {
		return truncateSummary(messages), nil
	}

	sourceText := formatMessagesForSummary(messages)
	inputTokens := sumMessageTokens(messages)
	targetTokens := minInt(LeafTargetTokens, int(float64(inputTokens)*0.35))

	// Level 1: normal prompt
	prompt := buildLeafSummaryPrompt(sourceText, previousSummary, targetTokens)
	content, err := e.complete(ctx, prompt, CompleteOptions{
		MaxTokens:   LeafTargetTokens * 2,
		Temperature: 0.3,
	})
	if err != nil {
		return "", err
	}
	if content == "" {
		// Retry with temperature=0
		content, err = e.complete(ctx, prompt, CompleteOptions{
			MaxTokens:   LeafTargetTokens * 2,
			Temperature: 0,
		})
		if err != nil {
			return "", err
		}
	}

	// Level 1 only succeeds if it actually reaches the requested target size.
	if content != "" && tokenizer.EstimateMessageTokens(providers.Message{Content: content}) <= targetTokens {
		return content, nil
	}

	// Level 2: aggressive prompt
	aggressiveTarget := minInt(640, int(float64(inputTokens)*0.20))
	aggressivePrompt := buildAggressiveLeafSummaryPrompt(sourceText, previousSummary, aggressiveTarget)
	content, err = e.complete(ctx, aggressivePrompt, CompleteOptions{
		MaxTokens:   aggressiveTarget * 2,
		Temperature: 0.3,
	})
	if err != nil {
		return "", err
	}
	if content == "" {
		// Retry with temperature=0
		content, err = e.complete(ctx, aggressivePrompt, CompleteOptions{
			MaxTokens:   aggressiveTarget * 2,
			Temperature: 0,
		})
		if err != nil {
			return "", err
		}
	}
	if content != "" && tokenizer.EstimateMessageTokens(providers.Message{Content: content}) <= aggressiveTarget {
		return content, nil
	}

	// Level 3: deterministic truncation
	return truncateSummary(messages), nil
}

// generateCondensedSummary calls the LLM to generate a condensed summary with 3-level escalation.
func (e *CompactionEngine) generateCondensedSummary(ctx context.Context, summaries []Summary) (string, error) {
	if e.complete == nil {
		return truncateCondensedSummaries(summaries), nil
	}

	sourceText := formatSummariesForCondensation(summaries)
	inputTokens := sumSummaryTokens(summaries)
	targetTokens := minInt(CondensedTargetTokens, int(float64(inputTokens)*0.35))

	// Level 1: normal prompt
	prompt := buildCondensedSummaryPrompt(sourceText, targetTokens)
	content, err := e.complete(ctx, prompt, CompleteOptions{
		MaxTokens:   CondensedTargetTokens * 2,
		Temperature: 0.3,
	})
	if err != nil {
		return "", err
	}
	if content == "" {
		content, err = e.complete(ctx, prompt, CompleteOptions{
			MaxTokens:   CondensedTargetTokens * 2,
			Temperature: 0,
		})
		if err != nil {
			return "", err
		}
	}
	if content != "" {
		return content, nil
	}

	// Level 2: aggressive prompt
	aggressiveTarget := minInt(640, int(float64(inputTokens)*0.20))
	aggressivePrompt := buildCondensedSummaryPrompt(sourceText, aggressiveTarget)
	content, err = e.complete(ctx, aggressivePrompt, CompleteOptions{
		MaxTokens:   aggressiveTarget * 2,
		Temperature: 0.3,
	})
	if err != nil {
		return "", err
	}
	if content != "" {
		return content, nil
	}

	// Level 3: deterministic fallback
	return truncateCondensedSummaries(summaries), nil
}

// runCondensedLoop runs condensed compaction in a loop until:
// a) context tokens <= threshold (success), OR
// b) No candidate found (nothing to condense), OR
// c) tokensAfter >= tokensBefore (no progress this iteration), OR
// d) tokensAfter >= previousTokens (no improvement over last iteration)
func (e *CompactionEngine) runCondensedLoop(ctx context.Context, convID int64) {
	var prevTokens int
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		tokensBefore, err := e.store.GetContextTokenCount(ctx, convID)
		if err != nil {
			logger.ErrorCF("seahorse", "condensed: get tokens", map[string]any{"error": err.Error()})
			return
		}

		condensedID, err := e.compactCondensed(ctx, convID)
		if err != nil {
			logger.ErrorCF("seahorse", "condensed: compact", map[string]any{"error": err.Error()})
			return
		}
		if condensedID == nil {
			// No candidate found
			logger.DebugCF("seahorse", "condensed: no candidate", map[string]any{"conv_id": convID})
			return
		}

		tokensAfter, _ := e.store.GetContextTokenCount(ctx, convID)

		if tokensAfter >= tokensBefore {
			// No progress this iteration
			logger.DebugCF(
				"seahorse",
				"condensed: no progress",
				map[string]any{"conv_id": convID, "tokens_before": tokensBefore, "tokens_after": tokensAfter},
			)
			return
		}
		if tokensAfter >= prevTokens && prevTokens > 0 {
			// No improvement over last iteration
			logger.DebugCF(
				"seahorse",
				"condensed: no improvement",
				map[string]any{"conv_id": convID, "tokens": tokensAfter},
			)
			return
		}

		prevTokens = tokensAfter
	}
}

// Helper functions
