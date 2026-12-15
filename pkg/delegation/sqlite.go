// GoGoClaw - Ultra-lightweight personal AI agent
// License: MIT

package delegation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS delegation_controllers (
	session_key TEXT PRIMARY KEY,
	created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS delegation_links (
	controller_key TEXT NOT NULL,
	target_key TEXT NOT NULL,
	label TEXT NOT NULL DEFAULT '',
	active INTEGER NOT NULL DEFAULT 1,
	updated_at INTEGER NOT NULL,
	PRIMARY KEY(controller_key, target_key)
);
CREATE TABLE IF NOT EXISTS delegation_tasks (
	id TEXT PRIMARY KEY,
	controller_key TEXT NOT NULL,
	target_key TEXT NOT NULL,
	instruction TEXT NOT NULL,
	state TEXT NOT NULL,
	result TEXT NOT NULL DEFAULT '',
	error TEXT NOT NULL DEFAULT '',
	idempotency_key TEXT NOT NULL DEFAULT '',
	pause_requested INTEGER NOT NULL DEFAULT 0,
	cancel_requested INTEGER NOT NULL DEFAULT 0,
	revoked INTEGER NOT NULL DEFAULT 0,
	depth INTEGER NOT NULL DEFAULT 0,
	worker TEXT NOT NULL DEFAULT '',
	version INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS delegation_tasks_idempotency
	ON delegation_tasks(controller_key, idempotency_key) WHERE idempotency_key != '';
CREATE INDEX IF NOT EXISTS delegation_tasks_controller
	ON delegation_tasks(controller_key, updated_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS delegation_tasks_target
	ON delegation_tasks(target_key, updated_at DESC, id DESC);
CREATE INDEX IF NOT EXISTS delegation_tasks_queue
	ON delegation_tasks(state, created_at, id);
CREATE TABLE IF NOT EXISTS delegation_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	task_id TEXT NOT NULL,
	kind TEXT NOT NULL,
	payload TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS delegation_events_task ON delegation_events(task_id, id);
`

type SQLiteStore struct{ db *sql.DB }

// Open opens the canonical sessions database. It deliberately does not own the
// database file or add foreign keys to session rows: reports already delivered
// to the controller remain readable after a target conversation is deleted.
func Open(dir string) (*SQLiteStore, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "sessions.db")
	params := url.Values{
		"_pragma": {"busy_timeout(5000)", "synchronous(NORMAL)", "foreign_keys(1)"},
		"_txlock": {"immediate"},
	}
	db, err := sql.Open("sqlite", path+"?"+params.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("delegation schema: %w", err)
	}
	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Close() error { return s.db.Close() }

func unixMillis(t time.Time) int64 { return t.UTC().UnixMilli() }
func fromMillis(v int64) time.Time { return time.UnixMilli(v).UTC() }

func (s *SQLiteStore) SetController(ctx context.Context, key string) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO delegation_controllers(session_key, created_at) VALUES(?, ?)`, key, unixMillis(time.Now()))
	return err
}

func (s *SQLiteStore) IsController(ctx context.Context, key string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM delegation_controllers WHERE session_key = ?`, key).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (s *SQLiteStore) Attach(ctx context.Context, controller, target, label string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO delegation_links(controller_key, target_key, label, active, updated_at) VALUES(?, ?, ?, 1, ?)
		ON CONFLICT(controller_key, target_key) DO UPDATE SET label = excluded.label, active = 1, updated_at = excluded.updated_at`, controller, target, label, unixMillis(time.Now()))
	return err
}

