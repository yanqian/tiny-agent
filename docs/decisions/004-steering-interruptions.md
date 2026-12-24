# 004 — Input routing and execution lifecycle

[简体中文](../zh-CN/decisions/004-steering-interruptions.md)

Status: adopted for Part 4; published in v0.4.0; final regression, PR CI and main CI passed.

Problem: allow new user input during a run without breaking tool protocols or conflating cancellation with intent changes.

Decision: use explicit FIFO steering and follow-up queues, routed by the caller. Prefer deterministic safe-point admission over model classification. Skip all remaining calls in an interrupted batch and append correlated skipped observations before the new user messages. Do not preempt in-flight tools via steering. Use the existing shared context for cooperative cancellation.

Pin all user messages verbatim; select or compact older evidence separately. Introduce an outer task loop and per-task model budget while retaining history, runtime and compaction state. Atomically prioritize steering, then follow-up, then close admission. Synchronous completion callbacks emit committed answers outside locks.

Alternatives deferred: model routing, selective semantic filtering of stale calls, automatic deduplication, persistent sessions, separate cancellation manager, rollback and permission enforcement.

Consequences: explicit dispatch boundaries, preserved correlation, and simpler concurrency reasoning; no guaranteed model obedience, immediate preemption, recovery after failure, or bounded instruction growth. See [specification](../specs/004-steering-interruptions.md) and [research](../research/04-steering-interruptions.md).
