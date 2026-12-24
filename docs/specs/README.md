# 规格说明

[中文配套资料](../zh-CN/README.md) · [中文文章](../../articles/zh-CN/README.md)

- [001 · Agent 循环](../zh-CN/specs/001-agent-loop.md) · [原文](001-agent-loop.md)：第一阶段已实现并发布 v0.1.0。
- [002 · 工具系统](../zh-CN/specs/002-tool-system.md) · [原文](002-tool-system.md)：第二阶段已发布 v0.2.0。
- [003 · 上下文管理](../zh-CN/specs/003-context-management.md) · [原文](003-context-management.md)：已发布 v0.3.0。实现、探索性验证及最终默认配置 冒烟测试 已完成。
- [004 · 运行中的引导与中断](../zh-CN/specs/004-steering-interruptions.md) · [原文](004-steering-interruptions.md)：已发布 v0.4.0。真实实验、文章审核及最终回归验证已完成。
- [005 · 权限与安全](../zh-CN/specs/005-permission-security.md) · [原文](005-permission-security.md)：已发布 v0.5.0。十一组功能实验、确定性安全测试、文章审核及最终回归验证已完成。
- [006 · 会话与状态管理](../zh-CN/specs/006-session-state-management.md) · [原文](006-session-state-management.md)：已发布 v0.6.0。6A–6E 真实实验、最终本地回归、冒烟测试 与 CI 均已完成。
- [007 · 记忆的生命周期](../zh-CN/specs/007-memory-lifecycle.md) · [原文](007-memory-lifecycle.md)：7A 跨会话记忆实验、7B 自主写入探索、7C 更新与删除实验及同值更新复测均已记录。7D 检索暂缓，已发布 [v0.7.0](../zh-CN/research/07-memory-lifecycle.md#发布-v070)。
- [008 · 技能与学习](../zh-CN/specs/008-skills-learning.md) · [原文](008-skills-learning.md)：已发布 v0.8.0。8A–8C 四组真实实验已记录，本地 Go 检查由作者确认通过，PR 与 main CI 通过。8D 保留人工管理。
- [009 · 子 Agent 与任务委派](../zh-CN/specs/009-subagents-delegation.md) · [原文](009-subagents-delegation.md)：已发布 v0.9.0。同步证据交付及显式批量并发实验通过。作者确认本地 Go 检查通过，PR 与 main CI 通过。
- [010 · 可靠性与可观测性](../zh-CN/specs/010-reliability-observability.md) · [原文](010-reliability-observability.md)：10A 真实 Trace 与 10B 两组集成测试已通过作者本地验证。10C 离线评估完成。文章审核、本地最终 Go 检查、PR 与 main CI 通过，已发布 v0.10.0。

本目录记录阶段目标、范围、非目标、行为约束、验证方式与待确认项，不将研究假设自动转为实现承诺。
