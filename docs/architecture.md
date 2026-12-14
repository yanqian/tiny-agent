# 架构边界

状态：Part 1、2 已发布 v0.1.0、v0.2.0；Part 3 Context Management 已发布 v0.3.0；Part 4 Steering & Interruptions 已发布 v0.4.0；Part 5 Permission & Security 已完成实现和验证，待合并及 v0.5.0 发布。

![当前架构](../articles/assets/05-current-architecture.svg)

- `cmd/tiny-agent/`：CLI 配置、输入、超时和取消；可选交互命令路由、Approval Broker 与显式授权撤销。
- `internal/agent/`：模型调用、内外两层循环、预算、协议校验、内存消息历史、Steering / Follow-up Queue 与任务完成回调。
- `internal/llm/`：Model 接口、消息和工具定义；当前实现 OpenAI 客户端。
- `internal/contextmanager/`：完整交互组验证、估算预算选择、可选滚动压缩。
- `internal/tool/`：工具契约、Runtime 注册与分发、Handler 参数及业务校验、错误格式化、执行前权限检查与可信 Operation Resolver。
- `internal/permission/`：不可变 Policy、Operation、审批回调契约、Once/Task/Run 授权范围及带 Epoch 的 Grant Store。

Runtime 提供 Tool Definitions，Agent Loop 将定义随请求发送给模型，执行工具调用并关联 Observation。当前 Handler 串行执行，模型单轮调用数量可配置。工具失败可以作为 Observation；运行取消终止任务。正常退出不保证任务完成。

暂不引入持久化 Memory、Session、Skills、Subagents、并发调度或自动重试。ContextManager 在主推理前构建选定消息；原始历史与滚动摘要状态归 Agent Run 所有。辅助压缩调用共用模型调用次数预算和超时；主输入预算不限制辅助请求。详见 [Part 3](../articles/03-context-management.md)、[规格](specs/003-context-management.md) 与 [研究索引](research/README.md)。

Part 4：用户指令在 Context 中原文保留；安全检查点拦截旧批次未执行的调用，生成关联 skipped observations。Steering 优先于 Follow-up，正常退出原子关闭队列入口。任务预算重置，Run Context 及 History 共享。详见 [Part 4](../articles/04-steering-interruptions.md) 与 [规格](specs/004-steering-interruptions.md)。

Part 5：Tool Runtime 在 Handler 执行前检查基础 Policy；ASK 只能由可信审批或精确匹配的有效 Grant 满足，不能覆盖 DENY。CLI 的 Approval Broker 接收人工响应；Runtime 与可信撤销控制共享同一个 Run 范围的 Grant Store。Task 完成清除 Task 授权，Run 退出清除全部授权。撤销使用 Epoch 阻止旧审批重新生效，已获执行资格的调用可能继续完成。Steering 使未答复的审批失效，但不清除已有 Grant。保留当前职责划分，暂不引入 Permission Manager 重构、持久化审批或 Sandbox。详见 [Part 5](../articles/05-permission-security.md) 与 [规格](specs/005-permission-security.md)。
