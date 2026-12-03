# 架构边界

状态：Part 1 Agent Loop 与 Part 2 Tool System 已实现并验证；版本标签待发布。

![当前架构](../articles/assets/02-current-architecture.svg)

- `cmd/tiny-agent/`：CLI 配置、输入、超时和取消。
- `internal/agent/`：模型调用、循环、预算、协议校验与内存消息历史。
- `internal/llm/`：Model 接口、消息和工具定义；当前实现 OpenAI 客户端。
- `internal/tool/`：工具契约、Runtime 注册与分发、Handler 参数及业务校验、错误格式化。

Runtime 提供 Tool Definitions，Agent Loop 将定义随请求发送给模型，执行工具调用并关联 Observation。当前 Handler 串行执行，模型单轮调用数量可配置。工具失败可以作为 Observation；运行取消终止任务。正常退出不保证任务完成。

暂不引入 Memory、Permission、Steering、Session、Skills、Subagents、并发调度或自动重试。下一阶段研究 Context Management。详见 [Part 2](../articles/02-tool-system.md)、[规格](specs/002-tool-system.md) 与 [研究索引](research/README.md)。
