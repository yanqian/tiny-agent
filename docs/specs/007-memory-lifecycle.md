# Part 7A — Memory Persistence

Status: implemented; all three 7A live experiments passed on 2026-12-19. Author/CI confirmation of deterministic regression and formatting checks remains pending. See [observed results](../research/07-memory-lifecycle.md#observed-live-experiments-2026-12-19).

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
