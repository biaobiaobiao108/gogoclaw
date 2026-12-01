package cron

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
	"time"
)

func TestCronRestartPreservesNextRunAndReleasesStore(t *testing.T) {
	cs := NewCronService(t.TempDir(), nil)
	job, err := cs.AddJob("periodic", CronSchedule{Kind: "every", EveryMS: int64Ptr(60000)}, "hello", "cli", "direct")
	if err != nil {
		t.Fatal(err)
	}
	before := *job.State.NextRunAtMS
	// Move the wall clock past the original scheduling instant.
	time.Sleep(10 * time.Millisecond)
	if err := cs.Start(); err != nil {
		t.Fatal(err)
	}
	db := cs.db
	defer cs.Stop()
	after, ok := cs.GetJob(job.ID)
	if !ok || after.State.NextRunAtMS == nil || *after.State.NextRunAtMS != before {
		t.Fatalf("start changed persisted schedule: %+v", after)
	}
	cs.Stop()
	if _, err := db.GetSessionMeta(context.Background(), "unused"); err == nil {
		t.Fatal("stopped Cron service still has an open SQLite store")
	}
}

func TestSaveStore_FilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file permission bits are not enforced on Windows")
	}

	tmpDir := t.TempDir()
	storePath := filepath.Join(tmpDir, "cron", "jobs.json")

	cs := NewCronService(storePath, nil)

	_, err := cs.AddJob("test", CronSchedule{Kind: "every", EveryMS: int64Ptr(60000)}, "hello", "cli", "direct")
	if err != nil {
		t.Fatalf("AddJob failed: %v", err)
	}

	info, err := os.Stat(filepath.Join(storePath, "sessions.db"))
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}

	perm := info.Mode().Perm()
	if perm != 0o600 {
		t.Errorf("cron store has permission %04o, want 0600", perm)
	}
}

func int64Ptr(v int64) *int64 {
	return &v
}

func setupService(t *testing.T, handler JobHandler) (*CronService, string) {
	t.Helper()
	tmpFile := t.TempDir()
	cs := NewCronService(tmpFile, handler)
	return cs, tmpFile
}

func TestCronService_CRUD(t *testing.T) {
	cs, path := setupService(t, nil)
	defer os.Remove(path)

	// Test AddJob
	at := time.Now().Add(time.Hour).UnixMilli()
	job, err := cs.AddJob("Task1", CronSchedule{Kind: "at", AtMS: &at}, "msg", "ch", "to")
	if err != nil || job.ID == "" {
		t.Fatalf("AddJob failed: %v", err)
	}

	// Test ListJobs
	if len(cs.ListJobs(true)) != 1 {
		t.Error("ListJobs should return 1 job")
	}

	// Test UpdateJob
	job.Name = "UpdatedName"
	err = cs.UpdateJob(job)
	if err != nil || cs.store.Jobs[0].Name != "UpdatedName" {
		t.Error("UpdateJob failed")
	}

	// Test EnableJob
	_, _ = cs.EnableJob(job.ID, false)
	if cs.store.Jobs[0].Enabled != false || cs.store.Jobs[0].State.NextRunAtMS != nil {
		t.Error("EnableJob(false) failed to clear state")
	}

	// Test RemoveJob
	removed, err := cs.RemoveJob(job.ID)
	if !removed || len(cs.store.Jobs) != 0 {
		t.Error("RemoveJob failed")
	}
}

