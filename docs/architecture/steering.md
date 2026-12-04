# Steering

Steering injects new user input into an active turn without waiting for the complete turn to finish or starting a concurrent worker for the same session.

## Behavior

When a turn is executing a tool batch, GoGoClaw checks the session steering queue after each tool. If a message is queued:

1. Remaining tools in the batch are skipped.
2. Each skipped call receives the tool result `Skipped due to queued user message.`
3. Queued messages are injected into the next model context.
4. The model continues with the new instruction.

The currently executing tool is not interrupted. Steering is observed only when that tool returns and the loop reaches its next polling point.

## Polling Points

The loop checks steering:

1. Before the first model call.
2. After every tool completes, including the final call in a batch.
3. After a direct assistant response, so a message that arrived during generation is not left unread.
4. Before finalization, so a late message starts a continuation instead of being orphaned.

## Scoped Queues

Each active turn reads its routed session queue. This prevents messages from another chat, DM peer, or routed agent from entering the wrong conversation.

`Continue()` first consumes the requested session scope, then checks the legacy fallback queue used by older integrations. Manual `Steer()` calls made outside an active turn also use that fallback queue. The queue holds at most 10 messages; `Steer()` returns an error when full. The bus path logs a full-queue warning and drops that steering message.

## Configuration

Set `agents.defaults.steering_mode` or `GOGOCLAW_AGENTS_DEFAULTS_STEERING_MODE`:

| Mode | Behavior |
| --- | --- |
| `one-at-a-time` | Default. Inject one queued message per polling cycle so the model can react to each separately. |
| `all` | Drain all queued messages into one injection. |

Runtime accessors are `SteeringMode()` and `SetSteeringMode(...)`.

## Why Remaining Tools Are Skipped

Tools can change external state. If the user says “stop” while a batch is running, executing the remaining calls may send a message, write a file, or start unrelated work that cannot be undone. Skipping also avoids spending seconds on results that the new instruction makes obsolete.

The trade-off is sequential tool execution whenever steering/interrupt checks are required. Independent read-only batches may still use the parallel path when no hooks, approvals, duplicate calls, or steering-sensitive tools require serial execution. If a message arrives during a parallel read-only batch, the loop handles it when that batch returns.

## Steering With Media

Steering messages may carry the same `media://` references as normal input. References are persisted with session history and resolved through the normal media pipeline immediately before the next provider call. Images become provider attachments; other media refs follow the same rules as ordinary inbound messages.

## Session Processing

- No active turn for the session: reserve the session atomically and start a worker.
- Active turn for the session: enqueue into that turn's steering queue.
- Different sessions: run concurrently up to `max_parallel_turns`.
- `system` messages: process synchronously and do not enter steering.

This keeps same-session ordering without a global drain goroutine.

## Limitations

- Steering cannot interrupt a provider call or an already-running tool.
- `one-at-a-time` can require multiple model iterations when several messages arrive together.
- A full steering queue rejects the message in the direct API path and drops it in the bus path.
