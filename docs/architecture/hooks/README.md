# Hooks

Hooks extend the agent at defined runtime boundaries. GoGoClaw supports in-process hooks and out-of-process hooks using JSON-RPC over stdio.

Detailed references:

- [JSON-RPC protocol](hook-json-protocol.md): request and response shapes for every stage.
- [Plugin tool injection](plugin-tool-injection.md): complete external-hook and in-process examples, media handling, and security notes.

## Hook Types

| Type | Interface | Stage | Can change data |
| --- | --- | --- | --- |
| Runtime observer | `RuntimeEventObserver` | Every published runtime event | No |
| LLM interceptor | `LLMInterceptor` | `before_llm` / `after_llm` | Yes |
| Tool interceptor | `ToolInterceptor` | `before_tool` / `after_tool` | Yes |
| Tool approver | `ToolApprover` | `approve_tool` | Returns allow, deny, or human approval |

The synchronous interception points are `before_llm`, `after_llm`, `before_tool`, `after_tool`, and `approve_tool`. Other activity is available through runtime events.

## Actions

| Action | Valid stage | Effect |
| --- | --- | --- |
| `continue` | `before_llm`, `after_llm`, `before_tool`, `after_tool` | Keep the current request/result |
| `modify` | LLM and tool interceptors | Use the hook's modified request/response |
| `respond` | `before_tool` | Return a tool result and skip normal tool execution |
| `deny_tool` | `before_tool` | Reject execution with an error result |
| `abort_turn` | `before_llm`, `after_llm`, `before_tool`, `after_tool` | End the current turn with an error |
| `hard_abort` | `before_llm`, `after_llm`, `before_tool`, `after_tool` | Cancel the current turn tree, including child sub-turns |

`approve_tool` returns an `ApprovalDecision`; it does not accept these action values.

`respond` is how an external hook can expose a plugin tool without registering a Go tool. The hook owns the result content and any security checks for that implementation.

## Ordering And Timeouts

`HookManager` orders hooks by:

1. In-process hooks before process hooks.
2. Lower `priority` first within the same source.
3. Hook name as the final tie-breaker.

Timeout defaults live under `hooks.defaults`:

- `observer_timeout_ms`
- `interceptor_timeout_ms`
- `approval_timeout_ms`

Per-process `timeout_ms` is not supported; the category defaults apply.

## Configuration

```json
{
  "hooks": {
    "enabled": true,
    "processes": {
      "review_gate": {
        "enabled": true,
        "priority": 100,
        "transport": "stdio",
        "command": ["python3", "/abs/path/review_gate.py"],
        "observe": ["agent.tool.exec_start", "agent.tool.exec_end"],
        "intercept": ["before_tool", "approve_tool"],
        "env": {
          "GOGOCLAW_HOOK_LOG_FILE": "/tmp/gogoclaw-hook.log"
        }
      }
    }
  }
}
```

`hooks.builtins.<name>` accepts `enabled`, `priority`, and `config`. A builtin name only resolves when its factory is compiled into the binary.

`hooks.processes.<name>` accepts:

- `enabled`
- `priority`
- `transport` (`stdio` only)
- `command`
- `dir`
- `env`
- `observe`
- `intercept`

## Process Protocol

- GoGoClaw starts the hook process and exchanges one JSON object per line.
- `hook.hello` completes the handshake; startup fails if it does not complete.
- `hook.runtime_event` is a notification and has no response.
- `before_llm`, `after_llm`, `before_tool`, `after_tool`, and `approve_tool` are request/response calls.
- The hook cannot initiate RPCs back into GoGoClaw. It cannot send channel messages or mutate host state except through the response action for the current stage.

See [hook-json-protocol.md](hook-json-protocol.md) for exact fields and complete frames.

## Verification

1. Confirm `hooks.enabled` and the specific builtin/process is enabled.
2. Confirm the command path and working directory.
3. Confirm the desired stage appears in `intercept`; event observation appears in `observe`.
4. Send a request that reaches that stage.
5. Inspect the hook log and gateway log. `hook.hello` alone means the process started but no configured stage has been reached.

For a working external-hook example, use [plugin-tool-injection.md](plugin-tool-injection.md).

## Security And Limits

Hooks run trusted code and can rewrite model/tool requests, return tool results, or alter approval decisions. Review external hooks before enabling them and keep their environment free of unnecessary credentials.

The built-in `tools.approval` flow persists approval requests and decisions in the turn checkpoint. If the process restarts with an approval pending, the turn is interrupted; GoGoClaw does not silently retry the tool.

The hook system is intended for LLM request rewriting, tool argument normalization, pre-execution approval, auditing, and plugin tools. It is not a full inbound/outbound channel interception layer.