func TestCronService_GetJobReturnsCopy(t *testing.T) {
	cs, path := setupService(t, nil)
	defer os.Remove(path)

	everyMS := int64(60_000)
	job, err := cs.AddJob("Task1", CronSchedule{Kind: "every", EveryMS: &everyMS}, "msg", "ch", "to")
	if err != nil {
		t.Fatalf("AddJob failed: %v", err)
	}
	if job.State.NextRunAtMS == nil {
		t.Fatal("expected initial next run")
	}
	nextRun := *job.State.NextRunAtMS

	got, ok := cs.GetJob(job.ID)
	if !ok {
		t.Fatal("GetJob should find job")
	}
	got.Name = "mutated"
	got.Payload.Message = "changed"
	if got.Schedule.EveryMS != nil {
		*got.Schedule.EveryMS = 120_000
	}
	if got.State.NextRunAtMS != nil {
		*got.State.NextRunAtMS = time.Now().Add(3 * time.Hour).UnixMilli()
	}

	again, ok := cs.GetJob(job.ID)
	if !ok {
		t.Fatal("GetJob should still find job")
	}
	if again.Name != "Task1" || again.Payload.Message != "msg" {
		t.Fatalf("GetJob should return a copy, got %+v", again)
	}
	if again.Schedule.EveryMS == nil || *again.Schedule.EveryMS != everyMS {
		t.Fatalf("GetJob should not alias schedule pointers, got %+v", again.Schedule)
	}
	if again.State.NextRunAtMS == nil || *again.State.NextRunAtMS != nextRun {
		t.Fatalf("GetJob should not alias state pointers, got %+v", again.State)
	}
}

func TestCronService_UpdateJobRecomputesNextRunOnScheduleOrEnabledChange(t *testing.T) {
	cs, path := setupService(t, nil)
	defer os.Remove(path)

	at := time.Now().Add(time.Hour).UnixMilli()
	job, err := cs.AddJob("Task1", CronSchedule{Kind: "at", AtMS: &at}, "msg", "ch", "to")
	if err != nil {
		t.Fatalf("AddJob failed: %v", err)
	}
	if job.State.NextRunAtMS == nil {
		t.Fatal("expected initial next run")
	}
	initialNextRun := *job.State.NextRunAtMS

	everyMS := int64(30_000)
	job.Schedule = CronSchedule{Kind: "every", EveryMS: &everyMS}
	if err := cs.UpdateJob(job); err != nil {
		t.Fatalf("UpdateJob schedule failed: %v", err)
	}
	updated, ok := cs.GetJob(job.ID)
	if !ok {
		t.Fatal("updated job not found")
	}
	if updated.State.NextRunAtMS == nil {
		t.Fatal("expected recomputed next run after schedule change")
	}
	if *updated.State.NextRunAtMS == initialNextRun {
		t.Fatalf("next run should be recomputed, still %d", initialNextRun)
	}

	if disabled, _ := cs.EnableJob(job.ID, false); disabled == nil {
		t.Fatal("EnableJob(false) returned nil")
	}
	disabled, ok := cs.GetJob(job.ID)
	if !ok {
		t.Fatal("disabled job not found")
	}
	disabled.Enabled = true
	if err := cs.UpdateJob(disabled); err != nil {
		t.Fatalf("UpdateJob enabled failed: %v", err)
	}
	reenabled, ok := cs.GetJob(job.ID)
	if !ok {
		t.Fatal("reenabled job not found")
	}
	if !reenabled.Enabled || reenabled.State.NextRunAtMS == nil {
		t.Fatalf("expected enabled job with next run, got %+v", reenabled)
	}
}

