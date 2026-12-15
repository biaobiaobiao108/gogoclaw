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
)

func (s *SQLiteStore) GetSessionMeta(ctx context.Context, sessionKey string) (SessionMeta, error) {
	ctx = sqliteContext(ctx)
	meta, err := s.getSessionMeta(ctx, s.db, sessionKey)
	if err != nil {
		return SessionMeta{}, err
	}
	return meta, nil
}

type sqliteQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// SessionTurnSnapshot exposes the durable turn checkpoint used to derive
// unresolved inbox items. Callers must not persist a second copy of these
// states.
type SessionTurnSnapshot struct {
	Key   string
	Scope json.RawMessage
	Turn  json.RawMessage
}

func (s *SQLiteStore) ListSessionTurnSnapshots(ctx context.Context) ([]SessionTurnSnapshot, error) {
	rows, err := s.db.QueryContext(sqliteContext(ctx), `
		SELECT session_key, scope_json, turn_json
		FROM session_meta
		WHERE turn_json IS NOT NULL AND length(turn_json) > 2
		ORDER BY updated_at DESC, session_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []SessionTurnSnapshot{}
	for rows.Next() {
		var item SessionTurnSnapshot
		var scope []byte
		if err := rows.Scan(&item.Key, &scope, &item.Turn); err != nil {
			return nil, err
		}
		item.Scope = cloneRawJSON(scope)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *SQLiteStore) getSessionMeta(ctx context.Context, q sqliteQueryer, sessionKey string) (SessionMeta, error) {
	var createdAt, updatedAt int64
	var scope, turn, turnHistory []byte
	meta := SessionMeta{Key: sessionKey}
	err := q.QueryRowContext(ctx, `
		SELECT m.summary, m.skip_count, m.created_at, m.updated_at,
		       m.scope_json, m.turn_json, m.turn_history_json, coalesce(stats.row_count, 0)
		FROM session_meta m
		LEFT JOIN session_list_stats stats ON stats.session_key = m.session_key
		WHERE m.session_key = ?`, sessionKey,
	).Scan(&meta.Summary, &meta.Skip, &createdAt, &updatedAt, &scope, &turn, &turnHistory, &meta.Count)
	if errors.Is(err, sql.ErrNoRows) {
		return meta, nil
	}
	if err != nil {
		return SessionMeta{}, fmt.Errorf("memory: read session metadata: %w", err)
	}
	meta.CreatedAt = time.Unix(0, createdAt)
	meta.UpdatedAt = time.Unix(0, updatedAt)
	meta.Scope = cloneRawJSON(scope)
	meta.Turn = cloneRawJSON(turn)
	if len(turnHistory) > 0 {
		if err := json.Unmarshal(turnHistory, &meta.TurnHistory); err != nil {
			return SessionMeta{}, fmt.Errorf("memory: decode turn history: %w", err)
		}
	}
	aliases, err := sqliteAliases(ctx, q, sessionKey)
	if err != nil {
		return SessionMeta{}, err
	}
	meta.Aliases = aliases
	return meta, nil
}

func sqliteAliases(ctx context.Context, q sqliteQueryer, sessionKey string) ([]string, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT alias FROM session_aliases WHERE session_key = ? ORDER BY alias`, sessionKey)
	if err != nil {
		return nil, fmt.Errorf("memory: list session aliases: %w", err)
	}
	defer rows.Close()
	var aliases []string
	for rows.Next() {
		var alias string
		if err := rows.Scan(&alias); err != nil {
			return nil, fmt.Errorf("memory: scan session alias: %w", err)
		}
		aliases = append(aliases, alias)
	}
	return aliases, rows.Err()
}

