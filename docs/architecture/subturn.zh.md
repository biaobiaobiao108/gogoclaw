# SubTurn

SubTurn 在隔离的临时会话中运行受限的子 Agent，用于同步子任务、后台 `spawn` 工作和向指定 peer agent 委派任务。

## 隔离与限制

- 子任务以 `NoHistory` 和临时会话存储运行；子任务消息不会进入持久会话历史。
- 临时历史最多保留 50 条消息。
- 嵌套深度上限为 3。
- 每个父 turn 最多并发 5 个 sub-turn；等待并发槽位的超时为 30 秒。
- 子任务默认超时为 5 分钟。
- `MaxContextRunes`：`0` 使用模型上下文窗口的 75%，`-1` 禁用软截断，正数表示显式上限。

子任务使用独立上下文并具备自身超时保护。父任务优雅完成时，`Critical` 子任务可以继续运行；硬中止会级联到全部子级和孙级任务。

## 同步与异步

| 模式 | 结果路径 | 用途 |
| --- | --- | --- |
| 同步（`Async: false`） | 直接返回调用方 | 父任务继续前必须取得结果 |
| 异步（`Async: true`） | 进入统一异步投递，同时仍返回调用方 | 父任务可在后续模型调用前消费结果 |

`Async` 不会让调用变为非阻塞，生产者仍会等待 sub-turn 完成。`spawn` 通过 async callback 实现真正的后台执行；`subagent` 同步等待；`delegate` 同步调用指定 peer agent。

## 关键配置

`SubTurnConfig` 字段：

| 字段 | 含义 |
| --- | --- |
| `Model` | 模型标识；除非由 `TargetAgentID` 提供，否则必填 |
| `TargetAgentID` | 以指定 Agent 运行，并使用其工作区、模型、工具和 system prompt |
| `Tools` | 显式子工具集；为空继承父工具，非空时不会与父工具合并 |
| `SystemPrompt` | 作为第一条 user 消息发送的任务文本 |
| `ActualSystemPrompt` | 可选的子 Agent system prompt 覆盖 |
| `MaxTokens` | 输出上限 |
| `Async` | 结果同时进入父 turn 队列 |
| `Critical` | 父任务优雅完成后继续运行 |
| `Timeout` | 子任务超时 |
| `MaxContextRunes` | 上文所述的软上下文上限 |

## 结果投递

所属 turn 使用一个由工具和 sub-turn 共享的异步投递队列。

1. 活动 turn 在下一次模型调用前消费一次队列，并以 `[SubTurn Result]` 注入结果。
2. Turn 已停止时，结果暂存到 turn 注销，再作为 follow-up 入站 turn 发布。
3. 硬中止会丢弃待投递结果并发出 `agent.subturn.orphan`。
4. 16 项队列只是快速路径，不是持久化边界；队列溢出不会阻塞生产者。

## 生命周期

活动 turn 按 session key 注册。Worker 启动前通过 `LoadOrStore` 写入 reservation sentinel，防止同一会话的两条消息启动并发 turn。Worker 随后用真实 `turnState` 替换 sentinel，清理时移除。

同一会话已有活动 turn 时，新入站消息进入 steering，不创建第二个 worker。不同会话可在 `max_parallel_turns` 上限内并发执行。

## 上下文与错误

每次 Provider 调用前，GoGoClaw 按 `MaxContextRunes` 进行软截断。SubTurn 不启用 Provider 上下文超限压缩；超限会返回错误。Provider 因输出长度停止时属于终态，会返回截断内容和标准提示，不进行重试。

主要错误：

- `ErrDepthLimitExceeded`
- `ErrInvalidSubTurnConfig`
- `ErrConcurrencyTimeout`
- 父子 context 取消

## 运行时事件

| 事件 | 触发条件 |
| --- | --- |
| `agent.subturn.spawn` | 子任务初始化 |
| `agent.subturn.end` | 子任务完成或失败 |
| `agent.subturn.result_delivered` | 活动父队列接受结果 |
| `agent.subturn.orphan` | 结果无法关联到活动父任务 |

周边机制见 [Turn 生命周期](turn-lifecycle.md)、[Steering](steering.md) 和 [运行时事件](runtime-events.md)。
