package delegation

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestService(t *testing.T) (*Service, *SQLiteStore) {
	t.Helper()
	store, err := Open(filepath.Dir(filepath.Join(t.TempDir(), "workspace", "sessions.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	service := New(store)
	if err := service.SetController(context.Background(), "control"); err != nil {
		t.Fatal(err)
	}
	if err := service.Attach(context.Background(), "control", "target", "Target chat"); err != nil {
		t.Fatal(err)
	}
	return service, store
}

func TestTaskIdempotencyAndBufferedResult(t *testing.T) {
	service, store := newTestService(t)
	ctx := context.Background()
	req := CreateRequest{Controller: "control", Target: "target", Instruction: "write the report", IdempotencyKey: "click-1"}
	first, err := service.Create(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.Create(ctx, req)
	if err != nil || second.ID != first.ID {
		t.Fatalf("duplicate task = %#v, %v", second, err)
	}
	claimed, err := service.Claim(ctx, "worker")
	if err != nil || claimed == nil || claimed.ID != first.ID {
		t.Fatalf("claimed = %#v, %v", claimed, err)
	}
	// Claiming is durable. Another worker must not submit the instruction again,
	// since a target tool may already have changed external state.
	if again, err := service.Claim(ctx, "other-worker"); err != nil || again != nil {
		t.Fatalf("claimed running task again: %#v, %v", again, err)
	}
	finished, err := service.Finish(ctx, FinishRequest{ID: first.ID, State: StateAwaitingController, Result: "report.md is ready", Worker: "worker"})
	if err != nil || finished.State != StateAwaitingController || finished.Result == "" {
		t.Fatalf("finished = %#v, %v", finished, err)
	}
	_ = store
}

func TestUserTakeoverRevokesFutureWork(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	task, err := service.Create(ctx, CreateRequest{Controller: "control", Target: "target", Instruction: "continue"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := service.Takeover(ctx, "control", "target", task.Version)
	if err != nil || got.State != StateStopped {
		t.Fatalf("takeover = %#v, %v", got, err)
	}
	if _, err = service.Create(ctx, CreateRequest{Controller: "control", Target: "target", Instruction: "resume without consent"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("create after takeover error = %v", err)
	}
}

func TestOnlyRegisteredControllerCanCreate(t *testing.T) {
	service, _ := newTestService(t)
	_, err := service.Create(context.Background(), CreateRequest{Controller: "ordinary", Target: "target", Instruction: "do work"})
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("error = %v", err)
	}
}

func TestUserMessageSuspendsLinkUntilResume(t *testing.T) {
	service, _ := newTestService(t)
	ctx := context.Background()
	task, err := service.Create(ctx, CreateRequest{Controller: "control", Target: "target", Instruction: "first"})
	if err != nil {
		t.Fatal(err)
	}
	if err = service.InterruptForUser(ctx, "target"); err != nil {
		t.Fatal(err)
	}
	if claimed, err := service.Claim(ctx, "worker"); err != nil || claimed != nil {
		t.Fatalf("suspended target was claimed: %#v, %v", claimed, err)
	}
	if _, err = service.Create(ctx, CreateRequest{Controller: "control", Target: "target", Instruction: "must wait"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("create while suspended error = %v", err)
	}
	paused, err := service.Get(ctx, task.ID)
	if err != nil || paused.State != StatePaused {
		t.Fatalf("paused task = %#v, %v", paused, err)
	}
	if _, err = service.Action(ctx, task.ID, "resume", paused.Version); err != nil {
		t.Fatal(err)
	}
	followup, err := service.Create(ctx, CreateRequest{Controller: "control", Target: "target", Instruction: "follow up"})
	if err != nil || followup.State != StateQueued {
		t.Fatalf("follow-up after resume = %#v, %v", followup, err)
	}
}

func TestCancelStopsTheRunningTargetTurn(t *testing.T) {
	service, _ := newTestService(t)
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	task, err := service.Create(ctx, CreateRequest{Controller: "control", Target: "target", Instruction: "long work"})
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	worker := NewWorker(service, "test", func(ctx context.Context, _ Task) Execution {
		close(started)
		<-ctx.Done()
		return Execution{}
	}, nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.RunOnce(ctx)
	}()
	<-started
	current, err := service.Get(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.Action(ctx, task.ID, "cancel", current.Version); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("worker did not stop after cancel")
	}
	finished, err := service.Get(context.Background(), task.ID)
	if err != nil || finished.State != StateStopped {
		t.Fatalf("finished = %#v, %v", finished, err)
	}
}

func TestChannelWorkCreatesIsolatedTargetWithoutControllerLink(t *testing.T) {
	service, store := newTestService(t)
	ctx := context.Background()
	task, err := service.Create(ctx, CreateRequest{
		Controller: "channel-main", OriginSession: "channel-main",
		OriginChannel: "telegram", OriginChatID: "chat-1", Bot: "support",
		AllowedBots: []string{"support"}, Instruction: "inspect the report",
	})
	if err != nil {
		t.Fatal(err)
	}
	if task.Target != "agent:support:work:"+task.ID {
		t.Fatalf("target = %q, want an isolated work conversation", task.Target)
	}
	claimed, err := store.Claim(ctx, "worker")
	if err != nil || claimed == nil || claimed.ID != task.ID {
		t.Fatalf("claim channel work = %#v, %v", claimed, err)
	}
	if _, err = service.Create(ctx, CreateRequest{
		Controller: "channel-main", Target: "existing-private-chat",
		OriginChannel: "telegram", Bot: "support", Instruction: "read it",
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("existing target error = %v, want invalid", err)
	}
	if _, err = service.Create(ctx, CreateRequest{
		Controller: "channel-main", OriginChannel: "telegram",
		Bot: "other", AllowedBots: []string{"support"}, Instruction: "escalate",
	}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("disallowed bot error = %v, want forbidden", err)
	}
}

func TestRetryRequeuesUnresolvedTask(t *testing.T) {
	service, store := newTestService(t)
	ctx := context.Background()
	task, err := service.Create(ctx, CreateRequest{Controller: "control", Target: "target", Instruction: "retry me"})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := store.Claim(ctx, "worker-1")
	if err != nil || claimed == nil {
		t.Fatalf("claim = %#v, %v", claimed, err)
	}
	finished, err := store.Finish(ctx, FinishRequest{ID: task.ID, State: StateWaitingUser, Error: "policy changed", Worker: "worker-1"})
	if err != nil {
		t.Fatal(err)
	}
	retried, err := service.Action(ctx, task.ID, "retry", finished.Version)
	if err != nil {
		t.Fatal(err)
	}
	if retried.State != StateQueued || retried.Error != "" || retried.CancelRequested {
		t.Fatalf("retried = %#v", retried)
	}
	again, err := store.Claim(ctx, "worker-2")
	if err != nil || again == nil || again.ID != task.ID {
		t.Fatalf("claim after retry = %#v, %v", again, err)
	}
}

func TestPausedQueuedTaskResumesQueued(t *testing.T) {
	service, store := newTestService(t)
	ctx := context.Background()
	task, err := service.Create(ctx, CreateRequest{Controller: "control", Target: "target", Instruction: "run later"})
	if err != nil {
		t.Fatal(err)
	}
	paused, err := service.Action(ctx, task.ID, "pause", task.Version)
	if err != nil || paused.State != StatePaused {
		t.Fatalf("paused = %#v, %v", paused, err)
	}
	resumed, err := service.Action(ctx, task.ID, "resume", paused.Version)
	if err != nil || resumed.State != StateQueued {
		t.Fatalf("resumed = %#v, %v", resumed, err)
	}
	claimed, err := store.Claim(ctx, "worker")
	if err != nil || claimed == nil || claimed.ID != task.ID {
		t.Fatalf("claimed = %#v, %v", claimed, err)
	}
}

func TestOpenBacksUpBeforeDelegationMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`
		CREATE TABLE delegation_tasks (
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
		INSERT INTO delegation_tasks(id, controller_key, target_key, instruction, state, version, created_at, updated_at)
		VALUES('old-task', 'control', 'target', 'kept work', 'awaiting_controller', 1, 1, 1);
	`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	task, err := store.Get(context.Background(), "old-task")
	if err != nil || task.Instruction != "kept work" {
		t.Fatalf("migrated task = %#v, %v", task, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	foundBackup := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "sessions.db.before-migration-") {
			foundBackup = true
			break
		}
	}
	if !foundBackup {
		t.Fatalf("delegation migration backup not found in %v", entries)
	}
}

func TestOpenFailurePreservesCorruptDatabase(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.db")
	original := []byte("not a sqlite database")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir); err == nil {
		t.Fatal("expected corrupt database to fail")
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(original) {
		t.Fatalf("failed migration changed the database: got %q", after)
	}
}