func TestCronService_UpdateJobPreservesRunStateOnPayloadOnlyChange(t *testing.T) {
	cs, path := setupService(t, nil)
	defer os.Remove(path)

	everyMS := int64(60_000)
	job, err := cs.AddJob("Task1", CronSchedule{Kind: "every", EveryMS: &everyMS}, "msg", "ch", "to")
	if err != nil {
		t.Fatalf("AddJob failed: %v", err)
	}
	lastRun := time.Now().Add(-time.Minute).UnixMilli()
	job.State.LastRunAtMS = &lastRun
	job.State.LastStatus = "ok"
	job.State.LastError = "previous"
	cs.mu.Lock()
	if err := cs.beginUpdate(); err != nil {
		t.Fatal(err)
	}
	cs.store.Jobs[0].State = job.State
	if err := cs.saveStoreUnsafe(); err != nil {
		t.Fatal(err)
	}
	cs.mu.Unlock()
	if job.State.NextRunAtMS == nil {
		t.Fatal("expected next run before update")
	}
	nextRun := *job.State.NextRunAtMS

	job.Payload.Message = "updated msg"
	if err := cs.UpdateJob(job); err != nil {
		t.Fatalf("UpdateJob failed: %v", err)
	}

	updated, ok := cs.GetJob(job.ID)
	if !ok {
		t.Fatal("updated job not found")
	}
	if updated.State.LastRunAtMS == nil || *updated.State.LastRunAtMS != lastRun {
		t.Fatalf("last run changed: %+v", updated.State)
	}
	if updated.State.LastStatus != "ok" || updated.State.LastError != "previous" {
		t.Fatalf("last status changed: %+v", updated.State)
	}
	if updated.State.NextRunAtMS == nil || *updated.State.NextRunAtMS != nextRun {
		t.Fatalf("next run should be preserved: before=%d after=%+v", nextRun, updated.State.NextRunAtMS)
	}
}

// 2. Test Cron Expression Calculation Logic
func TestCronService_ComputeNextRun(t *testing.T) {
	cs, path := setupService(t, nil)
	defer os.Remove(path)

	now := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC).UnixMilli()

	tests := []struct {
		name     string
		schedule CronSchedule
		wantNil  bool
	}{
		{"Valid Cron", CronSchedule{Kind: "cron", Expr: "0 * * * *"}, false},
		{"Invalid Cron", CronSchedule{Kind: "cron", Expr: "invalid"}, true},
		{"Every MS", CronSchedule{Kind: "every", EveryMS: int64Ptr(5000)}, false},
		{"At Future", CronSchedule{Kind: "at", AtMS: int64Ptr(now + 1000)}, false},
		{"At Past", CronSchedule{Kind: "at", AtMS: int64Ptr(now - 1000)}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := cs.computeNextRun(&tt.schedule, now)
			if (got == nil) != tt.wantNil {
				t.Errorf("%s: got %v, wantNil %v", tt.name, got, tt.wantNil)
			}
		})
	}
}

func TestCronService_RejectsInvalidSchedulesBeforePersisting(t *testing.T) {
	cs, path := setupService(t, nil)
	defer os.Remove(path)
	now := time.Now().UnixMilli()

	tests := []struct {
		name     string
		schedule CronSchedule
	}{
		{name: "zero interval", schedule: CronSchedule{Kind: "every", EveryMS: int64Ptr(0)}},
		{name: "interval too large", schedule: CronSchedule{Kind: "every", EveryMS: int64Ptr(MaxScheduleIntervalMS + 1)}},
		{name: "invalid cron", schedule: CronSchedule{Kind: "cron", Expr: "not a cron"}},
		{name: "past one-shot", schedule: CronSchedule{Kind: "at", AtMS: int64Ptr(now - 2*schedulePastGraceMS)}},
		{name: "unknown kind", schedule: CronSchedule{Kind: "later"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := cs.AddJob("invalid", tt.schedule, "message", "cli", "test"); err == nil {
				t.Fatal("AddJob() error = nil, want invalid schedule rejection")
			}
			if jobs := cs.ListJobs(true); len(jobs) != 0 {
				t.Fatalf("invalid schedule was persisted: %+v", jobs)
			}
		})
	}
}

func TestCronService_RejectsInvalidUpdateAndPreservesJob(t *testing.T) {
	cs, path := setupService(t, nil)
	defer os.Remove(path)
	interval := int64(60_000)
	job, err := cs.AddJob("valid", CronSchedule{Kind: "every", EveryMS: &interval}, "message", "cli", "test")
	if err != nil {
		t.Fatalf("AddJob() error = %v", err)
	}

	job.Schedule = CronSchedule{Kind: "cron", Expr: "invalid"}
	if err := cs.UpdateJob(job); err == nil {
		t.Fatal("UpdateJob() error = nil, want invalid schedule rejection")
	}
	stored, ok := cs.GetJob(job.ID)
	if !ok || stored.Schedule.Kind != "every" || stored.State.NextRunAtMS == nil {
		t.Fatalf("invalid update changed stored job: %+v", stored)
	}
}

