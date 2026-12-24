# Part 7A — Memory Persistence

[简体中文](../zh-CN/specs/007-memory-lifecycle.md)

Status: implemented; all three 7A live experiments passed on 2026-12-19. Final local deterministic regression and formatting checks passed on 2026-12-21; PR and merged-main CI passed on 2026-12-21. See [observed results](../research/07-memory-lifecycle.md#observed-live-experiments-2026-12-19).

## Scope

- Opt in with `-memory`. Load the workspace-local `.tiny-agent/memory.json` once per CLI run; share the Store between Agent and tool. A missing file means an empty store, not an immediate write. Without the flag, neither memory nor the tool is supplied.
- Each entry has a harness-generated ID, nonempty content, `origin` (model-declared `user_requested` or `agent_inferred`) and UTC creation time. No category, vector or importance score. Malformed stored data is rejected.
- `save_memory(content, origin)` creates a record through the existing Runtime. In demo permission mode the flag explicitly allows the tool; other permission modes retain their original policy. Origin does not assert trusted authorization. The flag authorizes loading memory for model context; tool permission governs writes.
- Write the complete JSON array using a private temporary file and rename; expose the new record in memory only after successful replacement. A successful write is a separate side effect even if the Run later fails. One sequential writer, synthetic data only; no power-loss or cross-process consistency guarantees.
- Before a main model call, construct a detached request view with the same message indices as original History. Append serialized memories, clearly labeled as reference data, to the temporary System Message. Include them in the existing input budget/estimate before selection or compaction. When budget selection is disabled, no new token budget is imposed. A budget failure must stop before the main call, rather than discard memories silently.
- Memory content does not authorize tools, override current trusted instructions, or make external state current. System-message labeling is prompt guidance, not strong security isolation.
- Preserve raw Run/Session/Checkpoint history; the memory injection itself is not added as a message or persisted in RunState. Genuine user messages, model tool calls, observations and answers are still recorded normally.
- Memory writes are not replay safe and have no keyed handler. Existing 6D/6E preflight rejects pending memory writes during resume. Other supported recovery uses currently enabled memory configuration and current store, not a frozen memory snapshot.

## Non-goals

No updates, deletion, duplicate detection, semantic search, independent extraction call, background consolidation, concurrent writers or persistent user authorization yet. Autonomous writing is possible through the same tool but its quality has not been established.

## Acceptance

1. Deterministic store, context, permission and resume tests pass together with existing regressions.
2. Live explicit save creates a record, an independent Session with memory disabled does not receive the record, and an independent Session with memory enabled receives and can use it.
3. Report actual behavior and limits in [research notes](../research/07-memory-lifecycle.md); do not equate a single successful trace with general memory quality.

# Part 7C — Memory Lifecycle

Status: implemented; five live trials recorded on 2026-12-19 (four passes, one partial pass: correct deletion but an unnecessary same-value update advanced the retained record's timestamp). The exact-match no-op guard subsequently passed a [controlled live retest](../research/07-memory-lifecycle.md#controlled-no-op-retest-2026-12-19) with unchanged file hashes; the original combined deletion trial remains a partial pass. Final local deterministic regression, race tests, formatting and vet passed on 2026-12-21. PR and merged-main CI passed; v0.7.0 is published. See [observed results](../research/07-memory-lifecycle.md#observed-7c-live-experiments-2026-12-19). The 7A contract above describes the original create-only phase. The following extends it.

- `save_memory(content, origin, id?)` creates when id is omitted, and updates exactly the matching existing record when id is supplied. Explicit empty IDs, unknown fields and duplicate arguments are invalid. Unknown IDs return MEMORY_NOT_FOUND rather than silently creating records.
- Preserve ID and creation time during update. Replace content and the stated origin, and set updated_at to the current UTC time when either changes. If trimmed input content and origin exactly match the identified record, return `Unchanged memory <id>` without replacement or timestamp changes. Older records without updated_at remain valid and are not migrated; the field is omitted until the first actual change. The unchanged path remains subject to ordinary permission checks.
- `delete_memory(id)` removes exactly one matching record; unknown IDs are refused. Removing the last record leaves an empty JSON array, which can be loaded again.
- All mutations share the existing temporary-file/rename path. Publish the replacement in memory only after a successful file write. No concurrent writers, no history versioning or rollback of external writes with a failed Run.
- Register both tools with the existing Runtime when `-memory` is enabled. Default demo policy permits the registered memory tools; other policies are unchanged. Resolvers distinguish create (memory/local), update (memory/ID) and delete (memory/ID). The model is instructed to update durable changes rather than temporary exceptions, and to delete only when the current user explicitly requests forgetting. This prompt guidance is not a trusted consent check or mandatory human approval. Both mutation tools remain non-replay-safe; recovery declines a pending memory mutation in its existing preflight.
- Load all current memories into the temporary request view with existing budget checks. A mutation is visible in the next main model call. The original History is unchanged by injection, and deletion does not erase old user messages, tool traces, answers, Sessions or checkpoints.
- Semantic duplicate detection and conflict decisions remain model-driven and imperfect. No automatic expiration, consolidation, relevance retrieval or additional extraction call.
- All-record injection remains the confirmed scope for Part 7. Memory is part of the pinned request-only System Message; an enabled estimated input budget may reject a request if fixed input is too large. The planned scaling experiment was deferred without execution; task-quality effects of large stores remain unknown.

Acceptance: legacy-file compatibility, stable identity/creation time, updated timestamp, byte-identical no-op update with preserved timestamps, exact deletion, empty store reload, failed-write isolation, unknown-ID refusal, permission enforcement, and next-request visibility tests. Run the five planned [live experiments](../research/07-memory-lifecycle.md#phase-7c--memory-lifecycle) using the two 7A/7B records and fresh Sessions. Record actual tool calls, unchanged-file hashes, and outcomes.
