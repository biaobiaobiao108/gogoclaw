package seahorse

import (
	"context"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tokenizer"
)

// compactLeaf compresses the oldest contiguous message chunk into a leaf summary.
// When force is true, FreshTailCount protection is bypassed (used by CompactUntilUnder).
func (e *CompactionEngine) compactLeaf(ctx context.Context, convID int64, force ...bool) (*string, error) {
	items, err := e.store.GetContextItems(ctx, convID)
	if err != nil {
		return nil, err
	}

	// Find oldest contiguous message chunk outside fresh tail
	msgCount := 0
	msgTokens := 0
	for _, item := range items {
		if item.ItemType == "message" {
			msgCount++
			msgTokens += item.TokenCount
		}
	}

	// Trigger if either message count or token threshold is met
	if msgCount < LeafMinFanout && msgTokens < LeafChunkTokens {
		return nil, nil
	}

	// Calculate fresh tail boundary (bypass when forced)
	useForce := len(force) > 0 && force[0]
	tailStartIdx := len(items) - FreshTailCount
	if useForce {
		tailStartIdx = len(items) // allow compacting everything
	}
	if tailStartIdx < 0 {
		tailStartIdx = 0
	}

	// Find oldest contiguous message chunk, accumulating up to LeafChunkTokens
	var chunk []ContextItem
	chunkStart := -1
	chunkEnd := -1
	accumTokens := 0
	for i := 0; i < tailStartIdx; i++ {
		if items[i].ItemType == "message" {
			if chunkStart == -1 {
				chunkStart = i
			}
			chunkEnd = i
			accumTokens += items[i].TokenCount
			// Stop accumulating once we reach the token budget
			if accumTokens >= LeafChunkTokens {
				break
			}
		} else {
			// Non-message breaks the chunk
			if chunkStart != -1 && (chunkEnd-chunkStart+1) >= LeafMinFanout {
				break
			}
			chunkStart = -1
			chunkEnd = -1
			accumTokens = 0
		}
	}

	if chunkStart == -1 || (chunkEnd-chunkStart+1) < LeafMinFanout {
		return nil, nil
	}

	chunk = items[chunkStart : chunkEnd+1]

	// Collect messages for the chunk
	var messages []Message
	for _, item := range chunk {
		msg, innerErr := e.store.GetMessageByID(ctx, item.MessageID)
		if innerErr != nil {
			return nil, innerErr
		}
		messages = append(messages, *msg)
	}

	// Get prior summaries for context
	priorSummary := ""
	priorCount := 0
	for i := chunkStart - 1; i >= 0 && priorCount < 2; i-- {
		if items[i].ItemType == "summary" {
			sum, innerErr2 := e.store.GetSummary(ctx, items[i].SummaryID)
			if innerErr2 == nil {
				priorSummary = sum.Content + "\n" + priorSummary
				priorCount++
			}
		}
	}

	// Generate summary
	content, err := e.generateLeafSummary(ctx, messages, priorSummary)
	if err != nil {
		return nil, err
	}

	// Create summary in store
	tokenCount := tokenizer.EstimateMessageTokens(providers.Message{Content: content})

	var earliestAt, latestAt *time.Time
	if len(messages) > 0 {
		earliestAt = &messages[0].CreatedAt
		latestAt = &messages[len(messages)-1].CreatedAt
	}

	summary, err := e.store.CreateSummary(ctx, CreateSummaryInput{
		ConversationID:      convID,
		Kind:                SummaryKindLeaf,
		Depth:               0,
		Content:             content,
		TokenCount:          tokenCount,
		EarliestAt:          earliestAt,
		LatestAt:            latestAt,
		SourceMessageTokens: sumMessageTokens(messages),
	})
	if err != nil {
		return nil, err
	}

	// Link to source messages
	msgIDs := make([]int64, len(messages))
	for i, m := range messages {
		msgIDs[i] = m.ID
	}
	if err := e.store.LinkSummaryToMessages(ctx, summary.SummaryID, msgIDs); err != nil {
		return nil, err
	}

	// Replace context range with summary
	if err := e.store.ReplaceContextRangeWithSummary(
		ctx, convID, chunk[0].Ordinal, chunk[len(chunk)-1].Ordinal, summary.SummaryID,
	); err != nil {
		return nil, err
	}

	return &summary.SummaryID, nil
}
