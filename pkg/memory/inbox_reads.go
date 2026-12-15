package memory

import (
	"context"
	"strings"
	"time"
)

func (s *SQLiteStore) InboxReadVersions(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(sqliteContext(ctx), `SELECT item_id, version FROM inbox_reads`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	reads := map[string]string{}
	for rows.Next() {
		var id, version string
		if err := rows.Scan(&id, &version); err != nil {
			return nil, err
		}
		reads[id] = version
	}
	return reads, rows.Err()
}

func (s *SQLiteStore) MarkInboxRead(ctx context.Context, id, version string) error {
	id = strings.TrimSpace(id)
	version = strings.TrimSpace(version)
	if id == "" || version == "" {
		return ErrInvalidInboxRead
	}
	_, err := s.db.ExecContext(sqliteContext(ctx), `
		INSERT INTO inbox_reads(item_id, version, read_at) VALUES(?, ?, ?)
		ON CONFLICT(item_id) DO UPDATE SET version = excluded.version, read_at = excluded.read_at`,
		id, version, time.Now().UnixMilli())
	return err
}

var ErrInvalidInboxRead = &inboxReadError{}

type inboxReadError struct{}

func (*inboxReadError) Error() string { return "inbox item and version are required" }
