# 上下文管理

上下文管理保证模型请求不超过上下文窗口，同时不删除持久化 transcript。它由两个协作层组成：

- `ContextManager` 存储并装配会话上下文，在策略要求时执行压缩。
- `ContextBuilder` 将装配后的历史与各种 prompt 来源转换为最终 Provider 消息。

默认 manager 是 `legacy`。设置 `agents.defaults.context_manager: "seahorse"` 可启用分层 Seahorse 存储与检索工具。未知 manager 或工厂失败会回退到 legacy。

## 请求预算

上下文窗口由以下部分组成：

| 区域 | 来源 | 是否作为会话消息存储 |
| --- | --- | --- |
| 静态 system prompt | 身份、工作区指令、技能目录、记忆 | 否 |
| 动态上下文 | 时间、运行时、频道、发送者、摘要、turn overlay | 否 |
| 会话历史 | User、assistant 和 tool 消息 | 是 |
| 工具定义 | 当前 turn 过滤后的工具 schema | 否 |
| 输出预留 | `MaxTokens` | 否 |

请求必须为输出预留空间：

```text
input_budget = context_window - max_tokens
```

未设置时，`ContextWindow` 默认为 `MaxTokens` 的四倍。

## 装配流程

```text
ContextManager.Assemble
  -> history + summary
  -> ContextBuilder.BuildMessagesFromPrompt
  -> prompt parts / contributors / active skills / memory / dynamic context
  -> media resolution
  -> proactive budget check
  -> provider call
```

`BuildMessagesFromPrompt` 是最终消息的唯一装配者。它把有序 prompt parts 合成一个 system message，再追加清理后的历史与当前用户消息。没有按请求改变技能或工具限制时，静态 prompt parts 会被缓存。

会话历史只包含 `user`、`assistant` 和 `tool` 角色。摘要与 system 指令在请求时注入。任何裁剪、估算或压缩历史的代码都不能假定历史中存在 system message。

## Turn 边界

一个 turn 是一次用户请求及其后续模型/工具迭代，直到最终 assistant 回复。在历史中，user 消息标识 turn 起点。

Turn 边界是常规压缩切点，因为切开 assistant tool call 与其 tool result 会产生非法 transcript。没有安全边界时，请求时压缩会摘要当前活动 turn，而不是任意切片。

## 压缩路径

### Turn 结束后摘要

Turn 完成后，`ContextManager.Compact` 收到 `summarize`。Legacy manager 异步压缩较旧 turn；Seahorse 更新摘要树和检索索引。失败只记录日志，源历史仍可使用。

### 主动预算检查

首次 Provider 调用前，`SetupTurn` 使用实际消息、过滤后的工具定义和输出预留检查窗口。超限时以 `proactive_budget` 调用 `Compact`，重新装配并重建 prompt。

### 请求时活动 turn 适配

如果重建后的请求仍然过大，`fitContextForRequest` 会先丢弃旧的完整 turn，再摘要活动 turn 中已经完成的工作。被摘要消息中的媒体和附件会单独保留，模型仍可对其推理。摘要失败时保留源上下文并让 turn 明确失败，不能伪装成已成功压缩。

### Provider 重试

Provider 报上下文溢出时，turn pipeline 以 `llm_retry` 调用 `Compact`。Legacy 在安全边界上进行激进压缩；Seahorse 在预算可用时使用 `CompactUntilUnder`。

## Manager 差异

`legacyContextManager`

- 直接从 `SessionStore` 读取历史和摘要。
- 在安全边界执行压缩与 LLM 摘要。
- 完整 transcript 保留在 SQLite，通过摘要提交推进逻辑跳过前缀。

`seahorseContextManager`

- 在同一 `sessions.db` 中保存派生消息、摘要和检索数据。
- 首次使用会话时从 canonical history 核对，而不是在 gateway 启动时加载全部会话。
- 在预算内装配摘要层级与原始消息，并注册 grep/expand 检索工具。
- 清理 Seahorse 状态和所属 Agent 的会话历史。

## Token 估算

估算刻意保持启发式，使用共享 tokenizer 统计消息内容、reasoning、tool calls、tool-call ID、媒体项、消息开销和工具 schema 文本。Provider 专属 tokenizer 与图片成本可能不同，因此主动检查之外仍需重试压缩兜底。

## 已知限制

- 不同 Provider 和多媒体输入的估算准确度不同。
- 即使保留必要事实，摘要仍可能损失细节。
- 不可中断的 Provider 调用可能在观察到迟到上下文错误前已经消耗输入。
- 模型上下文压缩不会改变历史、导出、搜索或分支功能看到的完整 transcript。

## 相关文件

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
