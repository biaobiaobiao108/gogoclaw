// GoGoClaw - Ultra-lightweight personal AI agent
// License: MIT

package delegation

import (
	"context"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/logger"
)

type Execution struct {
	Result string
	Error  string
	State  State
	Retry  bool
}

type Executor func(context.Context, Task) Execution
type Notifier func(context.Context, Task)

// Worker owns no model state. It only claims durable instructions and leaves
// target execution to the caller, which uses the normal agent loop.
type Worker struct {
	service  *Service
	id       string
	interval time.Duration
	execute  Executor
	notify   Notifier
	validate func(context.Context, Task) error
}

func NewWorker(service *Service, id string, execute Executor, notify Notifier) *Worker {
	return &Worker{service: service, id: id, interval: time.Second, execute: execute, notify: notify}
}

// SetPolicyValidator rechecks revocable scope while work is running. A task
// that no longer satisfies its channel policy stops as waiting_user instead of
// continuing with a stale allowlist.
func (w *Worker) SetPolicyValidator(validate func(context.Context, Task) error) {
	w.validate = validate
}

func (w *Worker) Run(ctx context.Context) {
	if err := w.service.RecoverRunning(ctx); err != nil {
		logger.WarnCF("delegation", "Failed to recover interrupted tasks", map[string]any{"error": err.Error()})
	}
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for w.RunOnce(ctx) {
				if ctx.Err() != nil {
					return
				}
			}
		}
	}
}

// RunOnce processes at most one task and reports whether work was claimed.
func (w *Worker) RunOnce(ctx context.Context) bool {
	task, err := w.service.Claim(ctx, w.id)
	if err != nil {
		if ctx.Err() == nil {
			logger.WarnCF("delegation", "Failed to claim task", map[string]any{"error": err.Error()})
		}
		return false
	}
	if task == nil {
		return false
	}
	if w.validate != nil {
		if err := w.validate(ctx, *task); err != nil {
			_, _ = w.service.Finish(ctx, FinishRequest{ID: task.ID, State: StateWaitingUser, Error: err.Error(), Worker: w.id})
			return true
		}
	}
	executeCtx, cancelExecute := context.WithCancel(ctx)
	defer cancelExecute()
	resultCh := make(chan Execution, 1)
	go func() { resultCh <- w.execute(executeCtx, *task) }()
	check := time.NewTicker(250 * time.Millisecond)
	defer check.Stop()
	var result Execution
	interrupted := false
	policyError := ""
	for !interrupted {
		select {
		case result = <-resultCh:
			cancelExecute()
			goto executed
		case <-ctx.Done():
			interrupted = true
		case <-check.C:
			if w.validate != nil {
				if err := w.validate(ctx, *task); err != nil {
					policyError = err.Error()
					interrupted = true
					break
				}
			}
			requested, err := w.service.CancelRequested(ctx, task.ID)
			if err != nil {
				logger.WarnCF("delegation", "Failed to check task cancellation", map[string]any{"task_id": task.ID, "error": err.Error()})
			} else if requested {
				interrupted = true
			}
		}
		if interrupted {
			cancelExecute()
			result = <-resultCh
		}
	}
executed:
	if result.Retry && !interrupted && ctx.Err() == nil {
		if err := w.service.Release(context.Background(), task.ID, w.id); err != nil {
			logger.WarnCF("delegation", "Failed to requeue busy target", map[string]any{"task_id": task.ID, "error": err.Error()})
		}
		return false
	}
	if ctx.Err() != nil || interrupted {
		// The instruction was already submitted. Preserve it as uncertain rather
		// than requeueing an operation whose side effects may exist.
		errorText := "执行被中断；结果尚未确认，不会自动重试。"
		if policyError != "" {
			errorText = policyError
		}
		if _, err := w.service.Finish(context.Background(), FinishRequest{
			ID: task.ID, State: StateWaitingUser, Error: errorText, Worker: w.id,
		}); err != nil {
			logger.WarnCF("delegation", "Failed to preserve interrupted task", map[string]any{"task_id": task.ID, "error": err.Error()})
		}
		return true
	}
	state := result.State
	if state == "" {
		state = StateAwaitingController
	}
	finished, finishErr := w.service.Finish(ctx, FinishRequest{ID: task.ID, State: state, Result: result.Result, Error: result.Error, Worker: w.id})
	if finishErr != nil {
		logger.WarnCF("delegation", "Failed to record task result", map[string]any{"task_id": task.ID, "error": finishErr.Error()})
		return true
	}
	if w.notify != nil && finished.State == StateAwaitingController {
		w.notify(ctx, finished)
	}
	return true
}
