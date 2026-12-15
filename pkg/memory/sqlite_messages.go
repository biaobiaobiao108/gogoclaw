package memory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers/messageutil"
)

func (s *SQLiteStore) AddMessage(ctx context.Context, sessionKey, role, content string) error {
	return s.AddFullMessage(ctx, sessionKey, providers.Message{Role: role, Content: content})
}

func (s *SQLiteStore) AddFullMessage(ctx context.Context, sessionKey string, msg providers.Message) error {
	ctx = sqliteContext(ctx)
	if messageutil.IsTransientAssistantThoughtMessage(msg) {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("memory: begin add message: %w", err)
	}
	defer tx.Rollback()
	if err := appendSQLiteMessage(ctx, tx, sessionKey, msg); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("memory: commit message: %w", err)
	}
	return nil
}

func appendSQLiteMessage(ctx context.Context, tx *sql.Tx, sessionKey string, msg providers.Message) error {
	now := time.Now()
	if msg.CreatedAt == nil {
		msg.CreatedAt = &now
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("memory: marshal message: %w", err)
	}

	if err := ensureSQLiteSession(ctx, tx, sessionKey, now); err != nil {
		return err
	}
	if err := insertSQLiteMessage(ctx, tx, sessionKey, msg, payload); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE session_meta SET updated_at = ? WHERE session_key = ?`,
		now.UnixNano(), sessionKey,
	); err != nil {
		return fmt.Errorf("memory: update session timestamp: %w", err)
	}
	return nil
}

func ensureSQLiteSession(ctx context.Context, tx *sql.Tx, sessionKey string, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO session_meta(session_key, created_at, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(session_key) DO NOTHING`,
		sessionKey, now.UnixNano(), now.UnixNano(),
	)
	if err != nil {
		return fmt.Errorf("memory: create session metadata: %w", err)
	}
	return nil
}

func (s *SQLiteStore) GetHistory(ctx context.Context, sessionKey string) ([]providers.Message, error) {
	return s.readMessages(ctx, sessionKey, true)
}

type SessionMessageMatch struct {
	ID      string
	Role    string
	Content string
}

// FindSessionMessage returns the first user or assistant message containing
// query. Callers normalize query to lower case for gogoclaw_lower.
func (s *SQLiteStore) FindSessionMessage(ctx context.Context, sessionKey, query string) (SessionMessageMatch, bool, error) {
	var match SessionMessageMatch
	var messageID sql.NullString
	err := s.db.QueryRowContext(sqliteContext(ctx), `
		SELECT json_extract(CAST(payload_json AS TEXT), '$.message_id'), role, content
		FROM session_messages
		WHERE session_key = ? AND role IN ('user', 'assistant')
		  AND instr(gogoclaw_lower(content), ?) > 0
		ORDER BY id LIMIT 1`, sessionKey, query,
	).Scan(&messageID, &match.Role, &match.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return SessionMessageMatch{}, false, nil
	}
	if err != nil {
		return SessionMessageMatch{}, false, err
	}
	match.ID = messageID.String
	return match, true, nil
}

// FirstUserText reads the earliest nonblank user message in the transcript.
func (s *SQLiteStore) FirstUserText(ctx context.Context, sessionKey string) (string, error) {
	rows, err := s.db.QueryContext(sqliteContext(ctx),
		"SELECT content FROM session_messages WHERE session_key = ? AND role = 'user' ORDER BY id", sessionKey)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var content string
		if err := rows.Scan(&content); err != nil {
			return "", err
		}
		if strings.TrimSpace(content) != "" {
			return content, nil
		}
	}
	return "", rows.Err()
}

func (s *SQLiteStore) GetTranscript(ctx context.Context, sessionKey string) ([]providers.Message, error) {
	return s.readMessages(ctx, sessionKey, false)
}

func (s *SQLiteStore) readMessages(ctx context.Context, sessionKey string, activeOnly bool) ([]providers.Message, error) {
	ctx = sqliteContext(ctx)
	query := `SELECT payload_json FROM session_messages WHERE session_key = ? ORDER BY id`
	args := []any{sessionKey}
	if activeOnly {
		query = `
			SELECT payload_json FROM session_messages
			WHERE session_key = ? ORDER BY id
			LIMIT -1 OFFSET COALESCE((SELECT skip_count FROM session_meta WHERE session_key = ?), 0)`
		args = append(args, sessionKey)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("memory: read session messages: %w", err)
	}
	defer rows.Close()

	messages := make([]providers.Message, 0)
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, fmt.Errorf("memory: scan session message: %w", err)
		}
		var msg providers.Message
		if err := json.Unmarshal(payload, &msg); err != nil {
			return nil, fmt.Errorf("memory: decode session message: %w", err)
		}
		if !messageutil.IsTransientAssistantThoughtMessage(msg) {
			messages = append(messages, msg)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("memory: iterate session messages: %w", err)
	}
	return messages, nil
}

