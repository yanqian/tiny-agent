# 003 — Context management boundaries

[简体中文](../zh-CN/decisions/003-context-management.md)

Status: adopted for Part 3; published in v0.3.0; final default smoke test, PR CI and main CI passed.

Keep original in-memory history separate from the selected context. Preserve complete tool-call batches and their correlated results. Pin system and user messages, retain tool definitions, and use a configurable estimated input budget. Use field counting without correlation IDs for the estimate only; keep all IDs in requests. Actual Usage is observation only; reject usage-calibration state as unnecessary complexity.

Keep full history as the default, sliding window opt-in, and rolling LLM compaction separately opt-in. Compaction is justified by the observed repeat-call failure, but summaries can lose information and increase total consumption. Keep per-run summary and exclusive offset, a single attempt per build, newest group intact, explicit budget failure and a shared model-call limit. Do not add semantic retrieval, persistence or automatic recovery. Main input budget is not an auxiliary-request bound. See [specification](../specs/003-context-management.md) and [research](../research/03-context-management.md).
