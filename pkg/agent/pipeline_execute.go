// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tools"
)

// ExecuteTools executes the tool loop, handling BeforeTool/ApproveTool/AfterTool hooks,
// tool execution with async callbacks, media delivery, and steering injection.
// Returns ToolControl indicating what the coordinator should do next:
//   - ToolControlContinue: all tool results handled, pendingMessages or steering exists, continue turn
//   - ToolControlBreak: tool loop exited, proceed to coordinator's hardAbort/finalContent/finalize
func (p *Pipeline) ExecuteTools(
	ctx context.Context,
	turnCtx context.Context,
	ts *turnState,
	exec *turnExecution,
	iteration int,
) ToolControl {
	al := p.al
	cfg := p.Cfg
	normalizedToolCalls := exec.normalizedToolCalls

	handledAttachments := make([]providers.Attachment, 0)
	toolBatchID := ts.beginToolBatch(iteration, normalizedToolCalls)

	var preExecutedResults []*tools.ToolResult
	var parallelActivities []string
	var parallelDurations []time.Duration
	if len(normalizedToolCalls) > 1 && canExecuteInParallel(al, cfg, ts, normalizedToolCalls) {
		var ok bool
		preExecutedResults, parallelActivities, parallelDurations, ok = p.executeParallelToolCalls(turnCtx, ts, exec, toolBatchID, normalizedToolCalls)
		if !ok {
			return ToolControlBreak
		}
	}

	s := &toolLoopState{
		ctx:                 ctx,
		turnCtx:             turnCtx,
		ts:                  ts,
		exec:                exec,
		iteration:           iteration,
		toolBatchID:         toolBatchID,
		normalizedToolCalls: normalizedToolCalls,
		preExecutedResults:  preExecutedResults,
		parallelActivities:  parallelActivities,
		parallelDurations:   parallelDurations,
		messages:            exec.messages,
		handledAttachments:  handledAttachments,
	}

toolLoop:
	for i, tc := range normalizedToolCalls {
		switch p.executeOneToolCall(s, i, tc) {
		case toolLoopReturn:
			return ToolControlBreak
		case toolLoopBreak:
			break toolLoop
		}
	}

	return p.finishToolExecution(ctx, turnCtx, ts, exec, s.messages, normalizedToolCalls, s.handledAttachments, iteration)
}