// GetTranscriptPage returns the newest messages before beforeID. It extends a
// page when the oldest turn crosses the limit. The cursor is a database row ID.
func (s *SQLiteStore) GetTranscriptPage(ctx context.Context, sessionKey string, limit int, beforeID int64) (MessagePage, error) {
	ctx = sqliteContext(ctx)
	if limit <= 0 {
		messages, err := s.GetTranscript(ctx, sessionKey)
		return MessagePage{Messages: messages}, err
	}
	query := `SELECT id, payload_json FROM session_messages WHERE session_key = ?`
	args := []any{sessionKey}
	if beforeID > 0 {
		query += ` AND id < ?`
		args = append(args, beforeID)
	}
	query += ` ORDER BY id DESC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return MessagePage{}, fmt.Errorf("memory: read session page: %w", err)
	}
	defer rows.Close()

	type record struct {
		id      int64
		message providers.Message
	}
	records := make([]record, 0, limit)
	var olderToolResults []record
	var boundaryTurn string
	var boundaryNeedsToolCall, hasMore bool
	for rows.Next() {
		var id int64
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			return MessagePage{}, fmt.Errorf("memory: scan session page: %w", err)
		}
		var msg providers.Message
		if err := json.Unmarshal(payload, &msg); err != nil {
			return MessagePage{}, fmt.Errorf("memory: decode session page: %w", err)
		}
		if messageutil.IsTransientAssistantThoughtMessage(msg) {
			continue
		}
		entry := record{id: id, message: msg}
		turnID := msg.SteeringTurnID
		if msg.Role == "assistant" {
			turnID = messageutil.AssistantTurnID(msg.ID)
		}
		if len(records) < limit {
			records = append(records, entry)
			if len(records) == limit {
				boundaryTurn = turnID
				boundaryNeedsToolCall = msg.Role == "tool"
			}
			continue
		}
		if (boundaryTurn != "" || boundaryNeedsToolCall) && msg.Role == "tool" {
			olderToolResults = append(olderToolResults, entry)
			continue
		}
		if (msg.Role == "assistant" && boundaryNeedsToolCall) || (turnID != "" && turnID == boundaryTurn) {
			records = append(records, olderToolResults...)
			records = append(records, entry)
			olderToolResults = olderToolResults[:0]
			boundaryTurn = turnID
			boundaryNeedsToolCall = false
			continue
		}
		if boundaryTurn != "" && msg.Role == "user" && turnID == "" && len(olderToolResults) == 0 {
			records = append(records, entry)
			boundaryTurn = ""
			continue
		}
		hasMore = true
		break
	}
	if err := rows.Err(); err != nil {
		return MessagePage{}, fmt.Errorf("memory: iterate session page: %w", err)
	}

	hasMore = hasMore || len(olderToolResults) > 0
	page := MessagePage{HasMore: hasMore}
	for i := len(records) - 1; i >= 0; i-- {
		page.Messages = append(page.Messages, records[i].message)
	}
	if hasMore && len(records) > 0 {
		page.NextCursor = records[len(records)-1].id
	}
	return page, nil
}

func (s *SQLiteStore) GetSummary(ctx context.Context, sessionKey string) (string, error) {
	meta, err := s.GetSessionMeta(ctx, sessionKey)
	if err != nil {
		return "", err
	}
	return meta.Summary, nil
}

func (s *SQLiteStore) SetSummary(ctx context.Context, sessionKey, summary string) error {
	ctx = sqliteContext(ctx)
	now := time.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("memory: begin set summary: %w", err)
	}
	defer tx.Rollback()
	if err := ensureSQLiteSession(ctx, tx, sessionKey, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE session_meta SET summary = ?, updated_at = ? WHERE session_key = ?`,
		summary, now.UnixNano(), sessionKey,
	); err != nil {
		return fmt.Errorf("memory: set summary: %w", err)
	}
	return tx.Commit()
}

