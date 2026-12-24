# Tiny Agent 待研究的工程问题

[中文配套资料](zh-CN/README.md) · [项目背景](zh-CN/handoff.md)

> 从零设计 Agent Harness 过程中产生的工程问题。每个问题都是后续研究、架构设计、代码实现和文章写作的起点。

这份清单保留了研究过程中提出的问题，按需逐项研究，不要求一次性回答。新增交接信息见 [handoff.md](zh-CN/handoff.md)，讨论整理见 [研究索引](research/README.md)。问题中的框架机制与术语仍需验证，不代表已确认事实或选定架构。

解决问题时在对应条目下记录来源与版本、实验结果、设计决策和文章链接；验证后再勾选。设计倾向保留未完成状态。

## 01. Agent 循环（Agent Loop）

- [ ] Agent 与普通 LLM API 调用的本质区别是什么？
- [ ] 为什么 Agent 需要一个 Loop？
- [ ] `_step()` 和 `run()` 分别承担什么职责？
- [ ] 如何判断 Agent 是否已经完成任务？
- [ ] 如何避免 Agent 陷入无限循环？
- [ ] 如何限制执行次数、执行时间和 Token 成本？

## 02. 工具系统（Tool System）

- [x] 如何设计统一的 Tool Interface？（本阶段：Entry、Handler、Runtime）
- [x] 如何向 LLM 描述工具及其参数？（接口契约对照实验）
- [x] 如何校验 LLM 生成的工具参数？（本阶段：结构与业务校验）
- [ ] 多个 Tool Calls 应该串行还是并行执行？（已研究生成数量约束；实际并发执行尚未实现）
- [ ] 工具执行失败后，应该由 Harness 重试还是由 LLM 重新决策？（已研究错误表达与恢复指令；自动重试待研究）
- [ ] 如何保证具有副作用的工具调用的幂等性？
- [ ] 如何处理工具返回的大量数据？

本阶段证据：[文章](../articles/zh-CN/02-tool-system.md)、[研究记录](zh-CN/research/02-tool-system.md)、[规格](zh-CN/specs/002-tool-system.md)。

## 03. 上下文管理（Context Management）

