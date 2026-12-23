# 架构决策

- [002 — Tool System defaults and boundaries](002-tool-system.md)：已采纳，记录默认配置、职责边界与暂不实现的机制。
- [003 — Context management boundaries](003-context-management.md)：已采纳，记录预算、完整交互组、滚动压缩和观测边界。
- [004 — Input routing and execution lifecycle](004-steering-interruptions.md)：采用显式路由、双队列、安全检查点、双层循环及原子退出。
- [005 — Authorization at the runtime boundary](005-permission-security.md)：采用确定性执行授权、精确参数授权生命周期及撤销边界。
- [006 — Persist completed conversation history first](006-session-state-management.md)：6A–6E 已验证：完成态 Session、Run State、操作级 Checkpoint、受限恢复和调用级幂等键。
- [007 — Start with tool-driven Memory](007-memory-lifecycle.md)：7A 设计方向已确认，三次真实实验通过；7B 已记录四次探索性实验与局限；7C ID 指定更新与删除设计已确认，验证待完成。

- [008 — Start with on-demand skill observations](008-skills-learning.md)：8A/8B 两组真实实验符合预期，作者确认本地 Go 检查通过；8C 仅创建、显式开启及下次发现已验证（跨任务复用存在执行及格式偏差）；作者确认本地 Go 检查通过；8D 保留手动管理；已发布 v0.8.0。
- [009 — Reuse the Agent Loop for a delegated task](009-subagents-delegation.md)：同步证据交付与批量并发静态预算分配已采纳，真实实验与初次失败查询均已记录；作者确认本地 Go 检查通过；已发布 v0.9.0。
- [010 — Observe execution at the existing boundaries](010-reliability-observability.md)：可选独立 Trace、确定性持久化故障测试及历史案例离线评估已采纳；文章审核及最终验证通过，已发布 v0.10.0。

未来采用编号记录状态、问题、方案、取舍、决定及验证证据；研究中的候选方案保留在研究笔记。
