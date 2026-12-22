# 009 — Reuse the Agent Loop for a delegated task

Status: design accepted by the author on 2026-12-22. Synchronous implementation demonstrated in one live run; author-reported Go checks passed. The parent made an extra unsuccessful metric lookup after the child returned a human-readable rather than exact metric name. Parallel execution remains a research question.

**Question:** how should an agent delegate work without expanding the execution engine?

**Alternatives:** predefined role-specific tools; a general delegation tool; separately managed long-lived child agents. For context, considered sharing parent history or passing a self-contained task.

**Decision:** use a general synchronous `delegate_task(task)` tool; build a new restricted Agent using existing RunWithState. Explicit task input, independent history, no inherited execution state; an ordinary observation returns the answer. Fixed read-only capability subset subject to current permission (no inherited interactive grants). Parent task has a shared model-call budget; no child persistence or automatic replay.

**Consequences:** contextual isolation and a clear cost bound without adding an Agent Manager. The parent must include relevant information, may receive imperfect results and pays for additional calls. No latency improvement is assumed. Parallel execution and richer lifecycle management require separate design and evidence.
