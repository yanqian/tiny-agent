# Memory Lifecycle — 讨论笔记

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论区分 Working（当前任务）、Episodic（历史经历）、Semantic（长期知识和偏好）与 Procedural（Skills/方法）Memory。这是一种分析方式，不能据此断言各框架都采用相同分类。

用户交接记录称此前讨论过 Hermes 与 OpenClaw 的 Markdown-based Memory、Memory Flush、Daily/Long-term Memory、Hybrid RAG、BM25、Vector Search、Recency Decay、MMR、Scheduled Dreaming 和 Consolidation。当前仓库没有对应官方链接、commit 或源码证据，不能将这些机制全部归属于任一项目。

候选架构将 Agent Loop（任务执行）、Memory Subsystem（经验积累）与 Dreaming Loop（长期知识整合）分开。它是未来研究方向，不代表现在创建模块。下一步核实具体项目版本、机制归属、触发时机、算法和用户编辑/删除方式。

相关问题见 [Research Backlog](../questions.md)，外部证据统一登记在 [references.md](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。
