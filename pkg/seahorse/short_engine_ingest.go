package seahorse

import (
	"context"
	"fmt"

	_ "modernc.org/sqlite"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
)

// Ingest adds messages to a conversation identified by sessionKey.
func (e *Engine) Ingest(ctx context.Context, sessionKey string, messages []Message) (*IngestResult, error) {
	if e.shouldIgnoreSession(sessionKey) {
		return nil, nil
	}
	if e.isStatelessSession(sessionKey) {
		return nil, nil
	}

	mu := e.getSessionMutex(sessionKey)
	mu.Lock()
	defer mu.Unlock()

	conv, err := e.store.GetOrCreateConversation(ctx, sessionKey)
	if err != nil {
		return nil, fmt.Errorf("get conversation: %w", err)
	}

	var totalTokens int
	var msgIDs []int64
	for _, msg := range messages {
		var added *Message
		var err error
		if len(msg.Parts) > 0 {
			added, err = e.store.AddMessageWithPartsAndReasoning(
				ctx,
				conv.ConversationID,
				msg.Role,
				msg.Parts,
				msg.ModelName,
				msg.ReasoningContent,
				msg.TokenCount,
				msg.CreatedAt,
			)
		} else {
			added, err = e.store.AddMessageWithReasoning(
				ctx,
				conv.ConversationID,
				msg.Role,
				msg.Content,
				msg.ModelName,
				msg.ReasoningContent,
				msg.TokenCount,
				msg.CreatedAt,
			)
		}
		if err != nil {
			return nil, fmt.Errorf("add message: %w", err)
		}
		totalTokens += msg.TokenCount
		msgIDs = append(msgIDs, added.ID)
	}

	// Append to context_items using actual inserted IDs
	if err := e.store.AppendContextMessages(ctx, conv.ConversationID, msgIDs); err != nil {
		return nil, fmt.Errorf("append context: %w", err)
	}

	logger.InfoCF("seahorse", "ingest", map[string]any{
		"conv_id":  conv.ConversationID,
		"messages": len(messages),
		"tokens":   totalTokens,
	})
	return &IngestResult{
		MessageCount: len(messages),
		TokenCount:   totalTokens,
	}, nil
}

// Close releases resources.
func (e *Engine) Close() error {
	// Signal compaction goroutines to stop
	if e.compaction != nil {
		e.compaction.Close()
	}
	if e.store != nil && e.store.db != nil {
		return e.store.db.Close()
	}
	return nil
}

// GetRetrieval returns the retrieval engine for tool implementations.
func (e *Engine) GetRetrieval() *RetrievalEngine {
	return e.retrieval
}

// Assemble builds budget-constrained context for a session.
func (e *Engine) Assemble(ctx context.Context, sessionKey string, input AssembleInput) (*AssembleResult, error) {
	if e.shouldIgnoreSession(sessionKey) {
		return nil, nil
	}

	conv, err := e.store.GetOrCreateConversation(ctx, sessionKey)
	if err != nil {
		return nil, fmt.Errorf("get conversation: %w", err)
	}

	e.initAssemblerOnce()
	return e.assembler.Assemble(ctx, conv.ConversationID, input)
}

// Compact compresses conversation history for a session.
func (e *Engine) Compact(ctx context.Context, sessionKey string, input CompactInput) (*CompactResult, error) {
	if e.shouldIgnoreSession(sessionKey) || e.isStatelessSession(sessionKey) {
		return &CompactResult{}, nil
	}

	conv, err := e.store.GetOrCreateConversation(ctx, sessionKey)
	if err != nil {
		return nil, fmt.Errorf("get conversation: %w", err)
	}

	e.initCompactionOnce()
	return e.compaction.Compact(ctx, conv.ConversationID, input)
}

// CompactUntilUnder aggressively compacts until context is under budget.
// Used for emergency compaction after LLM overflow (retry reason).
func (e *Engine) CompactUntilUnder(ctx context.Context, sessionKey string, budget int) (*CompactResult, error) {
	if e.shouldIgnoreSession(sessionKey) || e.isStatelessSession(sessionKey) {
		return &CompactResult{}, nil
	}

	conv, err := e.store.GetOrCreateConversation(ctx, sessionKey)
	if err != nil {
		return nil, fmt.Errorf("get conversation: %w", err)
	}

	e.initCompactionOnce()
	return e.compaction.CompactUntilUnder(ctx, conv.ConversationID, budget)
}

// initCompactionOnce lazily initializes the compaction engine.
func (e *Engine) initCompactionOnce() {
	e.compactionMu.Lock()
	defer e.compactionMu.Unlock()
	if e.compaction == nil {
		shutdownCtx, shutdownCancel := context.WithCancel(context.Background())
		e.compaction = &CompactionEngine{
			store:          e.store,
			config:         e.config,
			complete:       e.complete,
			shutdownCtx:    shutdownCtx,
			shutdownCancel: shutdownCancel,
		}
	}
}

// initAssemblerOnce lazily initializes the assembler.
func (e *Engine) initAssemblerOnce() {
	e.assemblerMu.Lock()
	defer e.assemblerMu.Unlock()
	if e.assembler == nil {
		e.assembler = &Assembler{store: e.store, config: e.config}
	}
}

// IngestMessages is an alias for Ingest.
func (e *Engine) IngestMessages(ctx context.Context, sessionKey string, messages []Message) (*IngestResult, error) {
	return e.Ingest(ctx, sessionKey, messages)
}

// ClearSession removes all stored data for a session (messages, summaries, context).
// If the session has no prior seahorse record, it is a no-op.
func (e *Engine) ClearSession(ctx context.Context, sessionKey string) error {
	conv, err := e.store.GetConversationBySessionKey(ctx, sessionKey)
	if err != nil {
		return err
	}
	if conv == nil {
		return nil // session never ingested, nothing to clear
	}
	return e.store.ClearConversation(ctx, conv.ConversationID)
}
