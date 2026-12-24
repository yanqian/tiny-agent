# Tiny Agent — Project Context Handoff

[简体中文](zh-CN/handoff.md)

交接日期：2026-12-01。来源：用户提供的 ChatGPT 会话交接信息，按主题保留内容并统一排版。这里记录讨论背景；其中关于外部项目的描述仍需官方文档与源码验证，设计倾向不等于已经采纳的架构决策。

## 1. Project Vision

项目名称：Tiny Agent。系列文章名称：Designing a Tiny Agent from Scratch。

> Building an AI agent is not just an AI problem. It is a systems engineering problem.

从后端工程师的视角，从零设计并实现一个 Agent Harness，同时撰写系列技术文章。项目既是一个开源项目，也是一个长期的 Engineering Lab。重点不是快速实现一个功能完整的 Agent，而是理解现代 Agent Harness 中每个组件存在的原因、设计方案和工程取舍。

## 2. Engineering Principles

- 使用 Go 实现。
- 不依赖现成的 Agent Framework。
- 从最简单的可运行版本开始。
- 随着实际工程问题的出现逐步演进架构。
- 避免提前设计不必要的模块和抽象。
- 优先使用确定性代码解决工程问题。
- 仅在需要语义理解和推理时引入 LLM。
- LLM 负责决策，Harness 负责控制和执行。
- 区分现有框架的真实实现、个人设计建议和未经验证的假设。
- 每篇文章对应一个可运行的代码版本，通过 Git Tag 管理。

## 3. Research Context

以下是此前 ChatGPT 会话讨论的交接记录。

### Agent Loop

最小 Agent 由 LLM、Tools、Memory 和 Loop 构成。`_step()` 只是一次迭代，外层 `run()` 控制整个 Agent Loop。

需要研究：如何判断任务完成？如何控制最大执行次数？如何处理工具执行失败？如何避免无限循环？如何管理执行预算？

### Context Management

如果每轮都将 response 和 observation 追加到 Memory，并将完整历史发送给 LLM，Context 会不断膨胀。在每轮新增固定数量 Token 的假设下，单次请求的输入 Token 数量为 O(n)，整个任务累计输入 Token 数量为 O(n²)。

讨论中主张分离 Memory 和 Context：Memory 是持久化历史信息，Context 是当前 LLM 推理所需的有界 Working Set。

ContextManager 可以包含 Token Counter、Context Builder、Truncation Policy、Compactor 和 Memory Retriever。它不需要每轮调用 LLM：Token 计算、截断和预算管理可以通过代码完成，语义总结和压缩则可以使用辅助 LLM。

### Steering & Interruptions

用户可以在 Agent 执行过程中提交新的指令。讨论了两种消息队列：

- Steering Queue：在当前任务的安全检查点注入新消息，改变执行方向。
- Follow-up Queue：当前任务完成后消费，开启后续任务。

两种队列的核心区别是消费时机。消息内容与消息投递语义应该分离。倾向通过 UI 或 API 的明确参数决定消息路由，而不是默认让 LLM 猜测用户意图。

还需要考虑 Safe Point、Cancellation、并发控制、Agent 退出竞态、尚未执行的 Tool Call 的拦截、已执行操作的副作用和补偿。

Steering 改变的是 Agent 的执行意图，而 Cancellation 尝试终止正在进行的执行。

### Permission & Security

LLM 不应该成为最终权限决策者。讨论中的 PermissionManager 位于 Tool Call 和 Tool Executor 之间，支持 ALLOW、ASK、DENY。

权限不能只基于 Tool 名称，还应该考虑 Subject、Action、Resource、Scope、Arguments 和 Task Context。

讨论的设计包括 Policy Engine、Permission Grant、Approval Manager、Audit Log、Sandbox、Least Privilege 和 Subagent 权限继承。

权限授权需要具有生命周期：Once、Task、Session、Persistent。一次性授权需要原子消费。用户审批必须绑定具体操作及参数，恢复执行时需要重新检查权限。

对于长时间人工审批，倾向于保存 Checkpoint，将任务设置为 WAITING_APPROVAL，并释放执行资源，而不是持续阻塞 goroutine。

PermissionManager 决定应该做什么，Sandbox 限制实际上能够做什么。Steering 改变 Agent 的意图，Permission 改变 Agent 的能力。

### Memory Lifecycle

讨论区分以下记忆类型：

- Working Memory：当前任务上下文。
- Episodic Memory：历史 Session 和经历。
- Semantic Memory：长期知识与用户偏好。
- Procedural Memory：Skills 和可复用的方法。

据交接记录，此前研究过 Hermes 和 OpenClaw 的记忆设计，涉及 Markdown-based Memory、Memory Flush、Daily Memory、Long-term Memory、Hybrid RAG、BM25、Vector Search、Recency Decay、MMR、Scheduled Dreaming 和 Memory Consolidation。需要进一步阅读官方文档和源码，验证具体实现细节。

从架构角度，可以将 Memory Subsystem 视为独立子系统，而不是 Agent Loop 中的简单列表。Agent Loop 负责完成任务，Memory Subsystem 负责积累经验，Dreaming Loop 负责整合长期知识。这是讨论中的架构方向，尚未决定在 Tiny Agent 中如何实现。

## 4. Article Roadmap

1. The Agent Loop
2. Tool System
3. Context Management
4. Steering & Interruptions
5. Permission & Security
6. Session & State Management
7. Memory Lifecycle
8. Skills & Learning
9. Subagents & Delegation
10. Reliability & Observability

每篇文章尽量遵循：Problem → Naive Implementation → Limitations → Design Alternatives → Implementation → Experiments & Tests → Trade-offs → References。

## 5. Collaboration Model

用户参与核心架构设计和思考过程。AI 负责辅助技术调研、解释现有实现、记录用户提出的问题、帮助分析不同设计方案、验证技术假设、辅助代码实现和测试、整理研究笔记和文章。

不要直接跳到完整实现，不要替用户提前确定所有设计决策。重要架构决策先讨论，再记录和实现。

## 6. Original initialization task (historical)

先检查本机项目的现有目录和文件，不覆盖已有成果。保存这份交接信息，更新 README.md、ROADMAP.md 和 AGENTS.md；整理 docs/questions.md；在 docs/research/ 下整理已有技术讨论；创建 docs/specs/ 和 docs/decisions/；准备第一篇文章的大纲。

当前以研究资料整理和项目初始化为主。暂不实现完整的 Agent Harness，不自动提交、推送或发布文章。

## 7. Current status (2026-12-23)

原定十章均已完成并建立对应 Git Tag，最新版本为 [v0.10.0](https://github.com/yanqian/tiny-agent/tree/v0.10.0)。第十章完成本地回归、PR #10 与 main CI 验证。现在的项目是可运行的 Engineering Lab，不是生产 Agent Framework；后续研究以 [Research Backlog](questions.md) 为入口，按实际需求逐项讨论，不自动扩展范围。最新实现边界见 [架构](architecture.md) 和 [路线图](../ROADMAP.md)。
