package memory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"modernc.org/sqlite"

	"github.com/biaobiaobiao108/gogoclaw/pkg/fileutil"
	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/usage"
)

const sqliteSessionFilename = "sessions.db"
const sqliteSchemaVersion = 6

const sqliteSessionSchema = `
CREATE TABLE IF NOT EXISTS session_meta (
	session_key TEXT PRIMARY KEY,
	summary TEXT NOT NULL DEFAULT '',
	skip_count INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	scope_json BLOB,
	turn_json BLOB,
	turn_history_json BLOB NOT NULL DEFAULT '[]'
);

CREATE INDEX IF NOT EXISTS session_meta_updated_key
	ON session_meta(updated_at DESC, session_key DESC);

CREATE TABLE IF NOT EXISTS pico_inbox (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    channel TEXT NOT NULL,
    session_id TEXT NOT NULL,
    request_id TEXT NOT NULL,
    received_at INTEGER NOT NULL,
    state TEXT NOT NULL,
    payload BLOB,
    UNIQUE(channel, session_id, request_id)
);
CREATE INDEX IF NOT EXISTS idx_pico_inbox_state ON pico_inbox(channel, state, id);
CREATE INDEX IF NOT EXISTS idx_pico_inbox_session ON pico_inbox(session_id, state);
CREATE INDEX IF NOT EXISTS idx_pico_inbox_expiry ON pico_inbox(received_at) WHERE state != 'pending';
CREATE TABLE IF NOT EXISTS app_state (
	namespace TEXT NOT NULL,
	state_key TEXT NOT NULL,
	value BLOB NOT NULL,
	PRIMARY KEY (namespace, state_key)
);

CREATE TABLE IF NOT EXISTS inbox_reads (
	item_id TEXT PRIMARY KEY,
	version TEXT NOT NULL DEFAULT '',
	read_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS resource_changes (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	resource TEXT NOT NULL,
	resource_id TEXT NOT NULL DEFAULT '',
	version TEXT NOT NULL DEFAULT '',
	changed_at INTEGER NOT NULL
);

CREATE TRIGGER IF NOT EXISTS resource_changes_session_insert
AFTER INSERT ON session_meta BEGIN
	INSERT INTO resource_changes(resource, resource_id, version, changed_at)
	VALUES('session', new.session_key, CAST(new.updated_at AS TEXT), new.updated_at);
END;

CREATE TRIGGER IF NOT EXISTS resource_changes_session_update
AFTER UPDATE ON session_meta BEGIN
	INSERT INTO resource_changes(resource, resource_id, version, changed_at)
	VALUES('session', new.session_key, CAST(new.updated_at AS TEXT), new.updated_at);
END;

CREATE TRIGGER IF NOT EXISTS resource_changes_session_delete
AFTER DELETE ON session_meta BEGIN
	INSERT INTO resource_changes(resource, resource_id, version, changed_at)
	VALUES('session', old.session_key, 'deleted', CAST(strftime('%s','now') AS INTEGER) * 1000);
END;

CREATE TRIGGER IF NOT EXISTS resource_changes_inbox_read
AFTER INSERT ON inbox_reads BEGIN
	INSERT INTO resource_changes(resource, resource_id, version, changed_at)
	VALUES('inbox', new.item_id, new.version, new.read_at);
END;

CREATE TRIGGER IF NOT EXISTS resource_changes_inbox_read_update
AFTER UPDATE ON inbox_reads BEGIN
	INSERT INTO resource_changes(resource, resource_id, version, changed_at)
	VALUES('inbox', new.item_id, new.version, new.read_at);
END;

CREATE TABLE IF NOT EXISTS evolution_records (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	collection TEXT NOT NULL,
	payload BLOB NOT NULL
);

CREATE INDEX IF NOT EXISTS evolution_records_collection_id ON evolution_records(collection, id);
CREATE INDEX IF NOT EXISTS evolution_records_discovery ON evolution_records(
	collection, json_extract(payload, '$.workspace_id'), json_extract(payload, '$.discovery_key')
);

CREATE TABLE IF NOT EXISTS chat_ui_meta (
	session_id TEXT PRIMARY KEY,
	metadata_json BLOB NOT NULL
);

CREATE TABLE IF NOT EXISTS chat_projects (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL COLLATE NOCASE UNIQUE,
	instructions TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS chat_projects_name
	ON chat_projects(name COLLATE NOCASE, id);

CREATE TABLE IF NOT EXISTS chat_session_projects (
	session_id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL REFERENCES chat_projects(id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS chat_session_projects_project
	ON chat_session_projects(project_id, session_id);

CREATE TABLE IF NOT EXISTS chat_project_files (
	id TEXT PRIMARY KEY,
	project_id TEXT NOT NULL REFERENCES chat_projects(id) ON DELETE CASCADE,
	original_name TEXT NOT NULL,
	stored_name TEXT NOT NULL,
	content_type TEXT NOT NULL DEFAULT '',
	size_bytes INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL,
	error TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	indexed_at INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS chat_project_files_project
	ON chat_project_files(project_id, created_at, id);

CREATE TABLE IF NOT EXISTS chat_project_file_chunks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	file_id TEXT NOT NULL REFERENCES chat_project_files(id) ON DELETE CASCADE,
	project_id TEXT NOT NULL REFERENCES chat_projects(id) ON DELETE CASCADE,
	ordinal INTEGER NOT NULL,
	locator TEXT NOT NULL DEFAULT '',
	content TEXT NOT NULL,
	token_count INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS chat_project_file_chunks_project
	ON chat_project_file_chunks(project_id, file_id, ordinal);

CREATE VIRTUAL TABLE IF NOT EXISTS chat_project_file_chunks_fts USING fts5(
	chunk_id,
	content,
	tokenize="trigram"
);

CREATE TRIGGER IF NOT EXISTS chat_project_file_chunks_ai AFTER INSERT ON chat_project_file_chunks BEGIN
	INSERT INTO chat_project_file_chunks_fts(chunk_id, content) VALUES (new.id, new.content);
END;
CREATE TRIGGER IF NOT EXISTS chat_project_file_chunks_ad AFTER DELETE ON chat_project_file_chunks BEGIN
	DELETE FROM chat_project_file_chunks_fts WHERE chunk_id = old.id;
END;
CREATE TRIGGER IF NOT EXISTS chat_project_file_chunks_au AFTER UPDATE ON chat_project_file_chunks BEGIN
	DELETE FROM chat_project_file_chunks_fts WHERE chunk_id = old.id;
	INSERT INTO chat_project_file_chunks_fts(chunk_id, content) VALUES (new.id, new.content);
END;

CREATE TABLE IF NOT EXISTS chat_project_turn_sources (
	session_id TEXT NOT NULL,
	turn_id TEXT NOT NULL,
	ordinal INTEGER NOT NULL,
	project_id TEXT NOT NULL,
	file_id TEXT NOT NULL,
	filename TEXT NOT NULL,
	locator TEXT NOT NULL DEFAULT '',
	snippet TEXT NOT NULL DEFAULT '',
	PRIMARY KEY(session_id, turn_id, ordinal)
);

CREATE INDEX IF NOT EXISTS chat_project_turn_sources_session
	ON chat_project_turn_sources(session_id, turn_id);

CREATE TABLE IF NOT EXISTS session_messages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	session_key TEXT NOT NULL REFERENCES session_meta(session_key) ON DELETE CASCADE,
	role TEXT NOT NULL,
	content TEXT NOT NULL,
	payload_json BLOB NOT NULL
);

CREATE INDEX IF NOT EXISTS session_messages_session_id
	ON session_messages(session_key, id);

CREATE TRIGGER IF NOT EXISTS resource_changes_message_insert
AFTER INSERT ON session_messages BEGIN
	INSERT INTO resource_changes(resource, resource_id, version, changed_at)
	VALUES('session', new.session_key, CAST(new.id AS TEXT), CAST(strftime('%s','now') AS INTEGER) * 1000);
END;

CREATE TRIGGER IF NOT EXISTS resource_changes_message_delete
AFTER DELETE ON session_messages BEGIN
	INSERT INTO resource_changes(resource, resource_id, version, changed_at)
	VALUES('session', old.session_key, 'deleted', CAST(strftime('%s','now') AS INTEGER) * 1000);
END;

CREATE TABLE IF NOT EXISTS session_list_stats (
	session_key TEXT PRIMARY KEY REFERENCES session_meta(session_key) ON DELETE CASCADE,
	row_count INTEGER NOT NULL,
	visible_count INTEGER NOT NULL,
	first_preview_id INTEGER
);

CREATE TABLE IF NOT EXISTS session_aliases (
	alias TEXT PRIMARY KEY,
	session_key TEXT NOT NULL REFERENCES session_meta(session_key) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS session_aliases_session_key
	ON session_aliases(session_key);

CREATE TABLE IF NOT EXISTS usage_daily (
	day TEXT NOT NULL,
	agent_id TEXT NOT NULL DEFAULT '',
	channel TEXT NOT NULL DEFAULT '',
	provider TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL DEFAULT '',
	model_id TEXT NOT NULL DEFAULT '',
	calls INTEGER NOT NULL DEFAULT 0,
	input_tokens INTEGER NOT NULL DEFAULT 0,
	output_tokens INTEGER NOT NULL DEFAULT 0,
	total_tokens INTEGER NOT NULL DEFAULT 0,
	cost_nanos INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY(day, agent_id, channel, provider, model, model_id)
);

CREATE INDEX IF NOT EXISTS usage_daily_day
	ON usage_daily(day);

CREATE TABLE IF NOT EXISTS usage_session (
	session_key TEXT PRIMARY KEY,
	updated_at INTEGER NOT NULL,
	calls INTEGER NOT NULL DEFAULT 0,
	input_tokens INTEGER NOT NULL DEFAULT 0,
	output_tokens INTEGER NOT NULL DEFAULT 0,
	total_tokens INTEGER NOT NULL DEFAULT 0,
	cost_nanos INTEGER NOT NULL DEFAULT 0
);

PRAGMA user_version = 6;
`

