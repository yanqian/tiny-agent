# 系列路线图

[从零设计 Tiny Agent](articles/zh-CN/README.md) · [配套资料](docs/zh-CN/README.md) · [Designing a Tiny Agent from Scratch](README.md#the-series)

以下包含已完成的阶段与未来计划；待研究的条目不代表已经实现或发布的功能。顺序可以根据真实问题调整；只有阶段代码可运行且验证通过后才创建标签。

| 文章 | 计划标签 | 核心问题 | 状态 |
| --- | --- | --- | --- |
| [01 Agent 循环](articles/zh-CN/01-agent-loop.md) | `v0.1.0` | 模型、工具执行与循环终止如何协作？ | 已合并 main；[v0.1.0](https://github.com/yanqian/tiny-agent/tree/v0.1.0) 已创建；文章、Workshop 与真实 API 实验已完成 |
| [02 工具系统](articles/zh-CN/02-tool-system.md) | `v0.2.0` | 工具如何定义、注册、校验并返回结果？ | 已合并 main；[v0.2.0](https://github.com/yanqian/tiny-agent/tree/v0.2.0) 已发布；32 次探索性实验、最终 Smoke Test 与 CI 均已记录 |
| [03 上下文管理](articles/zh-CN/03-context-management.md) | `v0.3.0` | 有限上下文如何承载持续增长的历史？ | 已合并 main；[v0.3.0](https://github.com/yanqian/tiny-agent/tree/v0.3.0) 已发布；探索性实验、最终 Smoke Test 与 CI 均已记录 |
| [04 运行中的引导与中断](articles/zh-CN/04-steering-interruptions.md) | `v0.4.0` | 用户消息何时进入循环，运行中的工作如何中断？ | 已合并 main；[v0.4.0](https://github.com/yanqian/tiny-agent/tree/v0.4.0) 已发布；六次真实实验、最终 Race Test、Smoke Test 与 CI 均已记录 |
| [05 权限与安全](articles/zh-CN/05-permission-security.md) | `v0.5.0` | 工具执行的授权与安全边界在哪里？ | 已合并 main；[v0.5.0](https://github.com/yanqian/tiny-agent/tree/v0.5.0) 已发布；十一组功能实验、安全测试、文章审核、最终 Race Test、Smoke Test 与 CI 均已记录 |
| [06 会话与状态管理](articles/zh-CN/06-session-state-management.md) | `v0.6.0` | 会话状态如何保存与恢复？ | 已合并 main；[v0.6.0](https://github.com/yanqian/tiny-agent/tree/v0.6.0) 已发布；真实恢复实验、最终 Race Test、Smoke Test 与 CI 均已记录 |
| [07 记忆的生命周期](articles/zh-CN/07-memory-lifecycle.md) | `v0.7.0` | 什么值得记住，何时更新、淘汰或遗忘？ | 已合并 main；[v0.7.0](https://github.com/yanqian/tiny-agent/tree/v0.7.0) 已发布；Article、Workshop、真实功能实验、最终回归与 CI 均已记录；Retrieval 延期 |
| [08 技能与学习](articles/zh-CN/08-skills-learning.md) | `v0.8.0` | 如何加载和维护可复用的任务知识？ | 已合并 main；[v0.8.0](https://github.com/yanqian/tiny-agent/tree/v0.8.0) 已发布；四组真实实验、文章、Workshop 与 CI 已记录；8D 保留人工管理 |
| [09 子 Agent 与任务委派](articles/zh-CN/09-subagents-delegation.md) | `v0.9.0` | 何时委派，如何隔离上下文并收集结果？ | 已合并 main；[v0.9.0](https://github.com/yanqian/tiny-agent/tree/v0.9.0) 已发布；9A 初次实验部分通过、证据交付复测通过，9B 并发实验、本地验证和 CI 均已记录 |
| [10 可靠性与可观测性](articles/zh-CN/10-reliability-observability.md) | `v0.10.0` | 如何理解故障、验证恢复并观察真实执行？ | 已合并 main；[v0.10.0](https://github.com/yanqian/tiny-agent/tree/v0.10.0) 已发布；10A 真实 Trace、10B 两组确定性集成测试、10C 离线评估、文章审核、本地最终回归及 PR/main CI 均已完成 |

## 每个阶段的完成条件

1. 记录具体问题、调研证据和设计取舍。
2. 实现该阶段需要的最小功能，记录运行方法。
3. 完成与行为相称的验证，记录限制和未解决问题。
4. 文章解释设计原因，并与该阶段代码一致。
5. 发布前检查敏感信息、运行说明与版本映射；经用户明确授权后提交、打标签、推送或发布。

不为每篇文章复制整套代码。后续版本继续演进同一份实现，历史标签保留各阶段代码。

## 当前研究阶段

交接背景见 [handoff.md](docs/zh-CN/handoff.md)，讨论整理见 [研究索引](docs/research/README.md)，问题统一维护在 [Research Backlog](docs/questions.md)。第一阶段已形成 [行为规格](docs/zh-CN/specs/001-agent-loop.md)；不将后续讨论中的组件列表直接转为实现任务。

第一阶段已合并 main，并创建 v0.1.0 标签。作者已确认本地 Go 验证通过，两次真实 API 实验已记录于第一篇文章。第二阶段 Tool System 已于 2026-12-03 合并并发布 v0.2.0（`fa139af`），最终 Smoke Test 与 main 分支 CI 均通过。第三阶段 Context Management 已实现预算、完整交互组选择和可选滚动压缩，于 2026-12-03 合并并发布 v0.3.0（`a439ac5`）；最终 Smoke Test 与 main 分支 CI 均通过。摘要退化和续执行保真仍为开放问题。第四阶段 Steering & Interruptions 已实现双队列、安全检查点、双层循环及交互 CLI；六次真实实验已记录，包括压缩期间新指令导致的预算冲突；文章审核、PR CI、最终 Race Test 与默认 Smoke Test 均已通过；于 2026-12-04 合并并发布 v0.4.0（`736bb06`），main 分支 CI 已通过。动态预算冲突、指令增长、重复工具调用及外部副作用仍为开放问题。第五阶段 Permission & Security 已完成实现、十一组功能实验、确定性安全测试、文章审核与最终回归验证，于 2026-12-14 合并 PR #5 并发布 v0.5.0（`aee35f3`）；PR CI 与 main 分支 CI 均通过。保留当前架构，不进行 Permission Manager 重构。第六阶段 Session & State Management 已完成会话状态、执行状态、Checkpoint、受限 Resume 与带幂等键的副作用恢复；[研究记录](docs/zh-CN/research/06-session-state-management.md)、[文章](articles/zh-CN/06-session-state-management.md)、[Workshop 06](workshops/zh-CN/06-session-state-management.md) 与 [真实执行记录](docs/zh-CN/research/examples/part-6/README.md) 已整理。作者于 2026-12-19 确认本地格式检查、Go tests、Race Test、vet 与默认 Smoke Test 通过；于 2026-12-19 合并 PR #6 并发布 v0.6.0（`175ac80`），PR CI 与 main 分支 CI 均通过。第七阶段 Memory Lifecycle 已完成独立 Memory Store、跨 Session 回忆、工具驱动的写入与更新、显式删除和相同值更新防护；[研究记录](docs/zh-CN/research/07-memory-lifecycle.md)、[文章](articles/zh-CN/07-memory-lifecycle.md) 与 [Workshop 07](workshops/zh-CN/07-memory-lifecycle.md) 已整理。作者于 2026-12-21 确认格式、Go tests、Race Test 与 vet 通过；同日合并 PR #7 并创建 v0.7.0（`740f584`），PR CI 与 main 分支 CI 均通过，标签于 2026-12-22 核验。7B 自主写入判断仍不稳定，7C 原删除实验部分通过、相同值防护复测通过；7D 检索、自动整理及额外付费规模实验延期。第八阶段 Skills & Learning 已完成 8A–8C 的最小实现与四组真实实验，8D 保留手动管理并延期自动生命周期；作者于 2026-12-22 确认本地格式检查、Go tests、Race Test 与 vet 通过，文章审核完成。同日合并 PR #8 并发布 v0.8.0（`7e546f5`），PR CI 与 main 分支 CI 均通过；[研究记录](docs/zh-CN/research/08-skills-learning.md)、[文章](articles/zh-CN/08-skills-learning.md) 与 [Workshop 08](workshops/zh-CN/08-skills-learning.md) 已整理。自主学习质量及规模化检索尚未验证，额外查询失败及格式偏差保留。第九阶段 Subagents & Delegation 已完成独立 Child Agent Loop、固定只读能力、结构化证据交付、显式批量并发与静态共享预算分配；9A 初次实验部分通过，结构化证据复测通过，9B 双任务并行实验通过。作者于 2026-12-22 确认本地 Go tests、Race Test 与 vet 通过；2026-12-23 合并 PR #9 并发布 v0.9.0（`3f08061`），PR CI 与 main 分支 CI 均通过。[研究记录](docs/zh-CN/research/09-subagents-delegation.md)、[文章](articles/zh-CN/09-subagents-delegation.md) 与 [Workshop 09](workshops/zh-CN/09-subagents-delegation.md) 已整理；动态预算调度、递归或异步委派、性能对比延期。第十阶段 Reliability & Observability 已完成 10A 结构化 Trace、10B 两组持久化边界集成测试及 10C 历史案例离线评估；[研究记录](docs/zh-CN/research/10-reliability-observability.md)、[文章](articles/zh-CN/10-reliability-observability.md) 与 [Workshop 10](workshops/zh-CN/10-reliability-observability.md) 已完成。2026-12-23 作者确认最终格式检查、Go tests、Race Test 与 vet 通过；同日合并 PR #10 并发布 v0.10.0（`d638613`），PR CI 与 main CI 均通过。没有新增付费实验。至此十章原定范围全部完成；尚未解决的问题继续保留在 Research Backlog，不作为已实现功能。

## 文章结构

遵循 [AGENTS.md](AGENTS.md#系列文章写作原则)：**研究要深入，表达要简单。** 每篇围绕一个核心工程问题，从最小实现出发，解释设计原因与局限。正文只保留必要的实验和插图，完整研究证据归档到 Research Notes。
