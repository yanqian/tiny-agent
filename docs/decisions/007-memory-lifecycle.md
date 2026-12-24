# 007 — Start with tool-driven Memory

[简体中文](../zh-CN/decisions/007-memory-lifecycle.md)

Status: starting direction confirmed; three 7A live experiments passed on 2026-12-19. Final local deterministic regression confirmed on 2026-12-21; PR and merged-main CI passed; v0.7.0 is published.

Question: How can an Agent reuse durable information without continuing the same Session or loading all historical conversations?

Options: reuse a Session indefinitely; extract and store memory after each task; allow selective writing during normal tool execution.

Decision: Begin with the in-loop `save_memory` tool for explicit requests and agent-inferred information. Keep one workspace-local JSON store. Reuse Runtime authorization and the existing Context Manager by constructing a temporary, memory-enriched request view; do not extend original History with injected records.

Why: This exercises memory independently of session continuity and requires neither extra model-call orchestration nor a retrieval service. A small structured file supports stable identity for later updates and deletion.

Consequences: The model can choose unsuitable memories or miss useful ones; origin is a claim rather than verified provenance. A write is an independent persistent side effect, not a session commit or safe replay. All-memory injection consumes context budget and does not provide strong isolation from untrusted content. Validate explicit persistence first, then autonomous writing and lifecycle operations. Defer search, consolidation and background processing until evidence justifies them.

Evidence: the [observed 7A results](../research/07-memory-lifecycle.md#observed-live-experiments-2026-12-19) show an explicit save and a separate Session using that preference, while the no-memory control did not. Both investigation runs used the same two tools and three model calls. Evidence plan: [7A research notes](../research/07-memory-lifecycle.md#phase-7a--memory-persistence), [specification](../specs/007-memory-lifecycle.md).

Follow-up evidence: [7B exploratory trials](../research/07-memory-lifecycle.md#phase-7b--autonomous-memory-exploratory-trials-2026-12-19) show that tool-driven saving is possible without an explicit remember command, but may be missed and origin classification can differ from the intended meaning. The temporary and paraphrased preference trials did not write; SHA-256 stayed unchanged. These limited runs do not establish autonomous writing or deduplication reliability. No change to the implementation was made for the trials.

## Phase 7C — Explicit record lifecycle

Question: When a user changes a durable preference or asks to forget information, how can the Agent manage conflicting records without a separate consolidation system?

Decision (author-confirmed): allow `save_memory` to update an existing ID; expose a separate `delete_memory(id)` tool. Continue supplying all current records as context data. The model decides which memory is relevant and which changes are durable, and Store performs the exact operation or refuses an unknown ID. Preserve identity and creation timestamp, set updated_at only after an update, and retain compatibility with earlier JSON.

Why: stable record identity, tool authorization and atomic replacement already exist. No additional manager, retrieval pass or background consolidation is required for these experiments.

Consequences: prompt guidance differentiates temporary exceptions and user-requested deletion, but model behavior is not verified authorization. Memory deletion is not historical data erasure, no operation guarantees semantic conflict resolution, and unkeyed mutations remain non-replay-safe. See [7C specification](../specs/007-memory-lifecycle.md#part-7c--memory-lifecycle) and [experiment plan](../research/07-memory-lifecycle.md#phase-7c--memory-lifecycle).

Follow-up evidence: [7C live trials](../research/07-memory-lifecycle.md#observed-7c-live-experiments-2026-12-19) confirmed temporary exceptions, in-place preference updates, updated recall and negative recall after deletion. The deletion trial partially passed: the model also requested an identical update to the retained preference, unnecessarily advancing its timestamp. The author approved a deterministic exact-match no-op guard: preserve the record and skip writes when its ID, trimmed input content and origin match, returning an unchanged observation. Semantic deduplication, prompt changes and further abstractions are not implied by this result. The guard is implemented; a [controlled live retest](../research/07-memory-lifecycle.md#controlled-no-op-retest-2026-12-19) returned Unchanged memory with matching file hashes after the author synchronized to the new implementation. Local deterministic regression, race tests, formatting and vet were confirmed on 2026-12-21.

## Phase 7D — Keep Load All for the small-store prototype

Question: Should Part 7 introduce retrieval when the memory store can grow beyond the current small demonstration?

Options: inject all records; select relevant records proactively before a model call; expose an on-demand search tool.

Decision (author-confirmed): retain the existing all-record injection. Defer retrieval, automatic consolidation and vector storage until real usage indicates a need. Do not run additional paid scaling trials for this release.

Why: current experiments use a small store, and the fixed-input budget already bounds main requests when enabled. A search system introduces its own relevance and recall trade-offs. A preference can be useful even without matching task keywords, while on-demand search requires the model to recognize that it should look for memory.

Consequences: memory data increases prompt size and is not independently evictable by the Context Manager. A sufficiently large store can exhaust an enabled input budget before dispatch. The impact of a large volume of irrelevant memories on task quality remains unmeasured. See the [deferred experiment and alternatives](../research/07-memory-lifecycle.md#phase-7d--memory-retrieval-deferred).