// 3. Test Execution Flow
func TestCronService_ExecutionFlow(t *testing.T) {
	var mu sync.Mutex
	executedJobs := make(map[string]bool)

	handler := func(job *CronJob) (string, error) {
		mu.Lock()
		executedJobs[job.ID] = true
		mu.Unlock()
		return "ok", nil
	}

	cs, path := setupService(t, handler)
	defer os.Remove(path)

	// Start the service
	if err := cs.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer cs.Stop()

	// Add a job then runs 100ms from now
	target := time.Now().Add(100 * time.Millisecond).UnixMilli()
	job, _ := cs.AddJob("FastJob", CronSchedule{Kind: "at", AtMS: &target}, "", "", "")

	// Check for job execution with a timeout
	success := false
	for range 20 {
		mu.Lock()
		if executedJobs[job.ID] {
			success = true
			mu.Unlock()
			break
		}
		mu.Unlock()
		time.Sleep(100 * time.Millisecond)
	}

	if !success {
		t.Error("Job was not executed in time")
	}

	// check that the job is removed after execution (DeleteAfterRun = true)
	status := cs.Status()
	if status["jobs"].(int) != 0 {
		t.Errorf("Job should be deleted after run, got count: %v", status["jobs"])
	}
}

func TestCronService_NotifyRetainsWakeWithoutReceiver(t *testing.T) {
	cs, path := setupService(t, nil)
	defer os.Remove(path)

	// A wake may arrive after the scheduler has read its next deadline but
	// before it starts waiting. Keep one pending wake so that race cannot lose
	// a newly added or updated job.
	cs.notify()
	select {
	case <-cs.wakeChan:
	default:
		t.Fatal("notify dropped a wake while the scheduler was not receiving")
	}
}

