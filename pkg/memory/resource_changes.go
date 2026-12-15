package memory

import (
	"context"
	"strings"
	"time"
)

type ResourceChange struct {
	Seq        int64  `json:"seq"`
	Resource   string `json:"resource"`
	ResourceID string `json:"resource_id,omitempty"`
	Version    string `json:"version,omitempty"`
}

func (s *SQLiteStore) LatestResourceCursor(ctx context.Context) (int64, error) {
	var cursor int64
	err := s.db.QueryRowContext(sqliteContext(ctx), `SELECT COALESCE(MAX(seq), 0) FROM resource_changes`).Scan(&cursor)
	return cursor, err
}

// RecordResourceChange appends an invalidation for resources whose source is
// not a SQLite trigger, such as configuration-backed bot policy.
func (s *SQLiteStore) RecordResourceChange(ctx context.Context, resource, resourceID, version string) error {
	_, err := s.db.ExecContext(sqliteContext(ctx), `
		INSERT INTO resource_changes(resource, resource_id, version, changed_at)
		VALUES(?, ?, ?, ?)`,
		strings.TrimSpace(resource), strings.TrimSpace(resourceID), strings.TrimSpace(version), time.Now().UnixMilli())
	return err
}

func (s *SQLiteStore) ResourceChangesAfter(ctx context.Context, cursor int64, limit int) ([]ResourceChange, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.db.QueryContext(sqliteContext(ctx), `
		SELECT seq, resource, resource_id, version
		FROM resource_changes WHERE seq > ? ORDER BY seq LIMIT ?`, cursor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ResourceChange{}
	for rows.Next() {
		var item ResourceChange
		if err := rows.Scan(&item.Seq, &item.Resource, &item.ResourceID, &item.Version); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
