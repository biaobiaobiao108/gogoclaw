# Agent 运行时

本目录记录当前 Agent 运行时的职责边界和不变式。逐文件迁移历史属于 Git 历史，不再作为架构文档维护。

## 职责

| 层 | 主要代码 | 负责 | 不应负责 |
| --- | --- | --- | --- |
| `AgentLoop` | `agent.go`、`agent_*.go` | 消息入口、路由、worker 生命周期、出站投递、共享依赖 | Turn 阶段转换或 Provider 专属上下文策略 |
| Turn coordinator | `turn_coord.go`、`turn_state.go` | 单个 turn 的状态机、取消、中断处理、异步投递、终态结果 | 存储相关装配或工具实现细节 |
| Pipeline | `pipeline_*.go` | 初始化、模型调用、工具执行、收尾 | 自行推进 turn 生命周期阶段 |
| Context manager | `context_manager.go`、`context_legacy.go`、`context_seahorse.go` | 基于会话存储的上下文装配、压缩、写入和清理 | 构建最终 system prompt 或 Provider 消息 |
| Context builder | `context*.go`、`prompt*.go` | Prompt parts、active skills、记忆和动态上下文、最终 Provider 消息 | 持久化或压缩会话历史 |
| 能力层 | `pkg/tools`、`pkg/skills`、`pkg/mcp` | 工具注册、技能发现与加载、MCP 连接和发现 | Agent 生命周期或会话持久化 |

## 不变式

- 一个会话最多只有一个活动 turn。活动会话的新消息进入 steering；不同会话可在配置上限内并发运行。
- 只有 coordinator 改变 turn 阶段；Pipeline 阶段只返回控制决策。
- `ContextManager` 由 `agents.defaults.context_manager` 选择；空值或 `legacy` 使用 `legacyContextManager`。未知名称或工厂失败会记录警告并回退到 legacy。
- `ContextBuilder` 是最终 Provider 消息数组和 system-prompt blocks 的唯一装配者。
- 持久化会话历史不包含 system message。摘要单独存储，并在 prompt 装配时注入。
- 存在安全 turn 边界时，压缩必须保留完整的 tool-call/result 序列。摘要失败时保留原始上下文，不能静默截断。
- 完整 transcript 始终保存在 `sessions.db`；模型上下文裁剪只是逻辑视图，不删除用户历史。
- 技能发现只使用 `name` 和 `description`；完整 `SKILL.md` 内容仅在技能激活后加载。

## 变更规则

- 新行为应进入已经拥有该职责的层。不要新增并行的 event、context 或 tool pipeline。
- 改变 Agent、turn、context 或 capability 语义时，必须同步更新这些文档并增加针对性测试。
- Turn 生命周期、steering、异步投递、重启和故障注入行为使用 `pkg/harness` 验证。
- 英文文档与对应 `.zh.md` 必须同步修改。

## 相关文档

- [Turn 生命周期](../turn-lifecycle.md)
- [上下文](context.md)
- [Steering](../steering.md)
- [SubTurn](../subturn.md)
- [Session 系统](../session-system.md)
- [运行时事件](../runtime-events.md)
