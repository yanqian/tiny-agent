# Tiny Agent 中文配套资料

[中文项目说明](../../README.zh-CN.md) · [中文文章目录](../../articles/zh-CN/README.md) · [English](../../README.md#the-series)

读文章时想亲手复现，先看**动手实验**。想核对数字、失败案例或判断依据，查**研究笔记**。**行为规格**说明程序在什么条件下应该怎么做，**设计决策**解释为什么这样设计。第 1 章没有单独的决策文档。

| 章节与文章 | 动手实验 | 研究笔记 | 行为规格 | 设计决策 |
| --- | --- | --- | --- | --- |
| [01　Agent 循环](../../articles/zh-CN/01-agent-loop.md) | [实验](../../workshops/zh-CN/01-agent-loop.md) | [笔记](research/01-agent-loop.md) | [规格](specs/001-agent-loop.md) | — |
| [02　工具系统](../../articles/zh-CN/02-tool-system.md) | [实验](../../workshops/zh-CN/02-tool-system.md) | [笔记](research/02-tool-system.md) | [规格](specs/002-tool-system.md) | [决策](decisions/002-tool-system.md) |
| [03　上下文管理](../../articles/zh-CN/03-context-management.md) | [实验](../../workshops/zh-CN/03-context-management.md) | [笔记](research/03-context-management.md) | [规格](specs/003-context-management.md) | [决策](decisions/003-context-management.md) |
| [04　运行中的引导与中断](../../articles/zh-CN/04-steering-interruptions.md) | [实验](../../workshops/zh-CN/04-steering-interruptions.md) | [笔记](research/04-steering-interruptions.md) | [规格](specs/004-steering-interruptions.md) | [决策](decisions/004-steering-interruptions.md) |
| [05　权限与安全](../../articles/zh-CN/05-permission-security.md) | [实验](../../workshops/zh-CN/05-permission-security.md) | [笔记](research/05-permission-security.md) | [规格](specs/005-permission-security.md) | [决策](decisions/005-permission-security.md) |
| [06　会话与状态管理](../../articles/zh-CN/06-session-state-management.md) | [实验](../../workshops/zh-CN/06-session-state-management.md) | [笔记](research/06-session-state-management.md) | [规格](specs/006-session-state-management.md) | [决策](decisions/006-session-state-management.md) |
| [07　记忆的生命周期](../../articles/zh-CN/07-memory-lifecycle.md) | [实验](../../workshops/zh-CN/07-memory-lifecycle.md) | [笔记](research/07-memory-lifecycle.md) | [规格](specs/007-memory-lifecycle.md) | [决策](decisions/007-memory-lifecycle.md) |
| [08　技能与学习](../../articles/zh-CN/08-skills-learning.md) | [实验](../../workshops/zh-CN/08-skills-learning.md) | [笔记](research/08-skills-learning.md) | [规格](specs/008-skills-learning.md) | [决策](decisions/008-skills-learning.md) |
| [09　子 Agent 与任务委派](../../articles/zh-CN/09-subagents-delegation.md) | [实验](../../workshops/zh-CN/09-subagents-delegation.md) | [笔记](research/09-subagents-delegation.md) | [规格](specs/009-subagents-delegation.md) | [决策](decisions/009-subagents-delegation.md) |
| [10　可靠性与可观测性](../../articles/zh-CN/10-reliability-observability.md) | [实验](../../workshops/zh-CN/10-reliability-observability.md) | [笔记](research/10-reliability-observability.md) | [规格](specs/010-reliability-observability.md) | [决策](decisions/010-reliability-observability.md) |

## 另外几份实验资料

- **第 2 章**　[工具系统进阶实验](../../workshops/zh-CN/02-tool-system-advanced.md)和[详细实验记录](research/02-tool-system-experiments.md)保留了工具契约、错误反馈等对照实验的过程。
- **第 6 章**　[会话、检查点和模拟工单的原始文件说明](research/examples/part-6/README.md)列出了每个 JSON 文件对应的实验和预期数值。
- **第 8 章**　[怎样让 Agent 生成更好的技能？](research/skill-generation-quality.md)记录了改写生成提示、对照手写技能以及从多次经验中提炼方法的结果。
- **第 10 章**　[并行委派的原始执行记录](../research/examples/part-10/delegation-10a.jsonl)可供离线分析。

## 项目背景

[架构与职责](architecture.md) · [路线图](../../ROADMAP.md) · [待研究问题](../questions.md) · [参考资料](references.md) · [交接记录](handoff.md)

实验命令、发给模型的提示、原始输出和代码标识符保留原文，便于复现和核对。研究记录按时间保留了当时的假设和验证进度。要核对某一阶段的代码，请使用对应章节的版本标签。
