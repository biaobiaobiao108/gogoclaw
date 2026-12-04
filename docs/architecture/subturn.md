# SubTurn

SubTurn runs a bounded child agent in an isolated ephemeral session. It is used for synchronous subtasks, background `spawn` work, and delegation to a configured peer agent.

## Isolation And Limits

- The child runs with `NoHistory` and an ephemeral session store; no child messages enter durable session history.
- Ephemeral history keeps at most 50 messages.
- Nested depth is limited to 3.
- One parent turn admits at most 5 concurrent sub-turns; slot acquisition times out after 30 seconds.
- The default child timeout is 5 minutes.
- `MaxContextRunes`: `0` uses 75% of the model context window, `-1` disables soft truncation, and a positive value is an explicit limit.

Children have independent contexts and timeout protection. A graceful parent finish allows `Critical` children to continue; a hard abort cascades to all children and grandchildren.

## Sync And Async

| Mode | Result path | Use |
| --- | --- | --- |
| Synchronous (`Async: false`) | Returned directly to the caller | The parent needs the result before continuing |
| Asynchronous (`Async: true`) | Queued through unified async delivery and also returned | The parent can consume the result before a later model call |

`Async` does not make the call non-blocking. The producer still waits for the sub-turn to finish. The `spawn` tool provides true background execution by running the work through its async callback; `subagent` waits synchronously; `delegate` targets a named peer agent synchronously.

## Key Configuration

`SubTurnConfig` contains:

| Field | Meaning |
| --- | --- |
| `Model` | Model identifier; required unless `TargetAgentID` supplies it |
| `TargetAgentID` | Run as the named agent, using its workspace, model, tools, and system prompt |
| `Tools` | Explicit child tool set; empty inherits the parent's tools, non-empty never merges with them |
| `SystemPrompt` | Task text sent as the first user message |
| `ActualSystemPrompt` | Optional child system-prompt override |
| `MaxTokens` | Output limit |
| `Async` | Also queue the result for the parent |
| `Critical` | Survive graceful parent completion |
| `Timeout` | Child execution timeout |
| `MaxContextRunes` | Soft context limit described above |

## Result Delivery

The owning turn has one async delivery queue shared by tools and sub-turns.

1. A live turn drains the queue once before its next model call and injects the result as `[SubTurn Result]`.
2. A stopped turn parks the result until it unregisters, then publishes a follow-up inbound turn.
3. A hard abort discards pending delivery and emits `agent.subturn.orphan`.
4. The 16-item queue is a fast path, not a durability boundary; producers never block on overflow.

## Lifecycle

Active turns are registered by session key. A reservation sentinel is installed with `LoadOrStore` before a worker starts, preventing two messages for the same session from starting concurrent turns. The worker replaces the sentinel with its `turnState`; cleanup removes it.

If a turn is already active for the session, a new inbound message enters steering instead of creating another worker. Different sessions may run concurrently up to `max_parallel_turns`.

## Context And Errors

Before each provider call, GoGoClaw applies `MaxContextRunes` as a soft trim. Provider context-overflow compaction is not available to SubTurns; overflow returns an error. A provider output-length stop is terminal and returns the truncated content with the standard notice; it is not retried.

Primary error conditions:

- `ErrDepthLimitExceeded`
- `ErrInvalidSubTurnConfig`
- `ErrConcurrencyTimeout`
- Parent/child context cancellation

## Runtime Events

| Event | Trigger |
| --- | --- |
| `agent.subturn.spawn` | Child initialized |
| `agent.subturn.end` | Child completed or failed |
| `agent.subturn.result_delivered` | Result accepted by the live parent queue |
| `agent.subturn.orphan` | Result cannot be associated with a live parent |

See [Turn Lifecycle](turn-lifecycle.md), [Steering](steering.md), and [Runtime Events](runtime-events.md) for the surrounding mechanisms.
