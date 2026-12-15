package delegation

import (
	"context"
	"errors"
	"path/filepath"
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
