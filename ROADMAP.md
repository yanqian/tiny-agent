# 系列路线图

系列名称：Designing a Tiny Agent from Scratch。

以下包含已完成的阶段与未来计划；待研究的条目不代表已经实现或发布的功能。顺序可以根据真实问题调整；只有阶段代码可运行且验证通过后才创建标签。

| 文章 | 计划标签 | 核心问题 | 状态 |
| --- | --- | --- | --- |
| 01 Agent Loop | `v0.1.0` | 模型、工具执行与循环终止如何协作？ | 已合并 main；[v0.1.0](https://github.com/yanqian/tiny-agent/tree/v0.1.0) 已创建；文章、Workshop 与真实 API 实验已完成 |
| 02 Tool System | `v0.2.0` | 工具如何定义、注册、校验并返回结果？ | 实现、文章、32 次真实实验及最终验证已完成；待合并与打标签 |
| 03 Context Management | `v0.3.0` | 有限上下文如何承载持续增长的历史？ | 待研究 |
| 04 Steering & Interruptions | `v0.4.0` | 用户消息何时进入循环，运行中的工作如何中断？ | 待研究 |
| 05 Permission & Security | `v0.5.0` | 工具执行的授权与安全边界在哪里？ | 待研究 |
| 06 Session & State Management | `v0.6.0` | 会话状态如何保存与恢复？ | 待研究 |
| 07 Memory Lifecycle | `v0.7.0` | 什么值得记住，何时更新、淘汰或遗忘？ | 待研究 |
| 08 Skills & Learning | `v0.8.0` | 如何加载和维护可复用的任务知识？ | 待研究 |
| 09 Subagents & Delegation | `v0.9.0` | 何时委派，如何隔离上下文并收集结果？ | 待研究 |
| 10 Reliability & Observability | `v0.10.0` | 如何理解故障、验证恢复并观察真实执行？ | 待研究 |

## 每个阶段的完成条件

1. 记录具体问题、调研证据和设计取舍。
2. 实现该阶段需要的最小功能，记录运行方法。
3. 完成与行为相称的验证，记录限制和未解决问题。
4. 文章解释设计原因，并与该阶段代码一致。
5. 发布前检查敏感信息、运行说明与版本映射；经用户明确授权后提交、打标签、推送或发布。

不为每篇文章复制整套代码。后续版本继续演进同一份实现，历史标签保留各阶段代码。

## 当前研究阶段

交接背景见 [handoff.md](docs/handoff.md)，讨论整理见 [研究索引](docs/research/README.md)，问题统一维护在 [Research Backlog](docs/questions.md)。第一阶段已形成 [行为规格](docs/specs/001-agent-loop.md)；不将后续讨论中的组件列表直接转为实现任务。

第一阶段已合并 main，并创建 v0.1.0 标签。作者已确认本地 Go 验证通过，两次真实 API 实验已记录于第一篇文章。第二阶段 Tool System 已完成最终验证，待合并与打标签；后续主题的研究可提前记录，模块随实际需要引入。

## 文章结构

每篇尽量覆盖 Problem、Naive Implementation、Limitations、Design Alternatives、Implementation、Experiments & Tests、Trade-offs、References。研究问题不必一次性回答；每解决一项，再关联证据、实验、决策和文章。
