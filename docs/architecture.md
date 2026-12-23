# 架构边界

状态：Part 1、2 已发布 v0.1.0、v0.2.0；Part 3 Context Management 已发布 v0.3.0；Part 4 Steering & Interruptions 已发布 v0.4.0；Part 5 Permission & Security 已发布 v0.5.0；Part 6 Session & State Management 已发布 v0.6.0；Part 7 Memory Lifecycle 已发布 v0.7.0；Part 8 Skills & Learning 已发布 v0.8.0；Part 9 Subagents & Delegation 已发布 v0.9.0；Part 10 Reliability & Observability 的实现及验证记录已就绪，待文章审核和发布。

![Part 9 已发布架构](../articles/assets/09-current-architecture.svg)

- `cmd/tiny-agent/`：CLI 配置、输入、超时和取消；可选交互命令路由、Approval Broker 与显式授权撤销。
- `internal/agent/`：模型调用、内外两层循环、预算、协议校验、消息历史、Steering / Follow-up Queue、任务完成回调、Run/Task State 与受限恢复、同步和批量委派。
- `internal/llm/`：Model 接口、消息和工具定义；当前实现 OpenAI 客户端。
- `internal/contextmanager/`：完整交互组验证、估算预算选择、可选滚动压缩。
- `internal/tool/`：工具契约、Runtime 注册与分发、Handler 参数及业务校验、错误格式化、执行前权限检查与可信 Operation Resolver。
- `internal/permission/`：不可变 Policy、Operation、审批回调契约、Once/Task/Run 授权范围及带 Epoch 的 Grant Store。
- `internal/session/`：成功完成的对话历史与本地 JSON 保存。
- `internal/checkpoint/`：每个 Run 的最新执行快照及恢复校验。
- `internal/memory/`：本地 JSON 持久记录、ID 更新、相同值 no-op 与显式删除。
- `internal/skill/`：本地 Skill 目录快照、元数据、按名称加载与仅创建文件。
- `internal/trace/`：可选 JSONL 元数据事件与并发安全写入；独立于执行状态及恢复。

Runtime 提供 Tool Definitions，Agent Loop 将定义随请求发送给模型，执行工具调用并关联 Observation。普通 Handler 仍串行执行，模型单轮调用数量可配置；显式批量委派的 Handler 并发运行独立 Child Agent Loop。工具失败可以作为 Observation；运行取消终止任务。正常退出不保证任务完成。

通用并发调度、异步任务及通用自动重试仍未实现。ContextManager 在主推理前构建选定消息；原始历史与滚动摘要状态归 Agent Run 所有。辅助压缩调用共用模型调用次数预算和超时；主输入预算不限制辅助请求。详见 [Part 3](../articles/03-context-management.md)、[规格](specs/003-context-management.md) 与 [研究索引](research/README.md)。

Part 4：用户指令在 Context 中原文保留；安全检查点拦截旧批次未执行的调用，生成关联 skipped observations。Steering 优先于 Follow-up，正常退出原子关闭队列入口。任务预算重置，Run Context 及 History 共享。详见 [Part 4](../articles/04-steering-interruptions.md) 与 [规格](specs/004-steering-interruptions.md)。

Part 5：Tool Runtime 在 Handler 执行前检查基础 Policy；ASK 只能由可信审批或精确匹配的有效 Grant 满足，不能覆盖 DENY。CLI 的 Approval Broker 接收人工响应；Runtime 与可信撤销控制共享同一个 Run 范围的 Grant Store。Task 完成清除 Task 授权，Run 退出清除全部授权。撤销使用 Epoch 阻止旧审批重新生效，已获执行资格的调用可能继续完成。Steering 使未答复的审批失效，但不清除已有 Grant。保留当前职责划分，暂不引入 Permission Manager 重构、持久化审批或 Sandbox。详见 [Part 5](../articles/05-permission-security.md) 与 [规格](specs/005-permission-security.md)。

Part 6：Session 保存已完成的对话，Run State 记录执行进度。可选 Checkpoint 在操作边界持久化；Resume 仅支持选定的未完成工具调用，保留预算与调用身份并重新检查权限。工具注册声明只读重放或调用级幂等能力；模拟工单服务保存原始键与业务结果。Session、Checkpoint 与外部效果分别保存，不支持并发恢复、非幂等副作用自动协调或承诺 exactly-once。详见 [Part 6](../articles/06-session-state-management.md) 与 [规格](specs/006-session-state-management.md)。

Part 7：`internal/memory/` 提供独立的本地 JSON Memory Store，`save_memory` 与 `delete_memory` 复用 Runtime 及权限检查。Agent 在主请求的临时 System Message 中注入全部当前记录，原始 History 不变；启用预算时由 Context Manager 对临时视图执行现有检查。Memory 写入独立于 Session 提交，不声明可安全重放；暂不实现检索、语义去重、自动整理或多进程一致性。见 [文章](../articles/07-memory-lifecycle.md)、[规格](specs/007-memory-lifecycle.md)。

Part 8：`internal/skill/` 保存本次进程的只读目录快照；主推理请求只注入名称和描述。LLM 通过 `load_skill` 获取任务说明，返回普通 Observation，仍使用现有权限、预算与 History 机制；不引入独立 Active Skills 状态。见 [规格](specs/008-skills-learning.md)。
8C：显式 `-learn-skills` 注册 `save_skill`，复用权限检查，仅创建新 SKILL.md 文件。写入不修改当前目录快照，下次进程启动发现；不声明可安全重放，不承诺自动验证或原子恢复。两组真实实验验证创建和跨任务复用，额外失败查询和格式偏差见 [研究记录](research/08-skills-learning.md#observed-8c-live-results-2026-12-22)；作者确认本地 Go 检查通过。8D 不新增实现，人工管理文件。

Part 9：`-delegate` 注册 `delegate_task` 与 `delegate_tasks`，通过原 Runtime 权限检查调用新的受限 Child Agent Loop。显式传入任务文本，Child History、RunState、Runtime 和授权状态独立；只读工具子集受当前 Policy 约束。同步及批量任务共享 Parent 预算，批量静态均分、并发执行、全部退出后结算。以普通 Observation 返回 answer 与原始 evidence，批量按输入顺序包含结果或失败；未完成委派不允许重放。无需 Agent Manager，不引入递归或动态预算调度。见 [文章](../articles/09-subagents-delegation.md)、[规格](specs/009-subagents-delegation.md)。

Part 10：`-trace` 在现有 Run、Model 和 Tool 调用边界记录操作身份、结果、时长与可用的 Usage；Child Run 关联父委派操作，共用可选 Trace Writer。失败分类复用 Runtime 结果，不解析 Observation。Trace 不作为恢复依据，也不保证事件完整性；两组确定性集成测试覆盖 Checkpoint 失败边界。任务质量使用已有实验离线评估。见 [文章](../articles/10-reliability-observability.md)、[规格](specs/010-reliability-observability.md)。

![Part 10 开发分支架构（待发布）](../articles/assets/10-current-architecture.svg)