// ListSessionMeta returns all session metadata for management and UI reads.
func (s *SQLiteStore) ListSessionMeta(ctx context.Context) ([]SessionMeta, error) {
	ctx = sqliteContext(ctx)
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.session_key, m.summary, m.skip_count, m.created_at, m.updated_at,
		       m.scope_json, m.turn_json, m.turn_history_json,
		       coalesce(stats.row_count, 0)
		FROM session_meta m
		LEFT JOIN session_list_stats stats ON stats.session_key = m.session_key
		ORDER BY m.updated_at DESC, m.session_key`)
	if err != nil {
		return nil, fmt.Errorf("memory: list sessions: %w", err)
	}
	metas := make([]SessionMeta, 0)
	for rows.Next() {
		var createdAt, updatedAt int64
		var scope, turn, turnHistory []byte
		meta := SessionMeta{}
		if err := rows.Scan(
			&meta.Key,
			&meta.Summary,
			&meta.Skip,
			&createdAt,
			&updatedAt,
			&scope,
			&turn,
			&turnHistory,
			&meta.Count,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("memory: scan session metadata: %w", err)
		}
		meta.CreatedAt = time.Unix(0, createdAt)
		meta.UpdatedAt = time.Unix(0, updatedAt)
		meta.Scope = cloneRawJSON(scope)
		meta.Turn = cloneRawJSON(turn)
		if len(turnHistory) > 0 {
			if err := json.Unmarshal(turnHistory, &meta.TurnHistory); err != nil {
				rows.Close()
				return nil, fmt.Errorf("memory: decode turn history: %w", err)
			}
		}
		metas = append(metas, meta)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("memory: iterate session metadata: %w", err)
	}
	if len(metas) == 0 {
		return metas, nil
	}
	if err := sqliteAliasesForSessions(ctx, s.db, metas); err != nil {
		return nil, err
	}
	return metas, nil
}

// ListSessionRefMeta returns only the fields needed to identify non-empty
// sessions and their browser-facing IDs, without decoding checkpoint history.
func (s *SQLiteStore) ListSessionRefMeta(ctx context.Context) ([]SessionMeta, error) {
	ctx = sqliteContext(ctx)
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.session_key, m.summary, m.skip_count, m.scope_json, coalesce(stats.row_count, 0)
		FROM session_meta m
		LEFT JOIN session_list_stats stats ON stats.session_key = m.session_key
		WHERE m.summary != '' OR m.skip_count < coalesce(stats.row_count, 0)
		ORDER BY m.updated_at DESC, m.session_key`)
	if err != nil {
		return nil, fmt.Errorf("memory: list session refs: %w", err)
	}
	metas := make([]SessionMeta, 0)
	for rows.Next() {
		var meta SessionMeta
		var scope []byte
		if err := rows.Scan(&meta.Key, &meta.Summary, &meta.Skip, &scope, &meta.Count); err != nil {
			rows.Close()
			return nil, fmt.Errorf("memory: scan session ref: %w", err)
		}
		meta.Scope = cloneRawJSON(scope)
		metas = append(metas, meta)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("memory: iterate session refs: %w", err)
	}
	if err := sqliteAliasesForSessions(ctx, s.db, metas); err != nil {
		return nil, err
	}
	return metas, nil
}

