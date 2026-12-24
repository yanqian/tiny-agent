# Part 3 — Context Management

[简体中文](../zh-CN/specs/003-context-management.md)

Status: initial scope approved; Phase 3A live traces recorded; Phase 3B author-reported local tests and vet passed; Phase 3C CI passed and live comparison recorded; Phase 3D optional compaction implemented; PR CI and exploratory live validation recorded. Article and architecture reviewed by the author; default-configuration smoke test passed. Published as [v0.3.0](https://github.com/yanqian/tiny-agent/tree/v0.3.0).

## Contract

- History remains an in-memory slice of original messages for a single task.
- The first system and user messages are pinned. At a pre-inference boundary, subsequent messages must consist of assistant tool-call messages followed by all matching tool results, without orphan, duplicate, or missing results. IDs are unique within a batch; results may arrive in any order within that batch.
- A group is a half-open message range. Never split a group. Final assistant responses are not passed to Build in the current single-task loop.
- Build validates the entire history even if old groups will be omitted.
- A positive configurable input budget limits the local estimate of selected messages and all tool definitions. The pinned prefix must fit; if groups exist, the newest group must also fit. Otherwise return ErrBudget. Select recent contiguous groups backward until the first non-fitting candidate. Do not skip it to pick older groups.
- Preserve original message order and do not mutate history. Returned message slice has independent top-level storage; nested values remain shared read-only.
- Use field-based estimation without correlation IDs for budget selection. Never remove IDs from the model request. Provider usage is observation only, not a calibration input. The budget is not a guarantee of provider context-window fit; callers must leave room for output and estimation error.
- Sliding-window mode performs no summary generation. Neither mode implements semantic retrieval, persistent memory, usage calibration or tool definition pruning.

- CLI context-budget=0 disables selection (default during comparison); positive values enable selection; negative values are rejected. Build runs before each model invocation. Only selected messages go to Generate and usage/estimate tracing. The original history continues to receive all replies and tool results.
- Context budget errors terminate before the next model call. A tool may already have executed before its result is found too large; current fixtures are read-only.

## Validation

Deterministic tests: pinned-only, exact budget, multi-call atomicity, contiguous suffix, malformed groups, fixed/latest budget failures, estimator errors and history preservation. Phase 3C adds scripted bounded/unbounded model calls and budget-error tests. Live comparison recorded: full history completed, budget 310 repeatedly alternated tools and exhausted MaxSteps. See [research notes](../research/03-context-management.md).

## Optional compaction

- Enable with -compact and a positive -context-budget. Default remains sliding window when a budget is enabled.
- On main context overflow, retain pinned messages and latest complete group; summarize all older uncompacted groups plus previous summary with one tool-free model invocation. Keep original history unchanged.
- State consists of summary and exclusive original-history offset, scoped to one run. Commit state only after successful budget recheck. Already compacted raw history is not sent again.
- Summary is an assistant data message, not a privileged instruction. No guarantees of semantic fidelity.
- At most one compaction attempt per build. Fixed/latest overflow, empty or invalid model response, summary overflow and provider errors terminate explicitly.
- Auxiliary calls share MaxSteps and timeout; reserve one main call. Main input budget does not constrain auxiliary input; log actual usage of both types. Compaction overhead counts toward the total comparison.
- Tests cover incremental state, reuse without recompression, oversized results, and total model-call budget. Live validation recorded: budget 310 failed with estimated size 319; budget 325 returned an answer with partial semantic loss. PR CI passed for ea6de8c; see research notes. No universal completion or exact provider budget guarantee.

## Final validation

The author supplied a successful default-configuration smoke test: three main model calls, two executed tools, no tool errors; correct qualitative impact, unknown affected-user count, related metric checkout_errors, and 120 failed requests in five minutes (not unique users). Exact local SHA and model snapshot were not included in this final trace. [PR CI run 47133764350](https://github.com/yanqian/tiny-agent/actions/runs/47133764350) passed on code-identical revision `a01d0a9e1f468720fa401ec1b24bb2812c800426`. No new Go changes in this final documentation update.

## Publication

PR #3 merged into main at `a439ac5611190c626892cc99f2e90a5e340135c7`. The remote v0.3.0 tag resolves to that commit. [Main CI run 47136692589](https://github.com/yanqian/tiny-agent/actions/runs/47136692589) completed successfully. The v0.1.0 and v0.2.0 tags remain unchanged. Publication does not imply that the open compaction fidelity problems have been solved.
