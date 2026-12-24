# Agent Loop — 讨论笔记

[简体中文](../zh-CN/research/01-agent-loop.md)

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论模型是 LLM、Tools、Memory 与 Loop；`_step()` 表示一次迭代，`run()` 管理整个执行过程。这是概念模型和命名线索，不是已经确认的 Go API，也不意味着第一版要实现持久化 Memory。

待讨论最小执行场景、完成信号、最大步数、工具失败处理、时间与 Token 预算。第一篇只需证明受控循环可以工作，具体范围由用户确认。

相关问题见 [Research Backlog](../questions.md)，外部证据统一登记在 [references.md](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。
