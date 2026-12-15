package seahorse

import (
	"context"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
)

// Bootstrap reconciles a session's messages with the database.
// Called on first use of a session after startup.
// Bootstrap reconciles JSONL history with SQLite by ingesting only the delta.
// Simple approach: find longest matching prefix and append delta.
// If any mismatch is detected, clear and rebuild.
func (e *Engine) Bootstrap(ctx context.Context, sessionKey string, messages []Message) error {
	if e.shouldIgnoreSession(sessionKey) {
		return nil
	}
	if e.isStatelessSession(sessionKey) {
		return nil
	}
	if len(messages) == 0 {
		return e.ClearSession(ctx, sessionKey)
	}

	conv, err := e.store.GetOrCreateConversation(ctx, sessionKey)
	if err != nil {
		return fmt.Errorf("bootstrap: get conversation: %w", err)
	}

	// Get messages already in DB
	count, err := e.store.GetMessageCount(ctx, conv.ConversationID)
	if err != nil {
		return err
	}
	if count > len(messages) {
		if err := e.store.ClearConversation(ctx, conv.ConversationID); err != nil {
			return err
		}
		_, err := e.Ingest(ctx, sessionKey, messages)
		return err
	}
	dbMsgs, err := e.store.GetMessages(ctx, conv.ConversationID, len(messages), 0)
	if err != nil {
		return fmt.Errorf("bootstrap: get messages: %w", err)
	}

	// Migration repair path: old SeaHorse rows may be missing reasoning_content
	// even though the canonical JSONL history already has it. Backfill those
	// rows in place so we do not treat this as edited history and leave stale
	// summaries/context behind after a partial raw-message rebuild.
	repairedReasoning, err := e.repairBootstrapReasoningContent(ctx, dbMsgs, messages)
	if err != nil {
		return fmt.Errorf("bootstrap: repair reasoning_content: %w", err)
	}
	repairedModelName, err := e.repairBootstrapModelName(ctx, dbMsgs, messages)
	if err != nil {
		return fmt.Errorf("bootstrap: repair model_name: %w", err)
	}
	repairedCreatedAt, err := e.repairBootstrapCreatedAt(ctx, dbMsgs, messages)
	if err != nil {
		return fmt.Errorf("bootstrap: repair created_at: %w", err)
	}
	if (repairedReasoning || repairedModelName || repairedCreatedAt) && len(dbMsgs) == len(messages) {
		matched := true
		for i := range messages {
			if !messagesMatch(dbMsgs[i], messages[i], messageMatchOptions{}) {
				matched = false
				break
			}
		}
		if matched {
			return nil
		}
	}

	// Fast path: DB has same count and exact match → no-op
	if len(dbMsgs) == len(messages) {
		matched := true
		for i := range messages {
			if !messagesMatch(dbMsgs[i], messages[i], messageMatchOptions{}) {
				matched = false
				break
			}
		}
		if matched {
			return nil // DB is up to date
		}
	}

	// Find longest matching prefix from the start
	anchor := -1
	compareLen := min(len(dbMsgs), len(messages))

	for i := range compareLen {
		if messagesMatch(dbMsgs[i], messages[i], messageMatchOptions{}) {
			anchor = i
		} else {
			// Mismatch detected - log details and rebuild
			logger.InfoCF("seahorse", "bootstrap: mismatch detected", map[string]any{
				"conv_id":        conv.ConversationID,
				"index":          i,
				"db_role":        dbMsgs[i].Role,
				"db_content":     truncate(dbMsgs[i].Content, 50),
				"db_parts":       len(dbMsgs[i].Parts),
				"db_model_name":  dbMsgs[i].ModelName,
				"msg_role":       messages[i].Role,
				"msg_content":    truncate(messages[i].Content, 50),
				"msg_parts":      len(messages[i].Parts),
				"msg_model_name": messages[i].ModelName,
			})
			// Summaries derived from edited rows are invalid as well as the rows.
			if err := e.store.ClearConversation(ctx, conv.ConversationID); err != nil {
				return fmt.Errorf("bootstrap: clear edited context: %w", err)
			}
			_, err := e.Ingest(ctx, sessionKey, messages)
			return err
		}
	}

	// Normal case: append delta after anchor
	if anchor >= 0 && anchor < len(messages)-1 {
		delta := messages[anchor+1:]
		if len(delta) > 0 {
			_, err := e.Ingest(ctx, sessionKey, delta)
			if err != nil {
				return fmt.Errorf("bootstrap: ingest delta: %w", err)
			}
		}
	} else if anchor == -1 && len(dbMsgs) == 0 {
		// DB is empty, ingest everything
		_, err := e.Ingest(ctx, sessionKey, messages)
		if err != nil {
			return fmt.Errorf("bootstrap: ingest all: %w", err)
		}
	}

	return nil
}

