# Permission & Security — 讨论笔记

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论原则：LLM 不应成为最终权限决策者。候选流程在 Tool Call 与 Tool Executor 之间加入 PermissionManager，返回 ALLOW / ASK / DENY；策略考虑 Subject、Action、Resource、Scope、Arguments 与 Task Context。

候选能力包括 Policy Engine、Permission Grant、Approval Manager、Audit Log、Sandbox、Least Privilege 和 Subagent 权限继承。授权生命周期考虑 Once、Task、Session、Persistent；Once 需要原子消费，审批绑定具体操作和参数，恢复时重新检查权限。

长时间审批的设计倾向是持久化 Checkpoint、进入 WAITING_APPROVAL 并释放执行资源；这依赖尚未设计的 Session/State 机制，不能提前视为当前实现要求。

讨论用 PermissionManager 表达允许做什么，用 Sandbox 限制实际能力。Steering 改变意图，权限撤销改变能力；两者协作、撤销生效边界和执行竞态仍需实验。

相关问题见 [Research Backlog](../questions.md)，外部证据统一登记在 [references.md](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。