- [ ] Memory 一直追加，Context 不会爆炸吗？
- [x] 原始 History 与推理 Context 分离（长期 Memory 仍待研究）
- [x] ContextManager 的最小职责（完整交互组、估算预算、选择）
- [x] ContextManager 是否需要与 LLM 交互？（本阶段：选择为确定性逻辑；可选压缩由 Loop 提供模型回调）
- [x] 哪些 Context 操作可以通过确定性代码完成？（本阶段：分组、验证、估算、选择）
- [x] 什么时候应该触发 Compaction？（本阶段：估算超预算时尝试一次）
- [ ] 如何避免压缩过程中丢失重要信息？
- [ ] 即使摘要保留任务关键事实，为什么模型仍可能重复调用工具？如何区分事实保真与任务续执行保真？
- [ ] Fact Summary 与 Task State Summary 如何比较？如何避免滚动摘要退化及过期的 pending 状态？
- [ ] 如何分离确定性的工具执行记录与有损语义摘要？哪些状态应由 Harness 维护？（关联 Session & State Management；[实验与候选方案](zh-CN/research/03-context-management.md#摘要压缩能否保住事实接着完成任务2026-12-03-复盘)）
- [x] 如何避免重复提交已压缩的原始历史？（本阶段：Through 游标；摘要退化仍开放）
- [ ] 如何为工具输出和模型输出预留 Token Budget？
- [ ] 如何利用 Prefix Caching 降低重复推理成本？

- [ ] 如何通过实验验证历史追加下的输入 Token 增长与累计成本，缓存会改变什么？

## 04. 运行中的引导与中断（Steering & Interruptions）

- [x] Agent 正在执行时，用户的新输入应该放在哪里？（本阶段最小实现与验证）
- [x] 用户输入能否影响正在进行的 LLM 推理？（本阶段最小实现与验证）
- [x] 为什么 Agent Loop 可以设计成内外两层循环？（本阶段最小实现与验证）
- [x] Steering Queue 和 Follow-up Queue 的区别是什么？（本阶段最小实现与验证）
- [x] 如何判断用户输入应该进入哪个 Queue？（本阶段最小实现与验证）
- [x] 消息路由应该由 UI、程序逻辑还是 LLM 决定？（本阶段最小实现与验证）
- [x] 应该在什么位置设置 Safe Point？（本阶段最小实现与验证）
- [x] 用户要求不要执行某些操作时，如何拦截尚未执行的 Tool Call？（本阶段最小实现与验证）
- [x] 如何取消正在执行的 Tool Call？（本阶段最小实现与验证）
- [ ] 如何处理已经产生的外部副作用？
- [x] 如何避免 Agent 退出与用户新消息到达之间的 Race Condition？（本阶段最小实现与验证）

- [ ] 全量 History 保留已有工具观察时，Steering 后为什么仍会重复读取？如何区分必要刷新与冗余调用？（关联 Part 3 续执行问题）
- [ ] 如何控制长期运行中原文保留的用户指令增长与冲突？

- [x] Compaction 辅助推理期间收到 Steering 时，能否在主推理前消费新指令并重新构建 Context？（真实实验：预算 325，压缩后估算 322，新增指令后明确返回 ErrBudget；未发起旧 Context 的主推理）
- [ ] 如何处理动态用户输入导致已压缩 Context 再次超预算？（预留空间、再次压缩、调用方调整预算或恢复策略，尚未选择）
- [ ] 如何确定性验证辅助推理期间 Steering 到达后，复用摘要的成功路径和超预算路径？（已有真实失败路径证据）
- [ ] 如何区分 Context 构建 / 推理准备与实际 Model Dispatch 的日志？（本次 step 3: model 已打印但未发送请求；关联 Part 10 Observability）

本阶段证据：[文章](../articles/zh-CN/04-steering-interruptions.md)、[研究记录](zh-CN/research/04-steering-interruptions.md)、[规格](zh-CN/specs/004-steering-interruptions.md)。

## 05. 权限与安全（Permission & Security）

- [x] Agent 的权限管理应该如何设计？
- [x] LLM 是否应该参与权限决策？
- [x] 权限应该绑定到 Tool、Action、Resource，还是具体参数？
- [ ] RBAC、ABAC 和 Capability-based Authorization 哪种更适合 Agent？
- [x] 如何设计 Allow / Ask / Deny 决策机制？
- [ ] 如何定义系统策略、用户策略和任务策略的优先级？
- [x] 用户授权是否应该具有生命周期？
- [x] 如何支持一次性授权、Task 授权和 Run 授权？
- [ ] 如何支持跨 Session 的授权？
- [ ] 如何防止一次性授权被并发重复消费？
- [x] 用户授权后，如何保证实际执行的操作与审批内容一致？
- [ ] Agent 等待用户授权时，应该阻塞还是保存状态并退出？
- [x] PermissionManager 和 Sandbox 的职责有什么区别？
- [ ] 如何限制 Shell Command 的实际能力？
- [x] 如何在 Runtime 执行边界阻止被 Prompt Injection 诱导的未授权工具调用？
- [ ] 如何进一步防御 Prompt Injection、已授权操作滥用与信息泄露？
- [x] 用户能否在 Agent 执行过程中撤销权限？
- [x] Steering 和 Permission Revocation 应该如何协作？
- [ ] 如何限制 Subagent 的权限？
- [ ] 如何记录和审计 Agent 的权限决策？

- [ ] Persistent 授权应如何保存、过期与撤销，并在恢复执行时重新校验？

Part 5 已发布 v0.5.0。已勾选项目仅代表当前最小实现的研究范围已完成，不代表通用权限系统或安全问题已解决。保留现有 Policy、Approval Broker 与 Run 范围共享 Grant Store，不进行 Permission Manager 重构；跨 Session 授权、持久化审批、并行消费、审计与 Sandbox 仍待研究。详见 [文章](../articles/zh-CN/05-permission-security.md)、[研究记录](zh-CN/research/05-permission-security.md)、[规格](zh-CN/specs/005-permission-security.md)。

## 06. 会话与状态管理（Session & State Management）

- [x] Agent Session 应该维护哪些状态？Phase 6A 仅保存完成的对话历史；四组真实实验见 [研究笔记](zh-CN/research/06-session-state-management.md)。
- [x] Run 与 Task 的显式状态是否能保持原有行为？Phase 6B 回归已由作者确认；6D 再次通过本地 Go 检查。
- [x] Resume 时怎样保留已消耗的预算，并显式授权追加额度？6D Experiment 1：2/2 → 3/4；Experiment 2：2/8 → 3/8。
- [x] 如何依据 Phase 和 History 找到恢复点，并复用现有 Agent Loop？6D 的两个只读工具恢复实验已通过，见 [研究笔记](zh-CN/research/06-session-state-management.md#6d-阶段--执行恢复已验证)。
- [x] 应该在哪些位置创建 Checkpoint？6C 采用 operation-level 边界；6D 使用两类未完成工具调用的 Checkpoint 成功恢复。
- [ ] Agent 执行到一半发生进程崩溃，如何恢复？6D 已验证 main model_returned / tool_executing 的只读工具恢复；6E 已验证带原始幂等键的副作用恢复。其他阶段、自动故障检测和不支持幂等的外部副作用仍待研究。
- [x] 对于支持幂等键的具体工具调用，如何避免恢复过程中重复产生副作用？6E 两组真实 CLI 实验通过：写入前崩溃后补做，写入后崩溃后复用原结果，工单文件 SHA-256 不变。见 [研究笔记](zh-CN/research/06-session-state-management.md#实测结果2026-12-18)。
- [ ] 不支持幂等或无法确认原始调用身份的外部副作用如何查询、核对和处理？6E 暂时拒绝不安全的恢复。
- [ ] 如何支持长时间等待人工审批？
- [ ] Event Log 和 Session Snapshot 应该如何配合？

## 07. 记忆的生命周期（Memory Lifecycle）

7A 研究范围：显式记忆写入、跨 Session 使用、临时 Context 注入与预算；先复用 Tool Runtime 和本地 JSON。7B 自主判断已记录四次探索性实验：普通偏好未保存、明确未来范围的偏好已保存但 origin 不准确、一次性指令与重复偏好均未新增；7C 已记录五组真实实验（删除组正确删除但出现额外相同值更新）；相同值更新防护已实现且受控复测通过。7D 确认保留全量 Memory 注入，延期 Retrieval 与额外付费规模实验；大规模记忆的相关性、回答质量与主动/按需检索的取舍仍待研究。见 [研究记录](zh-CN/research/07-memory-lifecycle.md) 与 [规格](zh-CN/specs/007-memory-lifecycle.md)。

- [ ] Working Memory 和 Long-term Memory 有什么区别？
- [ ] Context Compaction 和 Memory Consolidation 有什么区别？
- [ ] Agent 如何判断哪些信息值得长期保存？
- [ ] 为什么 Hermes 使用 Markdown 文件保存记忆？
- [ ] Memory 文件不断增长，如何控制大小？
- [ ] OpenClaw 的 Memory Lifecycle 是如何设计的？
- [ ] Memory Flush 为什么发生在 Context Compaction 之前？
- [ ] Daily Memory 和 Long-term Memory 分别承担什么职责？
- [ ] 如何设计 Memory Search 和 Hybrid RAG？
- [ ] 为什么需要 Recency Decay？
- [ ] 记忆的时间衰减是否意味着删除记忆？
- [ ] Dreaming 应该在什么时间触发？
- [ ] Dreaming 的哪些环节需要 LLM，哪些可以使用确定性算法？
- [ ] 如何将短期经历晋升为长期知识？
- [ ] 如何处理重复、矛盾和过时的记忆？
- [ ] 如何避免 Agent 保存错误或不可信的信息？
- [ ] 用户如何查看、修改和删除记忆？

- [ ] BM25、Vector Search 与 MMR 如何组合，各自解决什么问题？
- [ ] Agent Loop、Memory Subsystem 与 Dreaming Loop 应如何划分边界？

## 08. 技能与学习（Skills & Learning）

8A/8B 已实现目录元数据注入、工具按需加载与普通 Observation；两组真实实验符合预期，作者确认本地 Go 检查通过。8C 两组真实实验验证用户引导的创建和跨任务复用，并记录额外失败查询及格式偏差；作者确认本地 Go 检查通过。8D 不新增实现，暂由人工维护文件。见 [研究记录](zh-CN/research/08-skills-learning.md)。

- [x] Memory 和 Skill 的区别是什么？（本阶段：可复用信息与任务方法；见 [文章](../articles/zh-CN/08-skills-learning.md)）
- [ ] Agent 如何从成功的任务执行过程中提取 Skill？
- [ ] Skill 应该使用自然语言描述还是可执行代码？
- [x] 如何发现并加载与当前任务相关的 Skill？（目录元数据 + 模型选择 + load_skill；两次探索实验通过，不保证任意任务的选择质量）
- [ ] 如何验证 Agent 自动生成的 Skill？
- [ ] 如何管理 Skill 的版本与权限？

## 09. 子 Agent 与任务委派（Subagents & Delegation）

已确认同步工具委派、显式传入任务、独立 History、固定只读能力、共享 Task 预算与不可重放的委派边界；初次同步实验部分通过（多一次失败查询）；结构化证据交付后的复测通过（5 次模型调用、没有重复查询）。显式批量并发、静态均分预算与独立结果的双任务真实实验通过（6 次模型调用）。作者确认最新本地 Go 检查通过，PR 与 main CI 均通过；已发布 v0.9.0。见 [研究记录](zh-CN/research/09-subagents-delegation.md)。

- [x] 为什么需要 Subagent？（独立工作边界与有限并发，见 [文章](../articles/zh-CN/09-subagents-delegation.md)）
- [ ] 什么时候应该创建 Subagent？
- [x] Subagent 应该继承哪些 Context？（明确传入必要任务信息，不默认继承 History）
- [x] 如何实现 Context Isolation？（独立 History、RunState 与 Runtime）
- [x] 如何限制 Subagent 的执行预算？（静态分配、完成后按实际消耗结算）
- [x] 如何实现权限继承与最小权限原则？（仅限当前固定只读工具子集与现行 Policy，不继承授权）
- [x] 如何聚合多个 Subagent 的执行结果？（按输入顺序收集成功结果和错误；结构化证据交付）

## 10. 可靠性与可观测性（Reliability & Observability）

10A 已实现独立、可选的 JSONL 元数据追踪，复用现有 Agent Loop 和 Runtime；作者确认本地 Go 检查及真实 API 实验通过（3 Runs、6 Model Calls、3 Tool Calls、24 个事件）。见 [研究记录](zh-CN/research/10-reliability-observability.md)。10B 两组实际磁盘 Checkpoint / Ticket Store 与 Trace 集成测试已通过，作者确认本地 Go 回归检查通过；10C 已整理基于 8C、9A、10A 实验的离线评估，区分语义正确性、指令遵循与执行开销，不引入新模型调用或评分框架。见 [文章](../articles/zh-CN/10-reliability-observability.md) 与 [Workshop](../workshops/zh-CN/10-reliability-observability.md)。作者确认最终本地 Go 检查通过，PR 与 main CI 通过；已发布 v0.10.0。以下开放问题保留，不代表第十章承诺实现的范围。

- [ ] 如何追踪 Agent 的完整执行过程？（10A 已支持相关联的元数据事件；不承诺完整、持久的审计日志）
- [ ] 如何记录每次 LLM 和 Tool Call 的成本及延迟？（10A 已记录调用时长与 provider Usage；未实现费用核算）
- [ ] 如何区分模型决策错误和 Harness 实现错误？
- [ ] 如何实现 Agent Execution Replay？
- [ ] 如何测试具有不确定性的 Agent？（10B 测试确定性 Harness 保证；10C 离线复核少量真实案例，统计评估延期）
- [ ] 如何评估 Agent Harness 的设计是否真正改善了任务完成率？

---

## 研究原则

- 从真实的工程问题出发。
- 先实现最简单的可运行方案。
- 通过实验发现设计的局限。
- 优先使用确定性的工程逻辑。
- 仅在需要语义理解和推理时引入 LLM。
- 区分现有框架的实现、自己的设计与尚未验证的假设。
- 每个架构决策都应该能够解释为什么需要它、做了哪些取舍。
