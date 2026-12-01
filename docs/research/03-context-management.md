# Context Management — 讨论笔记

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论认为完整历史不断追加会扩大每次请求。若第 k 次请求输入为 b + kd 个 Token（b 为固定基础输入，d 为每轮固定增量），n 次累计输入为 nb + dn(n+1)/2。在线性增长且不截断的假设下，单次为 O(n)，累计为 O(n²)。这是条件性推导，不是实测成本；缓存、不同价格、可变工具输出与压缩会影响实际费用。

讨论主张将持久化历史 Memory 与当前推理的有界 Context Working Set 分离。这里的 Memory 定义用于该讨论，不应直接与所有框架的术语等同。

候选职责：Token Counter、Context Builder、Truncation Policy、Compactor、Memory Retriever。计数、截断与预算可以用确定性代码；需要语义总结时再考虑辅助 LLM。组件是否独立、何时压缩以及如何保留工具调用关系均待设计。

相关问题见 [Research Backlog](../questions.md)，外部证据统一登记在 [references.md](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。
