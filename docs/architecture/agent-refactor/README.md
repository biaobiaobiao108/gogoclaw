# Agent Runtime

This directory documents the current agent runtime. It describes ownership boundaries and invariants; file-by-file migration history belongs in Git history, not here.

## Responsibilities

| Layer | Primary code | Owns | Must not own |
| --- | --- | --- | --- |
| `AgentLoop` | `agent.go`, `agent_*.go` | Message intake, routing, worker lifecycle, outbound delivery, shared dependencies | Turn phase transitions or provider-specific context policy |
| Turn coordinator | `turn_coord.go`, `turn_state.go` | One turn's state machine, cancellation, interrupt handling, async delivery, terminal result | Storage-specific assembly or tool implementation details |
| Pipeline | `pipeline_*.go` | Setup, model calls, tool execution, finalization | Moving the turn between lifecycle phases |
| Context manager | `context_manager.go`, `context_legacy.go`, `context_seahorse.go` | Session-backed context assembly, compaction, ingestion, clear | Building the final system prompt or provider messages |
| Context builder | `context*.go`, `prompt*.go` | Prompt parts, active skills, memory/dynamic context, final provider messages | Persisting or compressing session history |
| Capabilities | `pkg/tools`, `pkg/skills`, `pkg/mcp` | Tool registration, skill discovery/loading, MCP connections and discovery | Agent lifecycle or session persistence |

## Invariants

- One session has at most one active turn. New messages for an active session enter steering; different sessions may run concurrently up to the configured limit.
- Only the coordinator changes phases. Pipeline stages report control decisions back to it.
- `ContextManager` is selected by `agents.defaults.context_manager`; an empty value or `legacy` uses `legacyContextManager`. Unknown or failed factories fall back to legacy with a warning.
- `ContextBuilder` is the sole assembler of the final provider message array and system-prompt blocks.
- Durable session history never contains system messages. Summary is stored separately and injected during prompt assembly.
- Compaction must preserve complete tool-call/result sequences where a safe turn boundary exists. A failed summary attempt retains the source context instead of silently truncating it.
- The full transcript stays available in `sessions.db`; model-context truncation is a logical view, not deletion of user history.
- Skill discovery uses `name` and `description`; full `SKILL.md` content is loaded only when the skill is active.

## Change Rules

- Put new behavior in the layer that already owns that responsibility. Do not add a parallel event, context, or tool pipeline.
- A semantic change to Agent, turn, context, or capability behavior requires an update to these docs and a focused test.
- Use `pkg/harness` for turn lifecycle, steering, async delivery, restart, and fault-injection behavior.
- Update the English document and its `.zh.md` pair together.

## Related Documents

- [Turn Lifecycle](../turn-lifecycle.md)
- [Context](context.md)
- [Steering](../steering.md)
- [SubTurn](../subturn.md)
- [Session System](../session-system.md)
- [Runtime Events](../runtime-events.md)