func (s *SQLiteStore) ListTargets(ctx context.Context, controller string) ([]Target, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT target_key, label FROM delegation_links WHERE controller_key = ? AND active = 1 ORDER BY label COLLATE NOCASE, target_key`, controller)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Target{}
	for rows.Next() {
		var target Target
		if err = rows.Scan(&target.Key, &target.Label); err != nil {
			return nil, err
		}
		items = append(items, target)
	}
	return items, rows.Err()
}

func (s *SQLiteStore) Create(ctx context.Context, task Task, idempotency string) (Task, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, false, err
	}
	defer tx.Rollback()
	if idempotency != "" {
		var existing string
		err = tx.QueryRowContext(ctx, `SELECT id FROM delegation_tasks WHERE controller_key = ? AND idempotency_key = ?`, task.Controller, idempotency).Scan(&existing)
		if err == nil {
			found, getErr := taskByID(ctx, tx, existing)
			return found, false, getErr
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Task{}, false, err
		}
	} else {
		var existing string
		err = tx.QueryRowContext(ctx, `SELECT id FROM delegation_tasks
			WHERE controller_key = ? AND target_key = ? AND instruction = ? AND revoked = 0
			AND state IN ('queued','running','awaiting_controller','waiting_user','paused')
			ORDER BY updated_at DESC, id DESC LIMIT 1`, task.Controller, task.Target, task.Instruction).Scan(&existing)
		if err == nil {
			found, getErr := taskByID(ctx, tx, existing)
			return found, false, getErr
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return Task{}, false, err
		}
	}
	var active int
	if err = tx.QueryRowContext(ctx, `SELECT active FROM delegation_links WHERE controller_key = ? AND target_key = ?`, task.Controller, task.Target).Scan(&active); errors.Is(err, sql.ErrNoRows) || active == 0 {
		return Task{}, false, ErrForbidden
	} else if err != nil {
		return Task{}, false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO delegation_tasks(id, controller_key, target_key, instruction, state, idempotency_key, depth, version, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, task.ID, task.Controller, task.Target, task.Instruction, task.State, idempotency, task.Depth, task.Version, unixMillis(task.CreatedAt), unixMillis(task.UpdatedAt))
	if err != nil {
		return Task{}, false, err
	}
	if err = addEvent(ctx, tx, task.ID, "queued", "", task.CreatedAt); err != nil {
		return Task{}, false, err
	}
	if err = tx.Commit(); err != nil {
		return Task{}, false, err
	}
	return task, true, nil
}

func scanTask(scanner interface{ Scan(...any) error }) (Task, error) {
	var t Task
	var state string
	var created, updated int64
	var pause, cancel int
	var revoked int
	err := scanner.Scan(&t.ID, &t.Controller, &t.Target, &t.Instruction, &state, &t.Result, &t.Error, &pause, &cancel, &revoked, &t.Depth, &t.Version, &created, &updated)
	t.State = State(state)
	t.PauseRequested, t.CancelRequested = pause != 0, cancel != 0
	t.Revoked = revoked != 0
	t.CreatedAt, t.UpdatedAt = fromMillis(created), fromMillis(updated)
	return t, err
}

const taskColumns = `id, controller_key, target_key, instruction, state, result, error, pause_requested, cancel_requested, revoked, depth, version, created_at, updated_at`

func taskByID(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (Task, error) {
	t, err := scanTask(q.QueryRowContext(ctx, `SELECT `+taskColumns+` FROM delegation_tasks WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, ErrNotFound
	}
	return t, err
}

func (s *SQLiteStore) Get(ctx context.Context, id string) (Task, error) {
	return taskByID(ctx, s.db, id)
}

