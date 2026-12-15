package cron

import (
	"context"
	"fmt"
	"log"
	"time"
)

func (cs *CronService) Start() error {
	cs.lifecycle.Lock()
	defer cs.lifecycle.Unlock()
	cs.mu.Lock()
	defer cs.mu.Unlock()

	if cs.running {
		return nil
	}

	if err := cs.beginUpdate(); err != nil {
		return fmt.Errorf("failed to load store: %w", err)
	}
	defer cs.rollbackUpdate()

	cs.recomputeNextRuns()
	if err := cs.saveStoreUnsafe(); err != nil {
		return fmt.Errorf("failed to save store: %w", err)
	}

	cs.stopChan = make(chan struct{})
	if cs.wakeChan == nil {
		cs.wakeChan = make(chan struct{}, 1)
	}
	cs.ctx, cs.cancel = context.WithCancel(context.Background())
	cs.inFlight = make(map[string]bool)
	cs.running = true
	cs.workers.Add(1)
	go func() { defer cs.workers.Done(); cs.runLoop(cs.stopChan) }()

	return nil
}

func (cs *CronService) Stop() {
	cs.lifecycle.Lock()
	defer cs.lifecycle.Unlock()
	cs.mu.Lock()
	if cs.running {
		cs.running = false
		close(cs.stopChan)
		cs.cancel()
	}
	cs.mu.Unlock()
	cs.workers.Wait()
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if cs.db != nil {
		if err := cs.db.Close(); err != nil {
			log.Printf("[cron] failed to close store: %v", err)
		}
		cs.db = nil
	}
}

func (cs *CronService) runLoop(stopChan chan struct{}) {
	timer := time.NewTimer(time.Hour)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

	for {
		cs.mu.Lock()
		if err := cs.loadStore(); err != nil {
			log.Printf("[cron] failed to refresh store: %v", err)
		}
		cs.mu.Unlock()
		// every loop, recalculate the next wake time
		cs.mu.RLock()
		nextWake := cs.getNextWakeMS()
		cs.mu.RUnlock()

		var delay time.Duration
		now := time.Now().UnixMilli()

		if nextWake == nil {
			// no jobs, sleep for a long time (or until a new job is added)
			delay = time.Hour
		} else {
			diff := *nextWake - now
			if diff <= 0 {
				delay = 100 * time.Millisecond
			} else {
				if diff > MaxScheduleIntervalMS {
					diff = MaxScheduleIntervalMS
				}
				delay = time.Duration(diff) * time.Millisecond
			}
		}

		if delay > time.Second {
			delay = time.Second
		}
		timer.Reset(delay)

		select {
		case <-stopChan:
			return
		case <-cs.wakeChan: // wake on new job or update
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			continue
		case <-timer.C:
			cs.checkJobs()
		}
	}
}

func (cs *CronService) checkJobs() {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if !cs.running || (cs.onJob == nil && cs.onJobContext == nil) {
		return
	}
	if err := cs.beginUpdate(); err != nil {
		log.Printf("[cron] failed to load store: %v", err)
		return
	}
	defer cs.rollbackUpdate()
	now := time.Now().UnixMilli()
	slots := maxConcurrentJobs - len(cs.inFlight)
	if slots <= 0 {
		return
	}
	var due []string
	previous := make(map[string]CronJobState)
	scheduled := make(map[string]CronJob)
	for i := range cs.store.Jobs {
		job := &cs.store.Jobs[i]
		if job.Enabled && !cs.inFlight[job.ID] && job.State.NextRunAtMS != nil && *job.State.NextRunAtMS <= now {
			due = append(due, job.ID)
			previous[job.ID] = cloneCronJob(*job).State
			job.State.NextRunAtMS = nil
			job.State.LastRunAtMS = &now
			job.State.LastStatus = "running"
			job.State.LastError = ""
			scheduled[job.ID] = cloneCronJob(*job)
			if len(due) == slots {
				break
			}
		}
	}
	if len(due) == 0 {
		return
	}
	if err := cs.saveStoreUnsafe(); err != nil {
		log.Printf("[cron] failed to save store: %v", err)
		retry := time.Now().Add(time.Second).UnixMilli()
		for i := range cs.store.Jobs {
			if state, ok := previous[cs.store.Jobs[i].ID]; ok {
				cs.store.Jobs[i].State = state
				cs.store.Jobs[i].State.NextRunAtMS = &retry
			}
		}
		return
	}
	if cs.inFlight == nil {
		cs.inFlight = make(map[string]bool)
	}
	for _, id := range due {
		cs.inFlight[id] = true
		cs.workers.Add(1)
		job := scheduled[id]
		go func() { defer cs.workers.Done(); cs.executeJobSnapshot(job.ID, &job) }()
	}
}

func (cs *CronService) executeJobByID(jobID string) { cs.executeJobSnapshot(jobID, nil) }

