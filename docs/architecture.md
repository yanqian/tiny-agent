# 架构边界

状态：初始化规划，尚无运行实现。

初期计划由 CLI 接收输入，Agent Loop 协调 LLM API 与工具调用。消息上下文先保存在内存中；工具系统采用 Go interface 与 map 的简单组合。具体接口与错误语义将在对应文章设计阶段确定。

## 当前目录职责

- `cmd/tiny-agent/`：CLI 入口。
- `internal/agent/`：循环及终止条件。
- `internal/llm/`：模型 API 适配与消息类型，边界待设计。
- `internal/tool/`：工具定义、注册与执行。

第一阶段目录已添加最小实现；作者确认本地验证通过。暂不引入 Memory、Permission、Steering、Session、Skills 或 Subagents 模块。未来根据文章要解决的实际问题加入。

历史讨论已整理到 [研究索引](research/README.md)，具体背景见 [交接记录](handoff.md)。候选 ContextManager、队列、权限与记忆子系统尚未成为实现决策；重要边界先讨论，再更新本文与对应规格。
