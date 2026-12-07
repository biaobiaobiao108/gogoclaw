package tools

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSessionManager_AddGet(t *testing.T) {
	sm := NewSessionManager()
	t.Cleanup(sm.Stop)
	session := &ProcessSession{
		ID:        "test-1",
		Command:   "echo hello",
		Status:    "running",
		StartTime: 1000,
	}

	sm.Add(session)

	got, err := sm.Get("test-1")
	require.NoError(t, err)
	require.Equal(t, "test-1", got.ID)
}

func TestSessionManager_Remove(t *testing.T) {
	sm := NewSessionManager()
	t.Cleanup(sm.Stop)
	session := &ProcessSession{
		ID:        "test-1",
		Command:   "echo hello",
		Status:    "running",
		StartTime: 1000,
	}
	sm.Add(session)
	sm.Remove("test-1")

	_, err := sm.Get("test-1")
	require.ErrorIs(t, err, ErrSessionNotFound)
}

func TestSessionManager_List(t *testing.T) {
	sm := NewSessionManager()
	t.Cleanup(sm.Stop)
	sm.Add(&ProcessSession{
		ID:        "test-1",
		Command:   "echo hello",
		Status:    "running",
		StartTime: 1000,
	})
	sm.Add(&ProcessSession{
		ID:        "test-2",
		Command:   "echo world",
		Status:    "running",
		StartTime: 1001,
	})
	sm.Add(&ProcessSession{
		ID:        "test-3",
		Command:   "echo done",
		Status:    "done",
		StartTime: 1002,
	})

	sessions := sm.List()
	require.Len(t, sessions, 3)

	ids := make(map[string]bool)
	for _, s := range sessions {
		ids[s.ID] = true
	}
	require.True(t, ids["test-1"])
	require.True(t, ids["test-2"])
	require.True(t, ids["test-3"])
}

func TestSessionManager_CleanupUsesCompletionTime(t *testing.T) {
	sm := NewSessionManager()
	t.Cleanup(sm.Stop)

	now := time.Now()
	sm.Add(&ProcessSession{
		ID:        "running",
		Status:    "running",
		StartTime: now.Add(-2 * time.Hour).Unix(),
	})
	sm.Add(&ProcessSession{
		ID:        "recently-done",
		Status:    "done",
		StartTime: now.Add(-2 * time.Hour).Unix(),
		doneTime:  now.Add(-5 * time.Minute).Unix(),
	})
	sm.Add(&ProcessSession{
		ID:        "stale-done",
		Status:    "done",
		StartTime: now.Add(-10 * time.Minute).Unix(),
		doneTime:  now.Add(-31 * time.Minute).Unix(),
	})

	sm.cleanupOldSessions()

	for _, id := range []string{"running", "recently-done"} {
		if _, err := sm.Get(id); err != nil {
			t.Fatalf("session %q should remain: %v", id, err)
		}
	}
	if _, err := sm.Get("stale-done"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("stale completed session should be removed, got %v", err)
	}
}

func TestProcessSession_IsDone(t *testing.T) {
	session := &ProcessSession{Status: "running"}
	require.False(t, session.IsDone())

	session.Status = "done"
	require.True(t, session.IsDone())

	session.Status = "exited"
	require.True(t, session.IsDone())
}

func TestProcessSession_ToSessionInfo(t *testing.T) {
	session := &ProcessSession{
		ID:        "test-1",
		PID:       12345,
		Command:   "echo hello",
		Status:    "running",
		StartTime: 1000,
	}

	info := session.ToSessionInfo()
	require.Equal(t, "test-1", info.ID)
	require.Equal(t, "echo hello", info.Command)
	require.Equal(t, "running", info.Status)
	require.Equal(t, 12345, info.PID)
	require.Equal(t, int64(1000), info.StartedAt)
}

type blockingWriteCloser struct {
	started chan struct{}
	release chan struct{}
}

func (w *blockingWriteCloser) Write(p []byte) (int, error) {
	close(w.started)
	<-w.release
	return len(p), nil
}

func (*blockingWriteCloser) Close() error { return nil }

