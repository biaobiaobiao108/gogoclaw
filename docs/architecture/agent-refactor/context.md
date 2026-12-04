# Context Management

Context management keeps a model request inside its context window without deleting the durable transcript. It has two cooperating layers:

- `ContextManager` stores and assembles session context, then compacts it when policy requires.
- `ContextBuilder` turns assembled history plus prompt sources into the final provider messages.

The default manager is `legacy`. Set `agents.defaults.context_manager` to `seahorse` to use the hierarchical Seahorse store and retrieval tools. An unknown manager or factory error falls back to legacy.

## Request Budget

The context window is shared by:

| Region | Source | Stored as session message |
| --- | --- | --- |
| Static system prompt | Identity, workspace instructions, skills catalog, memory | No |
| Dynamic context | Time, runtime, channel, sender, summary, turn overlays | No |
| Session history | User, assistant, and tool messages | Yes |
| Tool definitions | Current turn's filtered tool schemas | No |
| Output reserve | `MaxTokens` | No |

The request must leave room for the output reserve:

```text
input_budget = context_window - max_tokens
```

When unset, `ContextWindow` defaults to four times `MaxTokens`.

## Assembly Flow

```text
ContextManager.Assemble
  -> history + summary
  -> ContextBuilder.BuildMessagesFromPrompt
  -> prompt parts / contributors / active skills / memory / dynamic context
  -> media resolution
  -> proactive budget check
  -> provider call
```

`BuildMessagesFromPrompt` is the only final message assembler. It emits one system message composed from ordered prompt parts, followed by sanitized history and the current user message. Static prompt parts are cached when no per-request skill/tool restriction changes them.

Session history contains only `user`, `assistant`, and `tool` roles. Summary and system instructions are injected at request time. Code that trims, estimates, or compacts history must not assume a system message is present.

## Turn Boundaries

A turn is one user request and the following model/tool iterations ending in a final assistant response. In history, user messages identify turn starts.

Turn boundaries are the normal cut points for compaction because cutting between an assistant tool call and its tool result produces an invalid transcript. When no safe boundary exists, request-time compaction summarizes the active turn instead of arbitrarily slicing it.

## Compaction Paths

### Post-turn summarization

After a completed turn, `ContextManager.Compact` receives `summarize`. The legacy manager compacts older turns asynchronously; Seahorse updates its summary tree and retrieval index. Failures are logged and leave the source history available.

### Proactive budget check

Before the first provider call, `SetupTurn` checks actual messages, filtered tool definitions, and the output reserve. If they exceed the window, it calls `Compact` with `proactive_budget`, re-assembles, and rebuilds the prompt.

### Request-time active-turn fitting

If a rebuilt request is still too large, `fitContextForRequest` first drops old complete turns, then summarizes completed work inside the active turn. Media and attachments from summarized messages are retained separately so the model can still reason about them. If summarization fails, the source context is kept and the turn fails visibly instead of claiming a compacted success.

### Provider retry

When a provider reports context overflow, the turn pipeline calls `Compact` with `llm_retry`. Legacy performs aggressive safe-boundary compression; Seahorse uses `CompactUntilUnder` when a budget is available.

## Manager Differences

`legacyContextManager`

- Reads history and summary directly from `SessionStore`.
- Performs safe-boundary compression and LLM summarization.
- Keeps the complete transcript in SQLite and advances the logical skipped prefix through summary commits.

`seahorseContextManager`

- Stores derived messages, summaries, and retrieval data in the same `sessions.db`.
- Reconciles a session from canonical history on first use, not at gateway startup.
- Assembles a budgeted hierarchy of summaries plus raw messages and registers grep/expand retrieval tools.
- Clears both Seahorse state and the owning session history.

## Token Estimation

Estimation is intentionally heuristic. It uses the shared tokenizer and counts message content, reasoning, tool calls, tool-call IDs, media items, message overhead, and tool schema text. Provider-specific tokenization and image costs can differ, so proactive checks are backed by retry compaction.

## Known Limits

- Estimate accuracy varies by provider and multimodal input.
- Summary quality can omit nuance even when the required facts are preserved.
- Uninterruptible provider calls may still consume input before a late context error is observed.
- Model-context compaction does not alter the full transcript exposed by history, export, search, or branch features.

## Related Files

- `pkg/agent/context_manager.go`
- `pkg/agent/context_legacy.go`
- `pkg/agent/context_seahorse.go`
- `pkg/agent/context_active_compact.go`
- `pkg/agent/context_request.go`
- `pkg/agent/context.go`
- `pkg/agent/prompt.go`
- `pkg/session`
- `pkg/memory`
- `pkg/seahorse`
