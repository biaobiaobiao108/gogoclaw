package memory

import (
	"context"
	"fmt"
	"strings"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
)

type LegacyChannelSession struct {
	Key      string
	AgentID  string
	Summary  string
	Messages []providers.Message
}

// FindLegacyChannelSessions returns prior agent-bound conversations for the
// same channel chat. The Main Bot uses this once to create an explicit handoff
// context without changing the old conversation's binding.
func (s *SQLiteStore) FindLegacyChannelSessions(ctx context.Context, channel, chatValue, mainBotID string, limit int) ([]LegacyChannelSession, error) {
	if limit <= 0 || limit > 10 {
		limit = 4
	}
	rows, err := s.db.QueryContext(sqliteContext(ctx), `
		SELECT session_key, COALESCE(json_extract(scope_json, '$.agent_id'), ''), summary
		FROM session_meta
		WHERE lower(COALESCE(json_extract(scope_json, '$.channel'), '')) = ?
		  AND lower(COALESCE(json_extract(scope_json, '$.values.chat'), '')) = ?
		  AND lower(COALESCE(json_extract(scope_json, '$.agent_id'), '')) NOT IN ('', ?)
		  AND lower(COALESCE(json_extract(scope_json, '$.agent_id'), '')) != lower(?)
		ORDER BY updated_at DESC LIMIT ?`,
		strings.ToLower(strings.TrimSpace(channel)), strings.ToLower(strings.TrimSpace(chatValue)),
		strings.ToLower(strings.TrimSpace(mainBotID)), strings.ToLower(strings.TrimSpace(mainBotID)), limit)
	if err != nil {
		return nil, fmt.Errorf("query legacy channel sessions: %w", err)
	}
	defer rows.Close()
	items := []LegacyChannelSession{}
	for rows.Next() {
		var item LegacyChannelSession
		if err := rows.Scan(&item.Key, &item.AgentID, &item.Summary); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range items {
		messages, err := s.GetTranscript(ctx, items[i].Key)
		if err != nil {
			return nil, err
		}
		if len(messages) > 20 {
			messages = messages[len(messages)-20:]
		}
		items[i].Messages = messages
	}
	return items, nil
}
