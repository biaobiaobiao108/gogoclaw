package cron

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/adhocore/gronx"
)

func (cs *CronService) computeNextRun(schedule *CronSchedule, nowMS int64) *int64 {
	switch schedule.Kind {
	case "at":
		if schedule.AtMS != nil && *schedule.AtMS > nowMS {
			return schedule.AtMS
		}
		return nil
	case "every":
		if schedule.EveryMS == nil || *schedule.EveryMS <= 0 {
			return nil
		}
		next := nowMS + *schedule.EveryMS
		return &next
	case "cron":
		if schedule.Expr == "" {
			return nil
		}

		// Use gronx to calculate next run time
		now := time.UnixMilli(nowMS)
		nextTime, err := gronx.NextTickAfter(schedule.Expr, now, false)
		if err != nil {
			log.Printf("[cron] failed to compute next run for expr '%s': %v", schedule.Expr, err)
			return nil
		}

		nextMS := nextTime.UnixMilli()
		return &nextMS
	default:
		log.Printf("[cron] unknown schedule kind '%s'", schedule.Kind)
		return nil
	}
}

// ValidateSchedule rejects schedules that would be persisted as enabled but
// could never produce a valid next run.
func ValidateSchedule(schedule CronSchedule, nowMS int64) error {
	if err := validateScheduleStructure(schedule, nowMS); err != nil {
		return err
	}
	switch schedule.Kind {
	case "at":
		if *schedule.AtMS <= nowMS-schedulePastGraceMS {
			return fmt.Errorf("at schedule must be in the future")
		}
	case "cron":
		next, err := gronx.NextTickAfter(schedule.Expr, time.UnixMilli(nowMS), false)
		if err != nil || next.IsZero() {
			return fmt.Errorf("cron expression has no valid next run")
		}
	}
	return nil
}

func (cs *CronService) nextRunAfterValidation(schedule CronSchedule, nowMS int64) *int64 {
	next := cs.computeNextRun(&schedule, nowMS)
	if next == nil && schedule.Kind == "at" && schedule.AtMS != nil {
		atMS := *schedule.AtMS
		return &atMS
	}
	return next
}

func validateScheduleStructure(schedule CronSchedule, nowMS int64) error {
	switch schedule.Kind {
	case "at":
		if schedule.AtMS == nil || *schedule.AtMS <= 0 {
			return fmt.Errorf("at schedule requires a positive atMs")
		}
		if *schedule.AtMS > nowMS && *schedule.AtMS-nowMS > MaxScheduleIntervalMS {
			return fmt.Errorf("at schedule exceeds the maximum interval")
		}
	case "every":
		if schedule.EveryMS == nil || *schedule.EveryMS <= 0 {
			return fmt.Errorf("every schedule requires a positive everyMs")
		}
		if *schedule.EveryMS > MaxScheduleIntervalMS {
			return fmt.Errorf("every schedule exceeds the maximum interval")
		}
	case "cron":
		if strings.TrimSpace(schedule.Expr) == "" {
			return fmt.Errorf("cron schedule requires an expression")
		}
		if !gronx.IsValid(schedule.Expr) {
			return fmt.Errorf("invalid cron expression %q", schedule.Expr)
		}
		if _, err := gronx.NextTickAfter(schedule.Expr, time.UnixMilli(nowMS), false); err != nil {
			return fmt.Errorf("invalid cron expression %q: %w", schedule.Expr, err)
		}
	default:
		return fmt.Errorf("unsupported schedule kind %q", schedule.Kind)
	}
	return nil
}

// wake up the loop to re-evaluate next wake time immediately (e.g. after add/update/remove jobs)
func (cs *CronService) notify() {
	select {
	case cs.wakeChan <- struct{}{}:
	default:
		// if the channel is full, it means the loop will wake up soon anyway, so we can skip sending
	}
}

func (cs *CronService) recomputeNextRuns() {
	now := time.Now().UnixMilli()
	for i := range cs.store.Jobs {
		job := &cs.store.Jobs[i]
		if job.State.LastStatus == "running" {
			job.State.LastStatus = "unknown"
			job.State.LastError = "process stopped during execution; external effects may have occurred"
			if job.Schedule.Kind == "at" {
				job.Enabled = false
				job.State.NextRunAtMS = nil
			}
		}
		if job.Enabled {
			if err := validateScheduleStructure(job.Schedule, now); err != nil {
				job.Enabled = false
				job.State.NextRunAtMS = nil
				job.State.LastStatus = "invalid"
				job.State.LastError = err.Error()
				continue
			}
			// Enabled one-shot jobs are still pending, including those due during downtime.
			if job.Schedule.Kind == "at" {
				job.State.NextRunAtMS = job.Schedule.AtMS
			} else if job.State.NextRunAtMS == nil {
				job.State.NextRunAtMS = cs.computeNextRun(&job.Schedule, now)
				if job.State.NextRunAtMS == nil {
					job.Enabled = false
					job.State.LastStatus = "invalid"
					job.State.LastError = "schedule has no valid next run"
				}
			}
		}
	}
}

func (cs *CronService) getNextWakeMS() *int64 {
	if len(cs.inFlight) >= maxConcurrentJobs {
		return nil
	}
	var nextWake *int64
	for _, job := range cs.store.Jobs {
		if job.Enabled && !cs.inFlight[job.ID] && (cs.onJob != nil || cs.onJobContext != nil) && job.State.NextRunAtMS != nil {
			if nextWake == nil || *job.State.NextRunAtMS < *nextWake {
				next := *job.State.NextRunAtMS
				nextWake = &next
			}
		}
	}
	return nextWake
}
