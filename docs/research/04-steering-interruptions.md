# Steering & Interruptions — 讨论笔记

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论以消费时机区分 Steering Queue 与 Follow-up Queue：前者在当前任务 Safe Point 注入消息，后者在当前任务结束后消费。倾向通过 UI/API 明确指定投递语义，消息内容与路由分离。这是设计倾向，尚未采纳具体队列实现。

Steering 改变执行意图；Cancellation 尝试终止正在执行的工作，不能保证撤销外部副作用。待研究 Safe Point、并发控制、退出竞态、未执行 Tool Call 拦截、运行中取消和副作用补偿。

相关问题见 [Research Backlog](../questions.md)，外部证据统一登记在 [references.md](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。

## Phase 4A–4B — initial implementation

Author approved conservative interruption: at a safe point, skip every not-yet-started call in the current batch, generate explicit correlated skipped observations, then append new user instructions in FIFO order. Do not interpret the instruction in the harness. In-flight work may finish; cancellation is separate. A mutex-protected single-run queue provides Submit, drain, and atomic final-answer admission closure. A successful submission means queued, not guaranteed processed if the run fails or exhausts its budget. A tool dispatch is committed at its last queue check; input arriving after that check can only affect later calls. No rollback or permission enforcement. Initial integration supports full history only; bounded context plus steering is explicitly rejected until the Part 3 grammar and retention policy are extended. No CLI interactive input yet. Follow-up and lifecycle/error delivery remain future steps. Deterministic tests added; Go execution and CI pending.

## Context integration

The author reported all five initial steering tests and all package race-detector tests passing after checkout of 6c44d36; no vet diagnostic was supplied. The initial full-history restriction is now removed. The author approved pinning all user instructions verbatim, not summarizing or evicting them. Groups validates complete tool batches while allowing user messages and tool-free assistant replies between batches. Sliding window keeps all user messages in order, along with a recent contiguous suffix of complete tool batches. Compaction keeps pinned user messages on both sides of its original-history offset and supplies user instructions separately to the summarizer. User instructions remain authoritative as actual user messages, not summary text. A budget that cannot hold mandatory input fails explicitly. Recheck queued steering after context construction because compaction may have called the model. Pinning all user messages can grow fixed input; conflict resolution, instruction consolidation and permission enforcement remain out of scope. No provider live validation or Go tests for this revision yet.

## Phase 4C.2 — follow-up and task lifecycle

Author reported all contextmanager tests (including pinning/compaction/superseded reply), all five steering tests, and race-detector runs for every package passing on the context-integration checkout. Exact local tree and vet output not separately verified. Author approved inherited history, system prompt, tool runtime and compaction state; per-task model-call budget; shared run timeout; FIFO follow-up. Implemented nested loops and separate explicit FollowUpQueue. At final response, a combined lock decision prioritizes pending steering, then selects a single follow-up, otherwise closes both queues atomically. A message submitted after transition applies to the next task. Existing Run returns only the last answer; prior answers remain in history but may be omitted by bounded selection. Failed runs stop rather than executing queued follow-ups; acceptance is not a delivery guarantee. No idle waiting, queue capacity, total task cap, intermediate-answer callback or persistent session. Added deterministic tests for FIFO/budget reset, steering priority, shared cancellation and compaction continuity. Validation of this revision pending.
