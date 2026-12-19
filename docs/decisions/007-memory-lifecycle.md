# 007 — Start with tool-driven Memory

Status: starting direction confirmed; three 7A live experiments passed on 2026-12-19. Deterministic regression confirmation pending.

Question: How can an Agent reuse durable information without continuing the same Session or loading all historical conversations?

Options: reuse a Session indefinitely; extract and store memory after each task; allow selective writing during normal tool execution.

Decision: Begin with the in-loop `save_memory` tool for explicit requests and agent-inferred information. Keep one workspace-local JSON store. Reuse Runtime authorization and the existing Context Manager by constructing a temporary, memory-enriched request view; do not extend original History with injected records.

Why: This exercises memory independently of session continuity and requires neither extra model-call orchestration nor a retrieval service. A small structured file supports stable identity for later updates and deletion.

Consequences: The model can choose unsuitable memories or miss useful ones; origin is a claim rather than verified provenance. A write is an independent persistent side effect, not a session commit or safe replay. All-memory injection consumes context budget and does not provide strong isolation from untrusted content. Validate explicit persistence first, then autonomous writing and lifecycle operations. Defer search, consolidation and background processing until evidence justifies them.

Evidence: the [observed 7A results](../research/07-memory-lifecycle.md#observed-live-experiments-2026-12-19) show an explicit save and a separate Session using that preference, while the no-memory control did not. Both investigation runs used the same two tools and three model calls. Evidence plan: [7A research notes](../research/07-memory-lifecycle.md#phase-7a--memory-persistence), [specification](../specs/007-memory-lifecycle.md).

Follow-up evidence: [7B exploratory trials](../research/07-memory-lifecycle.md#phase-7b--autonomous-memory-exploratory-trials-2026-12-19) show that tool-driven saving is possible without an explicit remember command, but may be missed and origin classification can differ from the intended meaning. The temporary and paraphrased preference trials did not write; SHA-256 stayed unchanged. These limited runs do not establish autonomous writing or deduplication reliability. No change to the implementation was made for the trials.
