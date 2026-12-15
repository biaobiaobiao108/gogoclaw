// GoGoClaw - Ultra-lightweight personal AI agent

package agent

import "context"

// CallLLM performs an LLM call with fallback support, hook invocation, and retry logic.
// It handles PreLLM setup, the actual LLM invocation with retry, and AfterLLM processing.
// Returns Control indicating what the coordinator should do next.
func (p *Pipeline) CallLLM(
	ctx context.Context,
	turnCtx context.Context,
	ts *turnState,
	exec *turnExecution,
	iteration int,
) (Control, error) {
	if ctrl, err := p.prepareLLMCall(turnCtx, ts, exec, iteration); err != nil || ctrl != ControlContinue {
		return ctrl, err
	}
	if ctrl, err := p.invokeLLMWithRetry(ctx, turnCtx, ts, exec, iteration); err != nil || ctrl != ControlContinue {
		return ctrl, err
	}
	return p.finishLLMCall(turnCtx, ts, exec, iteration)
}