// SQLiteStore persists session state in a single SQLite database. Logical
// truncation advances skip_count so the full transcript remains available to
// the UI and branch operations. Deleted pages are left on SQLite's freelist for
// reuse by later writes; Compact deliberately does not run VACUUM.
type SQLiteStore struct {
	db   *sql.DB
	path string
}

var _ Store = (*SQLiteStore)(nil)
var _ usage.Store = (*SQLiteStore)(nil)

func sqliteContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// MessagePage is a stable, id-based page from a session transcript.
type MessagePage struct {
	Messages   []providers.Message
	NextCursor int64
	HasMore    bool
}

// NewSQLiteStore opens or creates sessions.db under dir.
func NewSQLiteStore(dir string) (*SQLiteStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("memory: create sessions directory: %w", err)
	}
	path := filepath.Join(dir, sqliteSessionFilename)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err == nil {
		if err := file.Close(); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("memory: create sessions database: %w", err)
	}
	return openSQLiteStore(path)
}

// OpenSQLiteStore opens an existing sessions.db under dir without creating it.
func OpenSQLiteStore(dir string) (*SQLiteStore, error) {
	path := filepath.Join(dir, sqliteSessionFilename)
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return openSQLiteStore(path)
}

func openSQLiteStore(path string) (*SQLiteStore, error) {
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, fmt.Errorf("memory: secure sessions database: %w", err)
	}
	synchronous := "NORMAL"
	maxIdleConns := 0 // On Windows, idle file handles can prevent workspace maintenance.
	if runtime.GOOS == "linux" {
		// Reuse a connection between gateway polls. Since it keeps the WAL
		// open, sync commits without relying on a checkpoint at last close.
		synchronous = "FULL"
		maxIdleConns = 1
	}
	params := url.Values{
		"_pragma": {
			"busy_timeout(5000)",
			"synchronous(" + synchronous + ")",
			"foreign_keys(1)",
		},
		// Session mutations are read-modify-write operations. Taking the write
		// lock at BeginTx avoids WAL snapshot-upgrade failures under contention.
		"_txlock": {"immediate"},
	}
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	store, err := connectSQLiteStore(path, path+separator+params.Encode(), maxIdleConns)
	if err != nil {
		return nil, err
	}
	info, statErr := os.Stat(path)
	existingNonEmpty := statErr == nil && info.Size() > 0
	if existingNonEmpty {
		version, versionErr := store.readSchemaVersion()
		// A corrupt database must reach initialize so the integrity check
		// reports the actionable failure instead of a schema-version error.
		if versionErr == nil && version < sqliteSchemaVersion {
			unlock, migrationErr := prepareSQLiteMigration(path)
			if migrationErr != nil {
				_ = store.Close()
				return nil, migrationErr
			}
			defer unlock()
		}
	}
	if err := store.initialize(); err != nil {
		_ = store.Close()
		return nil, err
	}
	return store, nil
}

