package cron

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/memory"
)

func (cs *CronService) Load() error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.loadStore()
}

func (cs *CronService) SetOnJob(handler JobHandler) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.onJob = handler
	cs.notify()
}

func (cs *CronService) SetContextOnJob(handler func(context.Context, *CronJob) (string, error)) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.onJobContext = handler
	cs.notify()
}

func (cs *CronService) stateDB() (*memory.SQLiteStore, error) {
	if cs.db != nil && cs.dbPath == cs.storePath {
		return cs.db, nil
	}
	if cs.db != nil {
		_ = cs.db.Close()
		cs.db = nil
	}
	db, err := memory.NewSQLiteStore(cs.storePath)
	if err != nil {
		return nil, err
	}
	cs.db, cs.dbPath = db, cs.storePath
	return db, nil
}

func (cs *CronService) loadStore() error {
	store := &CronStore{
		Version: 1,
		Jobs:    []CronJob{},
	}

	db, err := cs.stateDB()
	if err != nil {
		return err
	}
	var data []byte
	if cs.tx != nil {
		err = cs.tx.QueryRow(`SELECT value FROM app_state WHERE namespace = 'cron' AND state_key = 'jobs'`).Scan(&data)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
	} else {
		data, err = db.GetAppState(nil, "cron", "jobs")
	}
	if err != nil {
		return err
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, store); err != nil {
			return err
		}
	}
	cs.store = store
	return nil
}

func (cs *CronService) beginUpdate() error {
	db, err := cs.stateDB()
	if err != nil {
		return err
	}
	cs.tx, err = db.BeginAppStateUpdate(nil)
	if err != nil {
		return err
	}
	if err = cs.loadStore(); err != nil {
		cs.rollbackUpdate()
	}
	return err
}

func (cs *CronService) rollbackUpdate() {
	if cs.tx != nil {
		_ = cs.tx.Rollback()
		cs.tx = nil
	}
}

func (cs *CronService) saveStoreUnsafe() error {
	data, err := json.Marshal(cs.store)
	if err != nil {
		return err
	}
	if cs.tx == nil {
		return fmt.Errorf("cron: update without transaction")
	}
	if _, err := cs.tx.Exec(`INSERT INTO app_state(namespace, state_key, value) VALUES ('cron', 'jobs', ?) ON CONFLICT(namespace, state_key) DO UPDATE SET value = excluded.value`, data); err != nil {
		return err
	}
	err = cs.tx.Commit()
	cs.tx = nil
	return err
}

func (cs *CronService) AddJob(
	name string,
	schedule CronSchedule,
	message string,
	channel, to string,
) (*CronJob, error) {
	return cs.AddJobWithCommand(name, schedule, message, channel, to, "")
}

// AddJobWithCommand persists the complete job before it can be scheduled.
func (cs *CronService) AddJobWithCommand(name string, schedule CronSchedule, message, channel, to, command string) (*CronJob, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	now := time.Now().UnixMilli()
	if err := ValidateSchedule(schedule, now); err != nil {
		return nil, err
	}
	if err := cs.beginUpdate(); err != nil {
		return nil, err
	}
	defer cs.rollbackUpdate()

	// One-time tasks (at) should be deleted after execution
	deleteAfterRun := (schedule.Kind == "at")

	job := CronJob{
		ID:       generateID(),
		Name:     name,
		Enabled:  true,
		Schedule: schedule,
		Payload: CronPayload{
			Kind:    "agent_turn",
			Message: message,
			Command: command,
			Channel: channel,
			To:      to,
		},
		State: CronJobState{
			NextRunAtMS: cs.nextRunAfterValidation(schedule, now),
		},
		CreatedAtMS:    now,
		UpdatedAtMS:    now,
		DeleteAfterRun: deleteAfterRun,
	}

	cs.store.Jobs = append(cs.store.Jobs, job)
	if err := cs.saveStoreUnsafe(); err != nil {
		cs.store.Jobs = cs.store.Jobs[:len(cs.store.Jobs)-1]
		return nil, err
	}

	cs.notify()

	return &job, nil
}

func (cs *CronService) GetJob(jobID string) (*CronJob, bool) {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	for i := range cs.store.Jobs {
		if cs.store.Jobs[i].ID == jobID {
			jobCopy := cloneCronJob(cs.store.Jobs[i])
			return &jobCopy, true
		}
	}
	return nil, false
}

