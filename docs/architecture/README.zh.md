# 架构

GoGoClaw 运行时当前实现契约。英文文档是基准文本；相邻 `.zh.md` 是同步维护的中文翻译。

## 从这里开始

1. [Agent 运行时](agent-refactor/README.md)：职责边界与不变式。
2. [Turn 生命周期](turn-lifecycle.md)：阶段状态机与异步投递。
3. [上下文管理](agent-refactor/context.md)：装配、预算和压缩。
4. [Session 系统](session-system.md)：路由到会话的分配与 SQLite 持久化。
5. [SubTurn](subturn.md)：子 Agent 隔离、限制和结果投递。

## 子系统

- [Steering](steering.md)：在工具调用之间向同一会话注入消息。
- [路由系统](routing-system.md)：Agent 分发、会话策略和轻量/重量模型选择。
- [运行时事件](runtime-events.md)：事件 envelope、日志过滤和事件目录。
- [Agent 自我演化](agent-self-evolution.md)：证据、草稿、审批、发布和回滚。
- [评测 Harness](harness.md)：确定性场景、故障、trace 和产品路径测试。
- [Hooks](hooks/README.md)：同步 hook 架构；协议和插件示例从该页进入。

## 文档范围

`docs/architecture/` 只描述当前代码行为。历史方案、迁移计划和调查记录位于 `docs/design/` 或 Git 历史中；未经代码确认，不得把它们视为当前行为。
