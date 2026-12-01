# Steering & Interruptions — 讨论笔记

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论以消费时机区分 Steering Queue 与 Follow-up Queue：前者在当前任务 Safe Point 注入消息，后者在当前任务结束后消费。倾向通过 UI/API 明确指定投递语义，消息内容与路由分离。这是设计倾向，尚未采纳具体队列实现。

Steering 改变执行意图；Cancellation 尝试终止正在执行的工作，不能保证撤销外部副作用。待研究 Safe Point、并发控制、退出竞态、未执行 Tool Call 拦截、运行中取消和副作用补偿。

相关问题见 [Research Backlog](../questions.md)，外部证据统一登记在 [references.md](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。