// ListPicoSessionRefCandidates returns readable sessions that can map to one
// Pico session ID, newest first. Callers apply the full ID mapping rules.
func (s *SQLiteStore) ListPicoSessionRefCandidates(ctx context.Context, legacyPrefix, sessionID string) ([]SessionMeta, error) {
	ctx = sqliteContext(ctx)
	key := legacyPrefix + sessionID
	rows, err := s.db.QueryContext(ctx, `
		WITH readable AS (
			SELECT m.session_key, m.summary, m.skip_count, m.scope_json, m.updated_at,
			       coalesce(stats.row_count, 0) AS row_count
			FROM session_meta m
			LEFT JOIN session_list_stats stats ON stats.session_key = m.session_key
			WHERE m.summary != '' OR m.skip_count < coalesce(stats.row_count, 0)
		), candidates AS (
			SELECT m.session_key, m.summary, m.skip_count, m.scope_json, m.updated_at,
			       m.row_count,
			       CASE WHEN json_valid(CAST(m.scope_json AS TEXT))
				   THEN json_extract(CAST(m.scope_json AS TEXT), '$.channel') END AS channel,
			       CASE WHEN json_valid(CAST(m.scope_json AS TEXT))
				   THEN json_extract(CAST(m.scope_json AS TEXT), '$.values.sender') END AS sender,
			       CASE WHEN json_valid(CAST(m.scope_json AS TEXT))
				   THEN json_extract(CAST(m.scope_json AS TEXT), '$.values.chat') END AS chat,
			       EXISTS(
				   SELECT 1 FROM session_aliases a
				   WHERE a.session_key = m.session_key AND a.alias = ?1
			       ) AS alias_match
			FROM readable m
		)
		SELECT session_key, summary, skip_count, scope_json, row_count, updated_at, alias_match
		FROM candidates
		WHERE session_key = ?1
		   OR alias_match = 1
		   OR (
			   lower(trim(channel)) = 'pico'
			   AND (
				   (
					   instr(sender, 'pico:') > 0
					   AND trim(substr(
						   sender,
						   instr(sender, 'pico:') + 5
					   )) = ?2
				   )
				   OR (
					   instr(chat, 'pico:') > 0
					   AND trim(substr(
						   chat,
						   instr(chat, 'pico:') + 5
					   )) = ?2
				   )
			   )
		   )
		ORDER BY updated_at DESC, session_key`, key, sessionID)
	if err != nil {
		return nil, fmt.Errorf("memory: list pico session ref candidates: %w", err)
	}
	defer rows.Close()

	metas := make([]SessionMeta, 0, 2)
	for rows.Next() {
		var meta SessionMeta
		var scope []byte
		var updatedAt int64
		var aliasMatch int
		if err := rows.Scan(
			&meta.Key,
			&meta.Summary,
			&meta.Skip,
			&scope,
			&meta.Count,
			&updatedAt,
			&aliasMatch,
		); err != nil {
			return nil, fmt.Errorf("memory: scan pico session ref candidate: %w", err)
		}
		meta.UpdatedAt = time.Unix(0, updatedAt)
		meta.Scope = cloneRawJSON(scope)
		if aliasMatch == 1 {
			meta.Aliases = []string{key}
		}
		metas = append(metas, meta)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("memory: iterate pico session ref candidates: %w", err)
	}
	return metas, nil
}