var _ io.WriteCloser = (*blockingWriteCloser)(nil)

func TestProcessSession_BlockingWriteDoesNotBlockStatus(t *testing.T) {
	writer := &blockingWriteCloser{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	session := &ProcessSession{
		ID:           "blocked-write",
		Status:       "running",
		PID:          12345,
		stdinWriter:  writer,
		outputBuffer: nil,
	}

	writeDone := make(chan error, 1)
	go func() {
		writeDone <- session.Write("input")
	}()
	select {
	case <-writer.started:
	case <-time.After(time.Second):
		t.Fatal("write did not start")
	}

	statusDone := make(chan string, 1)
	go func() {
		statusDone <- session.GetStatus()
	}()
	select {
	case status := <-statusDone:
		require.Equal(t, "running", status)
	case <-time.After(200 * time.Millisecond):
		t.Fatal("status query blocked behind stdin write")
	}

	close(writer.release)
	require.NoError(t, <-writeDone)
}

func TestProcessSessionSetDoneExitCodes(t *testing.T) {
	for _, tc := range []struct {
		reason     string
		code, want int
	}{{"exited", 0, 0}, {"failed", 42, 42}, {"timeout", 42, -1}} {
		t.Run(tc.reason, func(t *testing.T) {
			s := &ProcessSession{Status: "running"}
			s.setDone(tc.code, tc.reason)
			if got := s.GetExitCode(); got != tc.want {
				t.Fatalf("exit code = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestProcessSessionKillDoesNotBlockStatusAndSerializesCompletion(t *testing.T) {
	s := &ProcessSession{Status: "running", PID: 123}
	entered, release, killed, finalized := make(chan struct{}), make(chan struct{}), make(chan error, 1), make(chan struct{})
	go func() { killed <- s.killReason("timeout", func(int) error { close(entered); <-release; return nil }) }()
	<-entered
	status := make(chan string, 1)
	go func() { status <- s.GetStatus() }()
	select {
	case got := <-status:
		if got != "running" {
			t.Fatal(got)
		}
	case <-time.After(time.Second):
		t.Fatal("status blocked by kill")
	}
	go func() { s.setDone(0, "exited"); close(finalized) }()
	select {
	case <-finalized:
		t.Fatal("completion raced with termination")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if err := <-killed; err != nil {
		t.Fatal(err)
	}
	<-finalized
	if s.GetExitCode() != -1 || s.GetTerminationReason() != "timeout" {
		t.Fatalf("unexpected completion: %d %s", s.GetExitCode(), s.GetTerminationReason())
	}
}

func TestProcessSessionKillFailurePreservesRunningState(t *testing.T) {
	s := &ProcessSession{Status: "running", PID: 123}
	err := s.killReason("killed", func(int) error { return errors.New("kill failed") })
	if err == nil || s.GetStatus() != "running" || s.GetTerminationReason() != "" {
		t.Fatalf("failure not preserved: %v, %+v", err, s)
	}
}

func TestProcessSessionExitedBeforeTimeout(t *testing.T) {
	s := &ProcessSession{Status: "running", PID: 123}
	if err := s.killReason("timeout", func(int) error { return ErrProcessExited }); !errors.Is(err, ErrProcessExited) {
		t.Fatalf("error = %v", err)
	}
	s.setDone(0, "exited")
	if s.GetExitCode() != 0 || s.GetTerminationReason() != "exited" {
		t.Fatalf("unexpected result: %d %s", s.GetExitCode(), s.GetTerminationReason())
	}
}

func TestProcessSessionFirstTerminationReasonWins(t *testing.T) {
	s := &ProcessSession{Status: "running", PID: 123}
	kill := func(int) error { return nil }
	if err := s.killReason("timeout", kill); err != nil {
		t.Fatal(err)
	}
	if err := s.killReason("shutdown", kill); err != nil {
		t.Fatal(err)
	}
	s.setDone(0, "exited")
	if s.GetTerminationReason() != "timeout" || s.GetExitCode() != -1 {
		t.Fatalf("unexpected result: %d %s", s.GetExitCode(), s.GetTerminationReason())
	}
}
