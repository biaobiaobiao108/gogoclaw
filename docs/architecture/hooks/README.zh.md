# Hooks

Hook 在运行时定义的边界上扩展 Agent。GoGoClaw 支持进程内 Hook，以及通过 `JSON-RPC over stdio` 运行的外部进程 Hook。

详细参考：

- [JSON-RPC 协议](hook-json-protocol.zh.md)：每个阶段的请求和响应结构。
- [插件工具注入](plugin-tool-injection.zh.md)：完整外部 Hook、进程内 Hook、媒体处理和安全说明。

## Hook 类型

| 类型 | 接口 | 阶段 | 可修改数据 |
| --- | --- | --- | --- |
| Runtime observer | `RuntimeEventObserver` | 每个已发布的运行时事件 | 否 |
| LLM interceptor | `LLMInterceptor` | `before_llm` / `after_llm` | 是 |
| Tool interceptor | `ToolInterceptor` | `before_tool` / `after_tool` | 是 |
| Tool approver | `ToolApprover` | `approve_tool` | 返回允许、拒绝或人工审批 |

同步拦截点只有 `before_llm`、`after_llm`、`before_tool`、`after_tool` 和 `approve_tool`。其他活动通过运行时事件观察。

## Action

| Action | 可用阶段 | 效果 |
| --- | --- | --- |
| `continue` | `before_llm`、`after_llm`、`before_tool`、`after_tool` | 保持当前请求/结果 |
| `modify` | LLM 与工具 interceptor | 使用 Hook 修改后的请求/响应 |
| `respond` | `before_tool` | 直接返回工具结果并跳过正常工具执行 |
| `deny_tool` | `before_tool` | 以错误结果拒绝执行 |
| `abort_turn` | `before_llm`、`after_llm`、`before_tool`、`after_tool` | 以错误结束当前 turn |
| `hard_abort` | `before_llm`、`after_llm`、`before_tool`、`after_tool` | 取消当前 turn 树，包括子 sub-turn |

`approve_tool` 返回 `ApprovalDecision`，不接受上述 action 值。

`respond` 让外部 Hook 无需注册 Go Tool 就能提供插件工具。Hook 自己负责结果内容和该实现的安全检查。

## 顺序与超时

`HookManager` 按以下顺序执行：

1. 进程内 Hook 优先于进程 Hook。
2. 同一来源按较小 `priority` 优先。
3. 最后按 Hook 名称排序。

超时默认值位于 `hooks.defaults`：

- `observer_timeout_ms`
- `interceptor_timeout_ms`
- `approval_timeout_ms`

不支持进程级 `timeout_ms`，统一使用对应类别的默认值。

## 配置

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

`hooks.builtins.<name>` 接受 `enabled`、`priority` 和 `config`。只有工厂已经编译进二进制时，builtin 名称才能解析。

`hooks.processes.<name>` 接受：

- `enabled`
- `priority`
- `transport`（仅 `stdio`）
- `command`
- `dir`
- `env`
- `observe`
- `intercept`

## 进程协议

- GoGoClaw 启动 Hook 进程，每行交换一个 JSON object。
- `hook.hello` 完成握手；未完成时启动失败。
- `hook.runtime_event` 是通知，不需要响应。
- `before_llm`、`after_llm`、`before_tool`、`after_tool` 和 `approve_tool` 是请求/响应调用。
- Hook 不能反向向 GoGoClaw 发起 RPC，也不能通过协议直接发送频道消息；它只能通过当前阶段允许的响应 Action 影响宿主。

完整字段和帧示例见 [hook-json-protocol.zh.md](hook-json-protocol.zh.md)。

## 验证

1. 确认 `hooks.enabled` 和具体 builtin/process 已启用。
2. 确认命令路径与工作目录。
3. 确认目标阶段位于 `intercept`；事件观察位于 `observe`。
4. 发送能够到达该阶段的请求。
5. 检查 Hook 日志与 gateway 日志。只看到 `hook.hello` 表示进程已启动，但尚未触发已配置阶段。

可直接运行的外部 Hook 示例见 [plugin-tool-injection.zh.md](plugin-tool-injection.zh.md)。

## 安全与边界

Hook 运行可信代码，可以改写模型/工具请求、直接返回工具结果或改变审批决策。启用前审查外部 Hook，并避免向其环境注入无关凭据。

内置 `tools.approval` 流程会把审批请求和决策持久化到 turn checkpoint。进程重启时若审批仍未完成，turn 会被中断；GoGoClaw 不会静默重试该工具。

Hook 系统适用于 LLM 请求改写、工具参数规范化、执行前审批、审计和插件工具，不是完整的入站/出站频道拦截层。
