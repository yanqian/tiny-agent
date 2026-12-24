# 009 — Reuse the Agent Loop for a delegated task

[简体中文](../zh-CN/decisions/009-subagents-delegation.md)

Status: design accepted by the author on 2026-12-22. The initial synchronous trial had an extra failed lookup; the structured-evidence retest and bounded batch trial passed. The author confirmed local Go checks on the latest revision. PR and main CI passed; released as v0.9.0 on 2026-12-23.

**Question:** how should an agent delegate work without expanding the execution engine?

**Alternatives:** predefined role-specific tools; a general delegation tool; separately managed long-lived child agents. For context, considered sharing parent history or passing a self-contained task.

**Decision:** use a general synchronous `delegate_task(task)` tool; build a new restricted Agent using existing RunWithState. Explicit task input, independent history, no inherited execution state; an ordinary observation returns the answer. Fixed read-only capability subset subject to current permission (no inherited interactive grants). Parent task has a shared model-call budget; no child persistence or automatic replay.

**Consequences:** contextual isolation and a clear cost bound without adding an Agent Manager. The parent must include relevant information, may receive imperfect results and pays for additional calls. No latency improvement is assumed. Parallel execution and richer lifecycle management require separate design and evidence.

## 9A follow-up — structured result handoff

The author classified the initial case as a partial pass because of the redundant failed parent lookup. Choose a deterministic result envelope rather than relying solely on natural-language fidelity. Keep the child answer and extract exact tool arguments and observations from recorded tool exchanges (preserve failures), excluding other child messages. The tool description asks the parent to use sufficient evidence before requesting more. No new model call or restriction on authorized parent tools; a targeted live retest completed with the exact evidence and no redundant parent lookup; general avoidance is not guaranteed. The envelope may add input tokens while preserving the single-observation boundary.

The author preferred an explicit batch delegation tool for future concurrency; the synchronous live follow-up passed, and the bounded batch design and experiment are recorded below.

## 9B — Explicit bounded batch

**Question:** how to run independent delegated tasks concurrently without introducing a scheduler or racing on the shared parent budget?

**Decision (author accepted 2026-12-22):** retain single delegation, add `delegate_tasks(tasks)` with static equal allocations before dispatch, one reserved parent call, a fixed per-child cap of four, wait for every child, settle actual usage only on the parent, and return independent ordered success/failure items. Bound one batch to two to four tasks. Reuse the same restricted child loop. Ordinary failures do not abort sibling work and no automatic retries are attempted. As with the single call, parent cancellation propagates; incomplete delegation is not replay-safe.

**Consequences:** simple bounded goroutines, no shared budget counter or separate lifecycle manager. A child cannot borrow another's unused allocation; partial failure returns an error instead of partial child evidence. Shared model, read handlers and estimators must support concurrent use; the CLI tokenizer and trace are protected. Waiting for every child can increase latency when one is slow. The two-task live trial passed with overlapping child execution and six total model calls. Performance benefits remain unmeasured.