func (cs *CronService) UpdateJob(job *CronJob) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := validateScheduleStructure(job.Schedule, time.Now().UnixMilli()); err != nil {
		return err
	}
	if err := cs.beginUpdate(); err != nil {
		return err
	}
	defer cs.rollbackUpdate()

	for i := range cs.store.Jobs {
		if cs.store.Jobs[i].ID == job.ID {
			previous := cs.store.Jobs[i]
			updated := cloneCronJob(*job)
			updated.State = cloneCronJob(previous).State
			now := time.Now().UnixMilli()
			updated.UpdatedAtMS = now
			if updated.Enabled {
				if previous.Enabled != updated.Enabled || !sameSchedule(previous.Schedule, updated.Schedule) {
					if err := ValidateSchedule(updated.Schedule, now); err != nil {
						return err
					}
					updated.State.NextRunAtMS = cs.nextRunAfterValidation(updated.Schedule, now)
					if updated.State.NextRunAtMS == nil {
						return fmt.Errorf("schedule has no valid next run")
					}
				}
			} else {
				updated.State.NextRunAtMS = nil
			}
			cs.store.Jobs[i] = updated

			if err := cs.saveStoreUnsafe(); err != nil {
				cs.store.Jobs[i] = previous
				return err
			}
			cs.notify()
			return nil
		}
	}
	return fmt.Errorf("job not found")
}

func cloneCronJob(job CronJob) CronJob {
	clone := job
	if job.Schedule.AtMS != nil {
		atMS := *job.Schedule.AtMS
		clone.Schedule.AtMS = &atMS
	}
	if job.Schedule.EveryMS != nil {
		everyMS := *job.Schedule.EveryMS
		clone.Schedule.EveryMS = &everyMS
	}
	if job.State.NextRunAtMS != nil {
		nextRunAtMS := *job.State.NextRunAtMS
		clone.State.NextRunAtMS = &nextRunAtMS
	}
	if job.State.LastRunAtMS != nil {
		lastRunAtMS := *job.State.LastRunAtMS
		clone.State.LastRunAtMS = &lastRunAtMS
	}
	return clone
}

func sameSchedule(a, b CronSchedule) bool {
	return a.Kind == b.Kind &&
		sameInt64(a.AtMS, b.AtMS) &&
		sameInt64(a.EveryMS, b.EveryMS) &&
		a.Expr == b.Expr &&
		a.TZ == b.TZ
}

func sameInt64(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (cs *CronService) RemoveJob(jobID string) (bool, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.beginUpdate(); err != nil {
		return false, err
	}
	defer cs.rollbackUpdate()
	return cs.removeJobCheckedUnsafe(jobID)
}
func (cs *CronService) removeJobCheckedUnsafe(jobID string) (bool, error) {
	for i, job := range cs.store.Jobs {
		if job.ID == jobID {
			old := cs.store.Jobs
			jobs := make([]CronJob, 0, len(old)-1)
			jobs = append(jobs, old[:i]...)
			jobs = append(jobs, old[i+1:]...)
			cs.store.Jobs = jobs
			if err := cs.saveStoreUnsafe(); err != nil {
				cs.store.Jobs = old
				return false, err
			}
			cs.notify()
			return true, nil
		}
	}
	return false, nil
}
func (cs *CronService) EnableJob(jobID string, enabled bool) (*CronJob, error) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.beginUpdate(); err != nil {
		return nil, err
	}
	defer cs.rollbackUpdate()
	for i := range cs.store.Jobs {
		job := &cs.store.Jobs[i]
		if job.ID == jobID {
			previous := cloneCronJob(*job)
			job.Enabled = enabled
			job.UpdatedAtMS = time.Now().UnixMilli()
			if enabled {
				if err := ValidateSchedule(job.Schedule, job.UpdatedAtMS); err != nil {
					*job = previous
					return nil, err
				}
				job.State.NextRunAtMS = cs.nextRunAfterValidation(job.Schedule, job.UpdatedAtMS)
				if job.State.NextRunAtMS == nil {
					*job = previous
					return nil, fmt.Errorf("schedule has no valid next run")
				}
			} else {
				job.State.NextRunAtMS = nil
			}
			if err := cs.saveStoreUnsafe(); err != nil {
				*job = previous
				return nil, err
			}
			result := cloneCronJob(*job)
			cs.notify()
			return &result, nil
		}
	}
	return nil, nil
}

func (cs *CronService) ListJobs(includeDisabled bool) []CronJob {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	if includeDisabled {
		jobs := make([]CronJob, len(cs.store.Jobs))
		for i, job := range cs.store.Jobs {
			jobs[i] = cloneCronJob(job)
		}
		return jobs
	}

	var enabled []CronJob
	for _, job := range cs.store.Jobs {
		if job.Enabled {
			enabled = append(enabled, cloneCronJob(job))
		}
	}

	return enabled
}

func (cs *CronService) Status() map[string]any {
	cs.mu.RLock()
	defer cs.mu.RUnlock()

	var enabledCount int
	for _, job := range cs.store.Jobs {
		if job.Enabled {
			enabledCount++
		}
	}

	return map[string]any{
		"enabled":      cs.running,
		"jobs":         len(cs.store.Jobs),
		"nextWakeAtMS": cs.getNextWakeMS(),
	}
}

func generateID() string {
	// Use crypto/rand for better uniqueness under concurrent access
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		// Fallback to time-based if crypto/rand fails
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