func (s *SQLiteStore) readSchemaVersion() (int, error) {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	return version, nil
}

// prepareSQLiteMigration serializes schema upgrades and creates a consistent
// backup before any DDL runs. The caller re-checks the version after acquiring
// the lock, so concurrent openers never migrate the same database twice.
func prepareSQLiteMigration(path string) (func(), error) {
	lock, err := fileutil.AcquireFileLock(path + ".migration.lock")
	if err != nil {
		return nil, fmt.Errorf("memory: lock sessions migration: %w", err)
	}
	unlock := func() { _ = lock.Unlock() }

	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		unlock()
		return nil, fmt.Errorf("memory: open sessions for migration check: %w", err)
	}
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		_ = db.Close()
		unlock()
		return nil, fmt.Errorf("memory: recheck sessions schema version: %w", err)
	}
	if err := db.Close(); err != nil {
		unlock()
		return nil, fmt.Errorf("memory: close sessions migration check: %w", err)
	}
	if version >= sqliteSchemaVersion {
		return unlock, nil
	}

	backup := path + ".before-migration-" + time.Now().UTC().Format("20060102T150405.000000000Z")
	if _, err := BackupSQLite(context.Background(), path, backup); err != nil {
		unlock()
		return nil, fmt.Errorf("memory: backup sessions before migration %d→%d: %w", version, sqliteSchemaVersion, err)
	}
	return unlock, nil
}