func (cs *CronService) executeJobSnapshot(jobID string, scheduled *CronJob) {
	startTime := time.Now().UnixMilli()
	defer func() { cs.mu.Lock(); delete(cs.inFlight, jobID); cs.notify(); cs.mu.Unlock() }()

	cs.mu.RLock()
	handler, contextHandler, ctx := cs.onJob, cs.onJobContext, cs.ctx
	cs.mu.RUnlock()
	if ctx == nil {
		ctx = context.Background()
	}
	var callbackJob *CronJob
	if !retryJobState(ctx, jobID, "refresh", func() error {
		cs.mu.Lock()
		defer cs.mu.Unlock()
		if err := cs.loadStore(); err != nil {
			return err
		}
		for i := range cs.store.Jobs {
			job := &cs.store.Jobs[i]
			if job.ID == jobID && job.Enabled && (scheduled == nil || sameSchedule(job.Schedule, scheduled.Schedule)) {
				jobCopy := cloneCronJob(*job)
				callbackJob = &jobCopy
				break
			}
		}
		return nil
	}) {
		return
	}
	if callbackJob == nil {
		retryJobState(ctx, jobID, "save skipped job", func() error {
			return cs.finishSkippedJob(jobID)
		})
		return
	}

	// Log job execution start
	log.Printf("[cron] ▶ executing job '%s' (id: %s, schedule: %s, channel: %s)",
		callbackJob.Name, jobID, callbackJob.Schedule.Kind, callbackJob.Payload.Channel)

	var err error
	if ctx.Err() != nil {
		err = ctx.Err()
	} else if contextHandler != nil {
		_, err = contextHandler(ctx, callbackJob)
	} else if handler != nil {
		_, err = handler(callbackJob)
	} else {
		err = fmt.Errorf("cron job handler is unavailable")
	}

	execDuration := time.Now().UnixMilli() - startTime

	retryJobState(ctx, jobID, "save completion", func() error {
		return cs.finishJob(ctx, callbackJob, startTime, execDuration, err)
	})
}

func retryJobState(ctx context.Context, jobID, operation string, run func() error) bool {
	for {
		if err := run(); err == nil {
			return true
		} else {
			log.Printf("[cron] failed to %s for job %s: %v", operation, jobID, err)
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(time.Second):
		}
	}
}

func (cs *CronService) finishSkippedJob(jobID string) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.beginUpdate(); err != nil {
		return err
	}
	defer cs.rollbackUpdate()
	for i := range cs.store.Jobs {
		job := &cs.store.Jobs[i]
		if job.ID == jobID && job.State.LastStatus == "running" {
			job.State.LastStatus = "skipped"
			if err := cs.saveStoreUnsafe(); err != nil {
				job.State.LastStatus = "running"
				return err
			}
			break
		}
	}
	return nil
}

func (cs *CronService) finishJob(ctx context.Context, callbackJob *CronJob, startTime, execDuration int64, err error) (saveErr error) {
	jobID := callbackJob.ID
	cs.mu.Lock()
	defer cs.mu.Unlock()
	if err := cs.beginUpdate(); err != nil {
		return err
	}
	defer cs.rollbackUpdate()

	var job *CronJob
	for i := range cs.store.Jobs {
		if cs.store.Jobs[i].ID == jobID {
			job = &cs.store.Jobs[i]
			break
		}
	}
	if job == nil {
		log.Printf("[cron] job %s disappeared before state update", jobID)
		return nil
	}

	// Keep the last committed state visible while an update is retried.
	before := append([]CronJob(nil), cs.store.Jobs...)
	defer func() {
		if saveErr != nil {
			cs.store.Jobs = before
		}
	}()
	if err != nil && ctx.Err() != nil {
		job.State.LastStatus = "unknown"
		job.State.LastError = "execution interrupted; external effects may have occurred"
		if job.Enabled && job.State.NextRunAtMS == nil && sameSchedule(job.Schedule, callbackJob.Schedule) {
			if job.Schedule.Kind == "at" {
				job.Enabled = false
			} else {
				job.State.NextRunAtMS = cs.computeNextRun(&job.Schedule, time.Now().UnixMilli())
			}
		}
		return cs.saveStoreUnsafe()
	}

	job.State.LastRunAtMS = &startTime
	job.UpdatedAtMS = time.Now().UnixMilli()

	if err != nil {
		job.State.LastStatus = "error"
		job.State.LastError = err.Error()
		log.Printf("[cron] ✗ job '%s' failed after %dms: %v", job.Name, execDuration, err)
	} else {
		job.State.LastStatus = "ok"
		job.State.LastError = ""
	}

	// Preserve scheduling changes made while this execution was running.
	if job.State.NextRunAtMS != nil || !sameSchedule(job.Schedule, callbackJob.Schedule) || job.Enabled != callbackJob.Enabled || job.DeleteAfterRun != callbackJob.DeleteAfterRun {
		return cs.saveStoreUnsafe()
	}

	// Compute next run time
	var nextRunStr string
	if job.Schedule.Kind == "at" {
		if err != nil {
			job.Enabled = false
			job.State.NextRunAtMS = nil
			nextRunStr = "(failed)"
		} else if job.DeleteAfterRun {
			for i := range cs.store.Jobs {
				if cs.store.Jobs[i].ID == job.ID {
					cs.store.Jobs = append(cs.store.Jobs[:i], cs.store.Jobs[i+1:]...)
					break
				}
			}
			nextRunStr = "(deleted)"
		} else {
			job.Enabled = false
			job.State.NextRunAtMS = nil
			nextRunStr = "(disabled)"
		}
	} else {
		nextRun := cs.computeNextRun(&job.Schedule, time.Now().UnixMilli())
		job.State.NextRunAtMS = nextRun
		if nextRun != nil {
			nextRunStr = time.UnixMilli(*nextRun).Format("2006-01-02 15:04:05")
		} else {
			nextRunStr = "(none)"
		}
	}

	if err := cs.saveStoreUnsafe(); err != nil {
		return err
	}
	if err == nil {
		log.Printf("[cron] ✓ job '%s' completed in %dms, next run: %s", job.Name, execDuration, nextRunStr)
	}

	return nil
}
