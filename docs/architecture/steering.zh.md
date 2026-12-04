# Steering

Steering 在不等待完整 turn 结束、也不为同一会话启动并发 worker 的情况下，把新的用户输入注入活动 turn。

## 行为

Turn 执行工具批次时，GoGoClaw 在每个工具完成后检查该会话的 steering 队列。若发现消息：

1. 跳过批次中剩余工具。
2. 每个被跳过的调用收到工具结果 `Skipped due to queued user message.`。
3. 将队列消息注入下一次模型上下文。
4. 模型基于新指令继续。

当前正在执行的工具不会被中断。只有工具返回且循环到达下一个检查点时才处理 steering。

## 检查点

循环会在以下位置检查 steering：

1. 第一次模型调用前。
2. 每个工具完成后，包括批次中最后一个工具。
3. 直接 assistant 响应后，避免遗漏生成期间到达的消息。
4. 收尾前，让迟到消息启动 continuation，而不是成为孤儿。

## 会话隔离

每个活动 turn 只读取其路由后会话对应的队列，防止其他聊天、私聊对象或 Agent 的消息进入错误对话。

`Continue()` 先消费指定会话作用域，再检查兼容旧集成的 fallback 队列。活动 turn 外手动调用 `Steer()` 也使用该 fallback 队列。队列最多 10 条消息；队列满时 `Steer()` 返回错误，消息总线路径记录警告并丢弃该条 steering 消息。

## 配置

设置 `agents.defaults.steering_mode` 或 `GOGOCLAW_AGENTS_DEFAULTS_STEERING_MODE`：

| 模式 | 行为 |
| --- | --- |
| `one-at-a-time` | 默认。每个检查点只注入一条，模型可分别响应。 |
| `all` | 一次注入全部排队消息。 |

运行时访问器为 `SteeringMode()` 和 `SetSteeringMode(...)`。

## 为什么跳过剩余工具

工具可能改变外部状态。用户在批次执行中说“停止”时，继续执行剩余调用可能发送消息、写文件或启动无法撤销的无关工作；跳过也能避免继续消耗数秒生成已经过时的结果。

代价是需要 steering/中断检查时工具必须串行执行。没有 Hook、审批、重复调用或 steering 敏感工具的独立只读批次仍可走并行路径；并行只读批次期间到达的消息会在批次返回后处理。

## 带媒体的 Steering

Steering 消息可以像普通输入一样携带 `media://` 引用。引用会随会话历史持久化，并在下一次 Provider 调用前通过正常媒体管线解析。图片转换为 Provider attachment，其他媒体遵循普通入站消息规则。

## 会话处理

- 会话没有活动 turn：原子预留会话并启动 worker。
- 会话已有活动 turn：写入该 turn 的 steering 队列。
- 不同会话：在 `max_parallel_turns` 上限内并发。
- `system` 消息：同步处理，不进入 steering。

因此同一会话保持顺序，同时不需要全局 drain goroutine。

## 限制

- Steering 不能中断 Provider 调用或已经运行的工具。
- 多条消息同时到达时，`one-at-a-time` 可能需要多轮模型调用。
- 队列满时，直接 API 路径拒绝消息，消息总线路径丢弃消息。
