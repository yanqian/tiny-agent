# 从零设计 Tiny Agent

[English series](../../README.md#the-series) · [中文项目说明](../../README.zh-CN.md) · [配套资料](../../docs/zh-CN/README.md)

“过去五分钟有 120 次结账请求失败。”这句话足够写进故障报告吗？如果 Agent 把它写成“120 位用户受影响”，该从哪一步查起？

这个系列用 Go 从零写一个小型 Agent。我们从一次模型调用开始，跟着一条故障调查任务，看程序怎样把工具结果交回模型、怎样在用户改主意时停下来，以及出了问题怎样查证和恢复。每一章都从一个具体问题出发。

| 中文文章 | 这一章要解决的问题 | 英文原文 | 动手实验 |
| --- | --- | --- | --- |
| [01　Agent 循环](01-agent-loop.md) | 模型只能回复消息，怎样让它查完故障记录再去查指标？ | [Part 1](../01-agent-loop.md) | [实验 1](../../workshops/zh-CN/01-agent-loop.md) |
| [02　工具系统](02-tool-system.md) | 模型把故障 ID 当成了指标名，工具要怎样说明自己的用法？ | [Part 2](../02-tool-system.md) | [实验 2](../../workshops/zh-CN/02-tool-system.md) |
| [03　上下文管理](03-context-management.md) | 对话越来越长，下一次调用模型时该带上哪些消息？ | [Part 3](../03-context-management.md) | [实验 3](../../workshops/zh-CN/03-context-management.md) |
| [04　运行中如何引导和中断 Agent](04-steering-interruptions.md) | 工具执行到一半，用户改了主意，什么时候能安全地停下来？ | [Part 4](../04-steering-interruptions.md) | [实验 4](../../workshops/zh-CN/04-steering-interruptions.md) |
| [05　权限与安全](05-permission-security.md) | 模型想修改故障记录，谁能批准？这次批准能用多久？ | [Part 5](../05-permission-security.md) | [实验 5](../../workshops/zh-CN/05-permission-security.md) |
| [06　会话与状态管理](06-session-state-management.md) | 进程崩溃了，怎样接着上次的进度做，又不重复创建工单？ | [Part 6](../06-session-state-management.md) | [实验 6](../../workshops/zh-CN/06-session-state-management.md) |
| [07　记忆的生命周期](07-memory-lifecycle.md) | 换个会话还能记得报告格式吗？用户改了偏好怎么办？ | [Part 7](../07-memory-lifecycle.md) | [实验 7](../../workshops/zh-CN/07-memory-lifecycle.md) |
| [08　技能与学习](08-skills-learning.md) | Agent 能把排查方法保存下来，换个场景再用吗？ | [Part 8](../08-skills-learning.md) | [实验 8](../../workshops/zh-CN/08-skills-learning.md) |
| [09　子 Agent 与任务委派](09-subagents-delegation.md) | 把调查交给子 Agent，怎么分配预算、保留证据？ | [Part 9](../09-subagents-delegation.md) | [实验 9](../../workshops/zh-CN/09-subagents-delegation.md) |
| [10　可靠性与可观测性](10-reliability-observability.md) | 报告写对了，中间却有一次查询失败。怎么发现并评价这次运行？ | [Part 10](../10-reliability-observability.md) | [实验 10](../../workshops/zh-CN/10-reliability-observability.md) |

第一次读，可以从[第 1 章](01-agent-loop.md)开始。想动手跑一遍，点章首的版本号就能看到当时的代码。后续补做的实验会在正文中单独说明。

配图和正文使用简体中文。代码、命令、模型提示和日志保留原文，方便直接运行和核对。想核对某个结论，可以在[配套资料](../../docs/zh-CN/README.md)中按章节查找研究笔记、行为规格和设计决策。
