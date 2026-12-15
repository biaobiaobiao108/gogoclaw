// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import (
	"context"
	"time"

	"github.com/biaobiaobiao108/gogoclaw/pkg/providers"
	"github.com/biaobiaobiao108/gogoclaw/pkg/tools"
)

// toolLoopOutcome tells the ExecuteTools loop how to proceed after one
// tool call: move to the next call, leave the loop for finalization, or
// abort the whole stage without finalization.
type toolLoopOutcome int

const (
	toolLoopContinue toolLoopOutcome = iota
	toolLoopBreak
	toolLoopReturn
	// toolLoopNextStage means the current stage finished without a
	// decision; the orchestrator proceeds to the next stage for this call.
	toolLoopNextStage
)

// toolLoopState carries the mutable state shared by the per-tool-call
// stages of ExecuteTools.
type toolLoopState struct {
	ctx         context.Context
	turnCtx     context.Context
	ts          *turnState
	exec        *turnExecution
	iteration   int
	toolBatchID string

	normalizedToolCalls []providers.ToolCall
	preExecutedResults  []*tools.ToolResult
	parallelActivities  []string
	parallelDurations   []time.Duration
	messages            []providers.Message
	handledAttachments  []providers.Attachment

	// Per-call scratch, reset by the stages that produce it.
	toolName          string
	toolArgs          map[string]any
	toolPolicy        tools.ToolPolicy
	toolResult        *tools.ToolResult
	argsJSON          []byte
	readOnlyKey       string
	duplicateReadOnly bool
	duplicateRepeat   int
	activityID        string
	toolCallID        string
	toolDuration      time.Duration
}

func (p *Pipeline) executeOneToolCall(s *toolLoopState, i int, tc providers.ToolCall) toolLoopOutcome {
	if outcome := s.applyBeforeToolHooks(p, i, tc); outcome != toolLoopNextStage {
		return outcome
	}
	if outcome := s.applyApprovalGate(p, i, tc); outcome != toolLoopNextStage {
		return outcome
	}
	if outcome := s.executeToolCall(p, i, tc); outcome != toolLoopNextStage {
		return outcome
	}
	return s.finishToolCall(p, i, tc)
}