func (s *SQLiteStore) CommitSummary(key string, prefix []providers.Message, previous, summary string) (bool, error) {
	if len(prefix) == 0 {
		return false, nil
	}
	ctx := context.Background()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("memory: begin summary commit: %w", err)
	}
	defer tx.Rollback()

	var currentSummary string
	var skip int
	if err := tx.QueryRowContext(ctx,
		`SELECT summary, skip_count FROM session_meta WHERE session_key = ?`, key,
	).Scan(&currentSummary, &skip); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("memory: read summary state: %w", err)
	}
	if currentSummary != previous {
		return false, nil
	}

	rows, err := tx.QueryContext(ctx,
		`SELECT payload_json FROM session_messages WHERE session_key = ? ORDER BY id LIMIT ? OFFSET ?`,
		key, len(prefix), skip,
	)
	if err != nil {
		return false, fmt.Errorf("memory: read summary prefix: %w", err)
	}
	messages := make([]providers.Message, 0, len(prefix))
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			rows.Close()
			return false, fmt.Errorf("memory: scan summary prefix: %w", err)
		}
		var msg providers.Message
		if err := json.Unmarshal(payload, &msg); err != nil {
			rows.Close()
			return false, fmt.Errorf("memory: decode summary prefix: %w", err)
		}
		messages = append(messages, msg)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, fmt.Errorf("memory: iterate summary prefix: %w", err)
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	if len(messages) != len(prefix) {
		return false, nil
	}
	want, err := json.Marshal(prefix)
	if err != nil {
		return false, err
	}
	got, err := json.Marshal(messages)
	if err != nil {
		return false, err
	}
	if string(want) != string(got) {
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE session_meta
		SET summary = ?, skip_count = ?, updated_at = ?
		WHERE session_key = ?`,
		summary, skip+len(prefix), time.Now().UnixNano(), key,
	); err != nil {
		return false, fmt.Errorf("memory: commit summary: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("memory: commit summary transaction: %w", err)
	}
	return true, nil
}

func (s *SQLiteStore) TruncateHistory(ctx context.Context, sessionKey string, keepLast int) error {
	ctx = sqliteContext(ctx)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("memory: begin truncate history: %w", err)
	}
	defer tx.Rollback()
	now := time.Now()
	if err := ensureSQLiteSession(ctx, tx, sessionKey, now); err != nil {
		return err
	}
	var count int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM session_messages WHERE session_key = ?`, sessionKey,
	).Scan(&count); err != nil {
		return fmt.Errorf("memory: count history for truncate: %w", err)
	}
	skip := count
	if keepLast > 0 && keepLast < count {
		skip = count - keepLast
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE session_meta SET skip_count = ?, updated_at = ? WHERE session_key = ?`,
		skip, now.UnixNano(), sessionKey,
	); err != nil {
		return fmt.Errorf("memory: truncate history: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("memory: commit truncated history: %w", err)
	}
	return nil
}

func (s *SQLiteStore) SetHistory(ctx context.Context, sessionKey string, history []providers.Message) error {
	ctx = sqliteContext(ctx)
	history = messageutil.FilterInvalidHistoryMessages(history)
	now := time.Now()
	for i := range history {
		if history[i].CreatedAt == nil {
			history[i].CreatedAt = &now
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("memory: begin set history: %w", err)
	}
	defer tx.Rollback()
	if err := ensureSQLiteSession(ctx, tx, sessionKey, now); err != nil {
		return err
	}
	if err := clearSQLiteMessages(ctx, tx, sessionKey); err != nil {
		return err
	}
	for _, msg := range history {
		payload, err := json.Marshal(msg)
		if err != nil {
			return fmt.Errorf("memory: marshal history message: %w", err)
		}
		if err := insertSQLiteMessage(ctx, tx, sessionKey, msg, payload); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE session_meta SET skip_count = 0, updated_at = ? WHERE session_key = ?`,
		now.UnixNano(), sessionKey,
	); err != nil {
		return fmt.Errorf("memory: update history metadata: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("memory: commit history: %w", err)
	}
	return nil
}

// Compact is a no-op for SQLite. Deleted pages remain on the freelist and are
// reused by later writes, avoiding the I/O cost of repeatedly rewriting the DB.
func (s *SQLiteStore) Compact(context.Context, string) error { return nil }