func TestCronService_PersistenceIntegrity(t *testing.T) {
	tmpFile := t.TempDir()
	defer os.Remove(tmpFile)

	// write a job and persist
	cs1 := NewCronService(tmpFile, nil)
	at := int64(2000000000000)
	cs1.AddJob("PersistMe", CronSchedule{Kind: "at", AtMS: &at}, "payload", "ch1", "")

	// check file exists
	if _, err := os.Stat(tmpFile); os.IsNotExist(err) {
		t.Fatal("Store file was not created")
	}

	// reload and check data integrity
	cs2 := NewCronService(tmpFile, nil)
	if err := cs2.Load(); err != nil {
		t.Fatalf("Failed to load store: %v", err)
	}

	jobs := cs2.ListJobs(true)
	if len(jobs) != 1 || jobs[0].Name != "PersistMe" {
		t.Errorf("Data corruption after reload. Got: %+v", jobs)
	}

	// test loading invalid JSON
	db, err := memory.NewSQLiteStore(tmpFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetAppState(nil, "cron", "jobs", []byte("{invalid json}")); err != nil {
		t.Fatal(err)
	}
	db.Close()
	cs3 := NewCronService(tmpFile, nil)
	err = cs3.loadStore()
	if err == nil {
		t.Error("Should return error when loading invalid JSON")
	}
}

func TestCronService_ConcurrentAccess(t *testing.T) {
	cs, path := setupService(t, nil)
	defer os.Remove(path)

	cs.Start()
	defer cs.Stop()

	var wg sync.WaitGroup
	workers := 10
	iterations := 50

	wg.Add(workers * 2)

	// add jobs concurrently
	for i := range workers {
		go func(id int) {
			defer wg.Done()
			for j := range iterations {
				at := time.Now().Add(time.Hour).UnixMilli()
				cs.AddJob(fmt.Sprintf("Job-%d-%d", id, j), CronSchedule{Kind: "at", AtMS: &at}, "", "", "")
				time.Sleep(100 * time.Microsecond)
			}
		}(i)
	}

	// read and update jobs concurrently
	for range workers {
		go func() {
			defer wg.Done()
			for j := range iterations {
				jobs := cs.ListJobs(true)
				if len(jobs) > 0 {
					_, _ = cs.EnableJob(jobs[0].ID, j%2 == 0)
				}
				time.Sleep(100 * time.Microsecond)
			}
		}()
	}

	wg.Wait()
}

func TestCronService_RestartRunsOverdueOneShot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	cs := NewCronService(path, nil)
	at := time.Now().Add(-time.Minute).UnixMilli()
	job := addPersistedCronJob(t, cs, CronSchedule{Kind: "at", AtMS: &at})
	// Persist the state of a pending task whose deadline passed while stopped.
	job.State.NextRunAtMS = &at
	if err := cs.UpdateJob(job); err != nil {
		t.Fatal(err)
	}
	ran := make(chan string, 2)
	restarted := NewCronService(path, func(j *CronJob) (string, error) { ran <- j.ID; return "ok", nil })
	if err := restarted.Start(); err != nil {
		t.Fatal(err)
	}
	defer restarted.Stop()
	select {
	case id := <-ran:
		if id != job.ID {
			t.Fatalf("ran %q, want %q", id, job.ID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("overdue reminder did not run")
	}
}

func addPersistedCronJob(t *testing.T, cs *CronService, schedule CronSchedule) *CronJob {
	t.Helper()
	now := time.Now().UnixMilli()
	job := &CronJob{
		ID:             generateID(),
		Name:           "persisted",
		Enabled:        true,
		Schedule:       schedule,
		Payload:        CronPayload{Kind: "agent_turn", Message: "reminder", Channel: "cli", To: "direct"},
		State:          CronJobState{NextRunAtMS: schedule.AtMS},
		CreatedAtMS:    now,
		UpdatedAtMS:    now,
		DeleteAfterRun: true,
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.beginUpdate(); err != nil {
		t.Fatal(err)
	}
	defer cs.rollbackUpdate()
	cs.store.Jobs = append(cs.store.Jobs, *job)
	if err := cs.saveStoreUnsafe(); err != nil {
		t.Fatal(err)
	}
	return job
}

func TestCronService_PersistsExecutionFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "jobs.json")
	cs := NewCronService(path, func(*CronJob) (string, error) {
		return "", fmt.Errorf("agent failure")
	})
	every := int64(60_000)
	job, err := cs.AddJob("failure", CronSchedule{Kind: "every", EveryMS: &every}, "", "cli", "direct")
	if err != nil {
		t.Fatal(err)
	}
	cs.executeJobByID(job.ID)
	reloaded := NewCronService(path, nil)
	got, ok := reloaded.GetJob(job.ID)
	if !ok || got.State.LastStatus != "error" || got.State.LastError != "agent failure" {
		t.Fatalf("persisted job = %+v, want error state", got)
	}
}

func TestRecomputeRejectsOversizedSchedules(t *testing.T) {
	every := MaxScheduleIntervalMS + 1
	at := time.Now().UnixMilli() + MaxScheduleIntervalMS + 10000
	service := &CronService{store: &CronStore{Jobs: []CronJob{
		{Enabled: true, Schedule: CronSchedule{Kind: "every", EveryMS: &every}},
		{Enabled: true, Schedule: CronSchedule{Kind: "at", AtMS: &at}},
	}}}
	service.recomputeNextRuns()
	for _, job := range service.store.Jobs {
		if job.Enabled || job.State.LastStatus != "invalid" || job.State.NextRunAtMS != nil {
			t.Fatalf("oversized %s schedule was not disabled: %+v", job.Schedule.Kind, job)
		}
	}
}