func (s *SQLiteStore) List(ctx context.Context, f Filter) ([]Task, error) {
	where := []string{"1 = 1"}
	args := []any{}
	if f.Controller != "" {
		where = append(where, "controller_key = ?")
		args = append(args, f.Controller)
	}
	if f.Target != "" {
		where = append(where, "target_key = ?")
		args = append(args, f.Target)
	}
	if f.NeedUser {
		where = append(where, "state IN ('waiting_user','failed')")
	}
	args = append(args, f.Limit)
	rows, err := s.db.QueryContext(ctx, `SELECT `+taskColumns+` FROM delegation_tasks WHERE `+strings.Join(where, " AND ")+` ORDER BY updated_at DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

func (s *SQLiteStore) Events(ctx context.Context, id string, after int64) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, task_id, kind, payload, created_at FROM delegation_events WHERE task_id = ? AND id > ? ORDER BY id`, id, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Event{}
	for rows.Next() {
		var e Event
		var at int64
		if err = rows.Scan(&e.ID, &e.TaskID, &e.Kind, &e.Payload, &at); err != nil {
			return nil, err
		}
		e.CreatedAt = fromMillis(at)
		items = append(items, e)
	}
	return items, rows.Err()
}

func addEvent(ctx context.Context, tx *sql.Tx, id, kind, payload string, at time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO delegation_events(task_id, kind, payload, created_at) VALUES(?, ?, ?, ?)`, id, kind, payload, unixMillis(at))
	return err
}

func (s *SQLiteStore) Action(ctx context.Context, id, action string, version int64, actor string) (Task, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	t, err := taskByID(ctx, tx, id)
	if err != nil {
		return Task{}, err
	}
	if t.Version != version {
		return Task{}, ErrVersion
	}
	next := t.State
	pause, cancel := 0, 0
	switch action {
	case "pause":
		switch t.State {
		case StateQueued, StateAwaitingController, StateWaitingUser:
			next = StatePaused
		case StateRunning:
			pause, next = 1, t.State
		default:
			return Task{}, ErrNotReady
		}
	case "resume":
		if t.State != StatePaused {
			return Task{}, ErrNotReady
		}
		next = StateAwaitingController
	case "cancel":
		if t.State == StateCompleted || t.State == StateFailed || t.State == StateStopped {
			return Task{}, ErrNotReady
		}
		if t.State == StateRunning {
			cancel, next = 1, t.State
		} else {
			next = StateStopped
		}
	}
	now := time.Now().UTC()
	_, err = tx.ExecContext(ctx, `UPDATE delegation_tasks SET state = ?, pause_requested = ?, cancel_requested = ?, version = version + 1, updated_at = ? WHERE id = ?`, next, pause, cancel, unixMillis(now), id)
	if err != nil {
		return Task{}, err
	}
	if err = addEvent(ctx, tx, id, action, actor, now); err != nil {
		return Task{}, err
	}
	if action == "resume" {
		if _, err = tx.ExecContext(ctx, `UPDATE delegation_links SET active = 1, updated_at = ? WHERE controller_key = ? AND target_key = ?`, unixMillis(now), t.Controller, t.Target); err != nil {
			return Task{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Task{}, err
	}
	t.State, t.PauseRequested, t.CancelRequested = next, pause != 0, cancel != 0
	t.Version++
	t.UpdatedAt = now
	return t, nil
}

func (s *SQLiteStore) Takeover(ctx context.Context, controller, target string, version int64, actor string) (Task, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	var id string
	if err = tx.QueryRowContext(ctx, `SELECT id FROM delegation_tasks WHERE controller_key = ? AND target_key = ? AND version = ? ORDER BY updated_at DESC, id DESC LIMIT 1`, controller, target, version).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Task{}, ErrVersion
		}
		return Task{}, err
	}
	now := time.Now().UTC()
	if _, err = tx.ExecContext(ctx, `UPDATE delegation_links SET active = 0, updated_at = ? WHERE controller_key = ? AND target_key = ?`, unixMillis(now), controller, target); err != nil {
		return Task{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE delegation_tasks SET state = CASE WHEN state = 'running' THEN state ELSE 'stopped' END,
		revoked = CASE WHEN state = 'running' THEN 1 ELSE revoked END, version = version + 1, updated_at = ?
		WHERE controller_key = ? AND target_key = ? AND state NOT IN ('completed','failed','stopped')`, unixMillis(now), controller, target); err != nil {
		return Task{}, err
	}
	if err = addEvent(ctx, tx, id, "takeover", actor, now); err != nil {
		return Task{}, err
	}
	if err = tx.Commit(); err != nil {
		return Task{}, err
	}
	return taskByID(ctx, s.db, id)
}