func sqliteAliasesForSessions(ctx context.Context, q sqliteQueryer, metas []SessionMeta) error {
	if len(metas) == 0 {
		return nil
	}
	rows, err := q.QueryContext(ctx, `
		SELECT session_key, alias
		FROM session_aliases
		ORDER BY session_key, alias`)
	if err != nil {
		return fmt.Errorf("memory: list session aliases: %w", err)
	}
	defer rows.Close()
	aliasIndex := make(map[string]int, len(metas))
	for i := range metas {
		aliasIndex[metas[i].Key] = i
	}
	for rows.Next() {
		var sessionKey, alias string
		if err := rows.Scan(&sessionKey, &alias); err != nil {
			return fmt.Errorf("memory: scan session alias: %w", err)
		}
		if index, ok := aliasIndex[sessionKey]; ok {
			metas[index].Aliases = append(metas[index].Aliases, alias)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("memory: iterate session aliases: %w", err)
	}
	return nil
}

func (s *SQLiteStore) SessionExists(ctx context.Context, sessionKey string) (bool, error) {
	ctx = sqliteContext(ctx)
	var exists int
	err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM session_meta WHERE session_key = ?)`, sessionKey).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("memory: check session: %w", err)
	}
	return exists == 1, nil
}

func (s *SQLiteStore) UpsertSessionMeta(ctx context.Context, sessionKey string, scope json.RawMessage, aliases []string) error {
	ctx = sqliteContext(ctx)
	now := time.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("memory: begin metadata update: %w", err)
	}
	defer tx.Rollback()
	if err := ensureSQLiteSession(ctx, tx, sessionKey, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE session_meta SET scope_json = ?, updated_at = ? WHERE session_key = ?`,
		nilIfEmpty(scope), now.UnixNano(), sessionKey,
	); err != nil {
		return fmt.Errorf("memory: update session scope: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM session_aliases WHERE session_key = ?`, sessionKey); err != nil {
		return fmt.Errorf("memory: clear session aliases: %w", err)
	}
	for _, alias := range normalizeAliases(sessionKey, aliases) {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO session_aliases(alias, session_key) VALUES (?, ?)
			ON CONFLICT(alias) DO UPDATE SET session_key = excluded.session_key`,
			alias, sessionKey,
		); err != nil {
			return fmt.Errorf("memory: upsert session alias: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("memory: commit metadata update: %w", err)
	}
	return nil
}

func nilIfEmpty(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return []byte(raw)
}

func (s *SQLiteStore) ResolveSessionKey(ctx context.Context, sessionKey string) (string, bool, error) {
	ctx = sqliteContext(ctx)
	sessionKey = strings.TrimSpace(sessionKey)
	if sessionKey == "" {
		return "", false, nil
	}
	direct, err := s.SessionExists(ctx, sessionKey)
	if err != nil {
		return "", false, err
	}
	if direct && shouldShortCircuitSessionResolve(sessionKey) {
		return sessionKey, true, nil
	}
	var canonical string
	err = s.db.QueryRowContext(ctx,
		`SELECT session_key FROM session_aliases WHERE alias = ?`, sessionKey).Scan(&canonical)
	if err == nil {
		return canonical, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", false, fmt.Errorf("memory: resolve session alias: %w", err)
	}
	if direct {
		return sessionKey, true, nil
	}
	return "", false, nil
}

func (s *SQLiteStore) PromoteAliasHistory(ctx context.Context, sessionKey string, scope json.RawMessage, aliases []string) (bool, error) {
	ctx = sqliteContext(ctx)
	sessionKey = strings.TrimSpace(sessionKey)
	if sessionKey == "" {
		return false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("memory: begin alias promotion: %w", err)
	}
	defer tx.Rollback()
	now := time.Now()
	if err := ensureSQLiteSession(ctx, tx, sessionKey, now); err != nil {
		return false, err
	}
	canonical, err := s.getSessionMeta(ctx, tx, sessionKey)
	if err != nil {
		return false, err
	}
	if canonical.Count > canonical.Skip || strings.TrimSpace(canonical.Summary) != "" {
		return false, nil
	}

	for _, alias := range normalizeAliases(sessionKey, aliases) {
		if isMainSessionAlias(alias) {
			continue
		}
		aliasMeta, err := s.getSessionMeta(ctx, tx, alias)
		if err != nil {
			return false, err
		}
		if aliasMeta.Count == 0 && strings.TrimSpace(aliasMeta.Summary) == "" {
			continue
		}
		rows, err := tx.QueryContext(ctx,
			`SELECT payload_json FROM session_messages WHERE session_key = ? ORDER BY id`, alias)
		if err != nil {
			return false, fmt.Errorf("memory: read alias history: %w", err)
		}
		var aliasMessages [][]byte
		for rows.Next() {
			var payload []byte
			if err := rows.Scan(&payload); err != nil {
				rows.Close()
				return false, fmt.Errorf("memory: scan alias history: %w", err)
			}
			aliasMessages = append(aliasMessages, payload)
		}
		if err := rows.Close(); err != nil {
			return false, err
		}
		if err := rows.Err(); err != nil {
			return false, fmt.Errorf("memory: iterate alias history: %w", err)
		}
		if err := clearSQLiteMessages(ctx, tx, sessionKey); err != nil {
			return false, err
		}
		for _, payload := range aliasMessages {
			var msg providers.Message
			if err := json.Unmarshal(payload, &msg); err != nil {
				return false, fmt.Errorf("memory: decode alias message: %w", err)
			}
			if err := insertSQLiteMessage(ctx, tx, sessionKey, msg, payload); err != nil {
				return false, err
			}
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE session_meta
			SET summary = ?, skip_count = ?, scope_json = ?, updated_at = ?
			WHERE session_key = ?`,
			aliasMeta.Summary, aliasMeta.Skip, nilIfEmpty(scope), now.UnixNano(), sessionKey,
		); err != nil {
			return false, fmt.Errorf("memory: update promoted metadata: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return false, fmt.Errorf("memory: commit alias promotion: %w", err)
		}
		return true, nil
	}
	return false, nil
}
