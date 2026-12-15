package seahorse

import (
	"context"
	"fmt"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
)

// CompactInput controls compaction behavior.
type CompactInput struct {
	Budget *int // Token budget override
	Force  bool // Force compaction even if below threshold
}

// CompactResult describes what was compacted.
type CompactResult struct {
	SummariesCreated   []string `json:"summariesCreated"`
	TokensSaved        int      `json:"tokensSaved"`
	LeafSummaries      int      `json:"leafSummaries"`
	CondensedSummaries int      `json:"condensedSummaries"`
}

// NeedsCompaction returns true if context tokens >= ContextThreshold × contextWindow.
func (e *CompactionEngine) NeedsCompaction(ctx context.Context, convID int64, contextWindow int) (bool, error) {
	tokens, err := e.store.GetContextTokenCount(ctx, convID)
	if err != nil {
		return false, fmt.Errorf("get token count: %w", err)
	}
	threshold := int(float64(contextWindow) * ContextThreshold)
	return tokens >= threshold, nil
}

// Close cancels the shutdown context, stopping async goroutines.
func (e *CompactionEngine) Close() {
	if e.shutdownCancel != nil {
		e.shutdownCancel()
	}
}

// Compact runs leaf compaction (sync) and optionally condensed compaction.
func (e *CompactionEngine) Compact(ctx context.Context, convID int64, input CompactInput) (*CompactResult, error) {
	result := &CompactResult{}

	// Phase 1: leaf compaction (synchronous, every turn)
	summaryID, err := e.compactLeaf(ctx, convID)
	if err != nil {
		return nil, fmt.Errorf("compact leaf: %w", err)
	}
	if summaryID != nil {
		result.SummariesCreated = append(result.SummariesCreated, *summaryID)
		result.LeafSummaries++
		logger.InfoCF("seahorse", "compact: leaf", map[string]any{
			"conv_id":    convID,
			"summary_id": *summaryID,
		})
	}

	// Phase 2: condensed compaction if over threshold
	tokensBefore, err := e.store.GetContextTokenCount(ctx, convID)
	if err != nil {
		return nil, fmt.Errorf("get context token count: %w", err)
	}
	var budget int
	if input.Budget != nil {
		budget = *input.Budget
		if budget == 0 {
			logger.ErrorCF("seahorse", "Compact: budget is 0, this should not happen", map[string]any{
				"conv_id": convID,
			})
		}
	} else {
		budget = int(float64(tokensBefore) * ContextThreshold)
	}

	if input.Force || (tokensBefore > budget && budget > 0) {
		// Launch async condensed compaction with dedup
		if _, loaded := e.condensing.LoadOrStore(convID, struct{}{}); !loaded {
			// Preserve usage attribution after the foreground turn ends, while
			// still stopping background work when the engine closes.
			background, cancel := context.WithCancel(context.WithoutCancel(ctx))
			stop := context.AfterFunc(e.shutdownCtx, cancel)
			go func() {
				defer cancel()
				defer stop()
				defer e.condensing.Delete(convID)
				e.runCondensedLoop(background, convID)
			}()
		}
	}

	tokensAfter, _ := e.store.GetContextTokenCount(ctx, convID)
	if tokensAfter < tokensBefore {
		result.TokensSaved = tokensBefore - tokensAfter
	}

	return result, nil
}

// CompactUntilUnder aggressively compacts until context is under budget.
func (e *CompactionEngine) CompactUntilUnder(ctx context.Context, convID int64, budget int) (*CompactResult, error) {
	result := &CompactResult{}
	prevTokens := 0
	logger.InfoCF("seahorse", "compact_until_under: start", map[string]any{"conv_id": convID, "budget": budget})

	for iter := 0; iter < MaxCompactIterations; iter++ {
		tokens, err := e.store.GetContextTokenCount(ctx, convID)
		if err != nil {
			return result, fmt.Errorf("get tokens: %w", err)
		}
		if tokens <= budget {
			logger.InfoCF("seahorse", "compact_until_under: done", map[string]any{
				"conv_id":   convID,
				"budget":    budget,
				"tokens":    tokens,
				"leaf":      result.LeafSummaries,
				"condensed": result.CondensedSummaries,
			})
			return result, nil
		}

		// Try leaf first
		summaryID, err := e.compactLeaf(ctx, convID, true)
		if err != nil {
			return result, err
		}
		if summaryID != nil {
			result.SummariesCreated = append(result.SummariesCreated, *summaryID)
			result.LeafSummaries++
			logger.InfoCF("seahorse", "compact_until_under: leaf", map[string]any{
				"conv_id":    convID,
				"summary_id": *summaryID,
			})
			continue
		}

		// Try condensed with forced fanout
		condensedID, err := e.compactCondensed(ctx, convID)
		if err != nil {
			return result, err
		}
		if condensedID != nil {
			result.SummariesCreated = append(result.SummariesCreated, *condensedID)
			result.CondensedSummaries++
			logger.InfoCF("seahorse", "compact_until_under: condensed", map[string]any{
				"conv_id":    convID,
				"summary_id": *condensedID,
			})
			continue
		}

		// No progress
		newTokens, _ := e.store.GetContextTokenCount(ctx, convID)
		if newTokens >= prevTokens {
			logger.WarnCF("seahorse", "compact_until_under: no progress", map[string]any{
				"conv_id": convID,
				"tokens":  newTokens,
			})
			return result, nil
		}
		prevTokens = newTokens
	}

	// Safety cap exceeded — see MaxCompactIterations doc for rationale.
	logger.WarnCF("seahorse", "compact_until_under: exceeded max iterations", map[string]any{
		"conv_id":    convID,
		"budget":     budget,
		"iterations": MaxCompactIterations,
		"tokens":     prevTokens,
	})
	return result, nil
}