func (s *SQLiteStore) InterruptTarget(ctx context.Context, target, actor string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id, state FROM delegation_tasks
		WHERE target_key = ? AND state IN ('queued','running','awaiting_controller')`, target)
	if err != nil {
		return err
	}
	type item struct{ id, state string }
	var pending []item
	for rows.Next() {
		var value item
		if err = rows.Scan(&value.id, &value.state); err != nil {
			rows.Close()
			return err
		}
		pending = append(pending, value)
	}
	if err = rows.Close(); err != nil {
		return err
	}
	if len(pending) == 0 {
		return tx.Commit()
	}
	now := time.Now().UTC()
	if _, err = tx.ExecContext(ctx, `UPDATE delegation_links SET active = 0, updated_at = ? WHERE target_key = ? AND active = 1`, unixMillis(now), target); err != nil {
		return err
	}
	for _, value := range pending {
		if value.state == "running" {
			_, err = tx.ExecContext(ctx, `UPDATE delegation_tasks SET pause_requested = 1, version = version + 1, updated_at = ? WHERE id = ?`, unixMillis(now), value.id)
		} else {
			_, err = tx.ExecContext(ctx, `UPDATE delegation_tasks SET state = 'paused', version = version + 1, updated_at = ? WHERE id = ?`, unixMillis(now), value.id)
		}
		if err != nil {
			return err
		}
		if err = addEvent(ctx, tx, value.id, "waiting_user", actor, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) Claim(ctx context.Context, worker string) (*Task, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var id string
	err = tx.QueryRowContext(ctx, `SELECT t.id FROM delegation_tasks t
		JOIN delegation_links l ON l.controller_key = t.controller_key AND l.target_key = t.target_key AND l.active = 1
		WHERE t.state = 'queued' AND NOT EXISTS (
			SELECT 1 FROM delegation_tasks running WHERE running.target_key = t.target_key AND running.state = 'running'
		) ORDER BY t.created_at, t.id LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if _, err = tx.ExecContext(ctx, `UPDATE delegation_tasks SET state = 'running', worker = ?, version = version + 1, updated_at = ? WHERE id = ?`, worker, unixMillis(now), id); err != nil {
		return nil, err
	}
	if err = addEvent(ctx, tx, id, "started", worker, now); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	t, err := taskByID(ctx, s.db, id)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *SQLiteStore) Finish(ctx context.Context, req FinishRequest) (Task, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, err
	}
	defer tx.Rollback()
	t, err := taskByID(ctx, tx, req.ID)
	if err != nil {
		return Task{}, err
	}
	if t.State != StateRunning {
		return Task{}, ErrNotReady
	}
	state := req.State
	if t.CancelRequested {
		state = StateStopped
	} else if t.Revoked {
		state = StateStopped
	} else if t.PauseRequested {
		state = StatePaused
	}
	if state != StateAwaitingController && state != StateWaitingUser && state != StateFailed && state != StateStopped {
		return Task{}, ErrInvalid
	}
	now := time.Now().UTC()
	if _, err = tx.ExecContext(ctx, `UPDATE delegation_tasks SET state = ?, result = ?, error = ?, version = version + 1, updated_at = ?, worker = '' WHERE id = ?`, state, req.Result, req.Error, unixMillis(now), req.ID); err != nil {
		return Task{}, err
	}
	if err = addEvent(ctx, tx, req.ID, "finished", string(state), now); err != nil {
		return Task{}, err
	}
	if err = tx.Commit(); err != nil {
		return Task{}, err
	}
	t.State, t.Result, t.Error, t.UpdatedAt = state, req.Result, req.Error, now
	t.Version++
	return t, nil
}

func (s *SQLiteStore) RecoverRunning(ctx context.Context, reason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT id FROM delegation_tasks WHERE state = 'running'`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err = rows.Close(); err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, id := range ids {
		if _, err = tx.ExecContext(ctx, `UPDATE delegation_tasks SET state = 'waiting_user', error = ?, version = version + 1, updated_at = ?, worker = '' WHERE id = ?`, reason, unixMillis(now), id); err != nil {
			return err
		}
		if err = addEvent(ctx, tx, id, "interrupted", reason, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) CancelRequested(ctx context.Context, id string) (bool, error) {
	var requested int
	err := s.db.QueryRowContext(ctx, `SELECT cancel_requested FROM delegation_tasks WHERE id = ?`, id).Scan(&requested)
	return requested != 0, err
}

func (s *SQLiteStore) Release(ctx context.Context, id, worker string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE delegation_tasks SET state = 'queued', worker = '', updated_at = ?
		WHERE id = ? AND state = 'running' AND worker = ? AND cancel_requested = 0 AND pause_requested = 0 AND revoked = 0`, unixMillis(time.Now()), id, worker)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		return ErrNotReady
	}
	return nil
}