// OpenSQLiteStoreReadOnly reads an existing store without running startup checks
// or taking a write lock to initialize the schema on each page request.
func OpenSQLiteStoreReadOnly(dir string) (*SQLiteStore, error) {
	path := filepath.Join(dir, sqliteSessionFilename)
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	dsn, err := sqliteFileDSN(path, url.Values{
		"mode":    {"ro"},
		"_pragma": {"busy_timeout(5000)"},
	})
	if err != nil {
		return nil, err
	}
	return connectSQLiteStore(path, dsn, 0)
}

func sqliteFileDSN(path string, params url.Values) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	uriPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	uri := url.URL{Scheme: "file", Path: uriPath, RawQuery: params.Encode()}
	return uri.String(), nil
}

func connectSQLiteStore(path, dsn string, maxIdleConns int) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("memory: open sessions database: %w", err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(maxIdleConns)

	return &SQLiteStore{db: db, path: path}, nil
}

var sqliteInitMu sync.Mutex

func (s *SQLiteStore) initialize() error {
	sqliteInitMu.Lock()
	defer sqliteInitMu.Unlock()
	rows, err := s.db.Query("PRAGMA quick_check(1)")
	if err != nil {
		return fmt.Errorf("memory: sessions database integrity check failed: %w", err)
	}
	var integrityMessages []string
	for rows.Next() {
		var message string
		if err := rows.Scan(&message); err != nil {
			rows.Close()
			return fmt.Errorf("memory: scan sessions database quick check: %w", err)
		}
		integrityMessages = append(integrityMessages, message)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("memory: close sessions database quick check: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("memory: iterate sessions database quick check: %w", err)
	}
	if len(integrityMessages) != 1 || !strings.EqualFold(strings.TrimSpace(integrityMessages[0]), "ok") {
		return fmt.Errorf("memory: sessions database integrity check failed: %s", strings.Join(integrityMessages, "; "))
	}
	var mode string
	if err := s.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		return fmt.Errorf("memory: read sessions journal mode: %w", err)
	}
	if !strings.EqualFold(mode, "wal") {
		deadline := time.Now().Add(5 * time.Second)
		for {
			_, err := s.db.Exec("PRAGMA journal_mode = WAL")
			if err == nil {
				break
			}
			var sqliteErr *sqlite.Error
			if !errors.As(err, &sqliteErr) || (sqliteErr.Code()&0xff != 5 && sqliteErr.Code()&0xff != 6) || time.Now().After(deadline) {
				return fmt.Errorf("memory: enable sessions WAL: %w", err)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("memory: begin sessions schema transaction: %w", err)
	}
	defer tx.Rollback()
	var schemaVersion int
	if err := tx.QueryRow("PRAGMA user_version").Scan(&schemaVersion); err != nil {
		return err
	}
	if _, err := tx.Exec(sqliteSessionSchema); err != nil {
		return fmt.Errorf("memory: initialize sessions schema: %w", err)
	}
	if err := initializeDeliverySchedule(tx, schemaVersion); err != nil {
		return fmt.Errorf("memory: initialize delivery schedule: %w", err)
	}
	if schemaVersion < 5 {
		if err := backfillSessionListStats(tx); err != nil {
			return fmt.Errorf("memory: initialize session list statistics: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("memory: commit sessions schema: %w", err)
	}
	return nil
}

func (s *SQLiteStore) DBPath() string { return s.path }
