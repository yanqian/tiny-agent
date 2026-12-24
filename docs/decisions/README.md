# 架构决策

[中文配套资料](../zh-CN/README.md) · [中文文章](../../articles/zh-CN/README.md)

- [002 · 工具系统的默认配置和职责边界](../zh-CN/decisions/002-tool-system.md) · [原文](002-tool-system.md)：已采纳，记录默认配置、职责边界与暂不实现的机制。
- [003 · 上下文管理的职责边界](../zh-CN/decisions/003-context-management.md) · [原文](003-context-management.md)：已采纳，记录预算、完整交互组、滚动压缩和观测边界。
- [004 · 用户输入的分发与执行生命周期](../zh-CN/decisions/004-steering-interruptions.md) · [原文](004-steering-interruptions.md)：采用显式路由、双队列、安全检查点、双层循环及原子退出。
- [005 · 在工具运行时分派调用前授权](../zh-CN/decisions/005-permission-security.md) · [原文](005-permission-security.md)：采用确定性执行授权、精确参数授权生命周期及撤销边界。
- [006 · 先持久化已经完成的对话历史](../zh-CN/decisions/006-session-state-management.md) · [原文](006-session-state-management.md)：6A–6E 已验证：完成态 Session、Run State、操作级 Checkpoint、受限恢复和调用级幂等键。
- [007 · 从工具读写记忆开始](../zh-CN/decisions/007-memory-lifecycle.md) · [原文](007-memory-lifecycle.md)：7A 跨会话记忆实验、7B 自主写入探索、7C 更新与删除实验及同值更新复测均已记录。7D 检索暂缓，已发布 [v0.7.0](../zh-CN/research/07-memory-lifecycle.md#发布-v070)。
- [008 · 按需加载技能，通过工具返回正文](../zh-CN/decisions/008-skills-learning.md) · [原文](008-skills-learning.md)：8A/8B 两组真实实验符合预期，作者确认本地 Go 检查通过。8C 仅创建、显式开启及下次发现已验证（跨任务复用存在执行及格式偏差）。作者确认本地 Go 检查通过。8D 保留手动管理。已发布 v0.8.0。
- [009 · 用已有的 Agent 循环执行委派任务](../zh-CN/decisions/009-subagents-delegation.md) · [原文](009-subagents-delegation.md)：同步证据交付与批量并发静态预算分配已采纳，真实实验与初次失败查询均已记录。作者确认本地 Go 检查通过。已发布 v0.9.0。
- [010 · 在现有的调用位置记录执行过程](../zh-CN/decisions/010-reliability-observability.md) · [原文](010-reliability-observability.md)：可选独立 Trace、确定性持久化故障测试及历史案例离线评估已采纳。文章审核及最终验证通过，已发布 v0.10.0。

未来采用编号记录状态、问题、方案、取舍、决定及验证证据。研究中的候选方案保留在研究笔记。