func (e *Engine) repairBootstrapReasoningContent(ctx context.Context, dbMsgs, messages []Message) (bool, error) {
	if len(dbMsgs) == 0 || len(messages) == 0 {
		return false, nil
	}

	overlap := min(len(messages), len(dbMsgs))

	var updates []struct {
		index            int
		messageID        int64
		reasoningContent string
	}

	for i := range overlap {
		if !messagesMatch(dbMsgs[i], messages[i], messageMatchOptions{
			IgnoreReasoningContent: true,
			IgnoreModelName:        true,
			IgnoreCreatedAt:        true,
		}) {
			return false, nil
		}
		if dbMsgs[i].ReasoningContent == messages[i].ReasoningContent {
			continue
		}
		if dbMsgs[i].ReasoningContent != "" || messages[i].ReasoningContent == "" {
			return false, nil
		}
		updates = append(updates, struct {
			index            int
			messageID        int64
			reasoningContent string
		}{
			index:            i,
			messageID:        dbMsgs[i].ID,
			reasoningContent: messages[i].ReasoningContent,
		})
	}

	if len(updates) == 0 {
		return false, nil
	}

	for _, update := range updates {
		if err := e.store.UpdateMessageReasoningContent(ctx, update.messageID, update.reasoningContent); err != nil {
			return false, err
		}
		dbMsgs[update.index].ReasoningContent = update.reasoningContent
	}

	logger.InfoCF("seahorse", "bootstrap: repaired missing reasoning_content", map[string]any{
		"messages": len(updates),
	})
	return true, nil
}

func (e *Engine) repairBootstrapModelName(ctx context.Context, dbMsgs, messages []Message) (bool, error) {
	if len(dbMsgs) == 0 || len(messages) == 0 {
		return false, nil
	}

	overlap := min(len(messages), len(dbMsgs))

	var updates []struct {
		index     int
		messageID int64
		modelName string
	}

	for i := range overlap {
		if !messagesMatch(dbMsgs[i], messages[i], messageMatchOptions{
			IgnoreReasoningContent: true,
			IgnoreModelName:        true,
			IgnoreCreatedAt:        true,
		}) {
			return false, nil
		}
		if dbMsgs[i].ModelName == messages[i].ModelName {
			continue
		}
		if messages[i].ModelName == "" {
			return false, nil
		}
		updates = append(updates, struct {
			index     int
			messageID int64
			modelName string
		}{
			index:     i,
			messageID: dbMsgs[i].ID,
			modelName: messages[i].ModelName,
		})
	}

	if len(updates) == 0 {
		return false, nil
	}

	for _, update := range updates {
		if err := e.store.UpdateMessageModelName(ctx, update.messageID, update.modelName); err != nil {
			return false, err
		}
		dbMsgs[update.index].ModelName = update.modelName
	}

	logger.InfoCF("seahorse", "bootstrap: repaired missing model_name", map[string]any{
		"messages": len(updates),
	})
	return true, nil
}

func (e *Engine) repairBootstrapCreatedAt(ctx context.Context, dbMsgs, messages []Message) (bool, error) {
	if len(dbMsgs) == 0 || len(messages) == 0 {
		return false, nil
	}

	overlap := min(len(messages), len(dbMsgs))

	var updates []struct {
		index     int
		messageID int64
		createdAt time.Time
	}

	for i := range overlap {
		if !messagesMatch(dbMsgs[i], messages[i], messageMatchOptions{
			IgnoreReasoningContent: true,
			IgnoreModelName:        true,
			IgnoreCreatedAt:        true,
		}) {
			return false, nil
		}

		wantCreatedAt := normalizeMessageCreatedAt(messages[i].CreatedAt)
		if wantCreatedAt.IsZero() {
			return false, nil
		}
		if dbMsgs[i].CreatedAt.Equal(wantCreatedAt) {
			continue
		}

		updates = append(updates, struct {
			index     int
			messageID int64
			createdAt time.Time
		}{
			index:     i,
			messageID: dbMsgs[i].ID,
			createdAt: wantCreatedAt,
		})
	}

	if len(updates) == 0 {
		return false, nil
	}

	for _, update := range updates {
		if err := e.store.UpdateMessageCreatedAt(ctx, update.messageID, update.createdAt); err != nil {
			return false, err
		}
		dbMsgs[update.index].CreatedAt = update.createdAt
	}

	logger.InfoCF("seahorse", "bootstrap: repaired message created_at", map[string]any{
		"messages": len(updates),
	})
	return true, nil
}

// truncate shortens a string for logging.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

type messageMatchOptions struct {
	IgnoreReasoningContent bool
	IgnoreModelName        bool
	IgnoreCreatedAt        bool
}

// messagesMatch compares two messages by role and payload, plus the optional
// metadata fields used by bootstrap repair. TokenCount is intentionally ignored
// because bootstrap may re-estimate it differently.
func messagesMatch(a, b Message, opts messageMatchOptions) bool {
	if a.Role != b.Role {
		return false
	}
	if !opts.IgnoreReasoningContent && a.ReasoningContent != b.ReasoningContent {
		return false
	}
	if !opts.IgnoreModelName && a.ModelName != b.ModelName {
		return false
	}
	if !opts.IgnoreCreatedAt && !messageCreatedAtMatches(a.CreatedAt, b.CreatedAt) {
		return false
	}
	// If either message has Parts, compare Parts
	if len(a.Parts) > 0 || len(b.Parts) > 0 {
		return partsMatch(a.Parts, b.Parts)
	}
	// Simple text messages: compare Content
	return a.Content == b.Content
}

// messageCreatedAtMatches treats missing timestamps as compatible so bootstrap
// can preserve legacy histories while still enforcing exact equality once both
// sides carry canonical created_at values.
func messageCreatedAtMatches(a, b time.Time) bool {
	na := normalizeMessageCreatedAt(a)
	nb := normalizeMessageCreatedAt(b)
	if na.IsZero() || nb.IsZero() {
		return true
	}
	return na.Equal(nb)
}

// partsMatch compares two slices of MessagePart for equality.
func partsMatch(a, b []MessagePart) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Type != b[i].Type {
			return false
		}
		switch a[i].Type {
		case "text", "provider_metadata":
			if a[i].Text != b[i].Text {
				return false
			}
		case "tool_use":
			if a[i].Name != b[i].Name || a[i].Arguments != b[i].Arguments || a[i].ToolCallID != b[i].ToolCallID || a[i].Text != b[i].Text {
				return false
			}
		case "tool_result":
			if a[i].ToolCallID != b[i].ToolCallID || a[i].Text != b[i].Text {
				return false
			}
		case "media":
			if a[i].MediaURI != b[i].MediaURI || a[i].MimeType != b[i].MimeType {
				return false
			}
		}
	}
	return true
}
