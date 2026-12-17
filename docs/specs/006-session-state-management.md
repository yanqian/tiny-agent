# Part 6A — Conversation sessions

Status: Phase 6A live experiments 1–4 observed on 2026-12-17; see [research notes](../research/06-session-state-management.md). Go checks remain unconfirmed. Phase 6B implementation draft; deterministic regression pending.

- A CLI run without `-session` preserves the v0.5.0 behavior: no persistent history.
- `-session ID` loads or creates a local session in `.tiny-agent/sessions/ID.json`. IDs use 1–64 lowercase ASCII letters, digits, hyphens or underscores, starting with a letter or digit. A missing file starts a new session; invalid or unreadable existing files fail rather than silently resetting history.
- The snapshot contains ID and original conversation history (user, assistant, tool messages), including tool-call correlation IDs. The current run supplies its own system prompt. Saved history must start with a user message, contain complete tool batches, and end with a nonempty tool-free assistant reply.
- Agent updates the supplied session only on successful completion of the entire run, including any follow-up tasks. CLI saves that snapshot after Run returns successfully. A failed run does not replace the preceding snapshot. A save error is reported separately from task execution; external effects are not rolled back.
- Save uses a private temporary file and rename; this is not a power-loss durability guarantee. The directory is gitignored; files are plaintext, not encrypted. Use only synthetic data. The working directory and local files are trusted; this is not a multi-user security boundary.
- Model-call budget, steering/follow-up queues, compaction state, grants and pending approval remain run-local (model-call budget resets per task). No previous tool call is replayed. Prior tool observations can still be visible as historical data even if the current permission policy denies a new read.
- Existing ContextManager still builds the model-facing context from original history. Its user-message pinning can eventually exhaust the context budget; compaction may be repeated across runs.
- No concurrent writes to the same session, schema migration, checkpointing, crash recovery, external effect reconciliation, or session-scoped grants.

## Planned validation

Deterministic tests: store round-trip including tool correlation, replacement, isolation, invalid IDs and snapshots; restore into a new Agent with a fresh budget and current system prompt; no-session compatibility; failed run leaves history unchanged.

Live experiments (sequential, using synthetic demo records):

```bash
go run ./cmd/tiny-agent -session demo-6a -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
go run ./cmd/tiny-agent -session demo-6a -debug \
  "How many requests failed? Answer using only the prior conversation, without calling tools."
go run ./cmd/tiny-agent -session fresh-6a -debug \
  "How many requests failed? Answer using only the prior conversation, without calling tools."
go run ./cmd/tiny-agent -debug \
  "How many requests failed? Answer using only the prior conversation, without calling tools."
```

Use unused IDs for a clean experiment. Compare restored/saved message counts, JSON history, model answers and tool-call traces. The same-session answer should reflect prior evidence (120 failed requests); controls lack that evidence, and should report uncertainty. Model output is probabilistic; verify the actual restored messages, not just the answer.

## Phase 6B — Explicit execution state

- Keep the existing `Run(ctx, input) (string, error)` and CLI contract. `RunWithState` additionally returns the final in-memory run snapshot, including on ordinary errors; it is not a live view or a resumable checkpoint.
- `RunState` owns a new opaque Run ID, optional Session ID, execution status, full original history (including the current system prompt), compaction state and the latest TaskState. Full history may contain incomplete tool batches on failure. It is not validated as a completed session.
- `TaskState` owns the run-local sequential task ID, status, max model calls, consumed model calls and last entered step. A zero task ID indicates no task started. The first task starts after run initialization, and every follow-up starts a fresh task; steering remains within the same task.
- Both primary and compaction model calls consume the existing task budget before invocation. Step remains an iteration count rather than a model-call count. A model error does not refund an attempted call.
- Run ends completed on success, cancelled on context cancellation/deadline error, failed on other errors. The running task receives the same terminal status; an already completed task stays completed when a later session validation fails. Only the latest task is retained, not a task ledger.
- Session history and Run history do not alias mutable message/tool-call slices. Commit still happens only at successful whole-run completion; CLI disk save remains separate. Queues, permission grants, approvals and runtime instances retain their existing ownership and are not part of this snapshot.
- No changes to file formats, logging, tool dispatch, compaction semantics, permissions, or cancellation policy. No checkpoint persistence, recovery or automatic resumption.

Validation: state on success, budget exhaustion and unexecuted tool proposal,
cancellation, invalid input, follow-up budget reset and compaction continuity,
session isolation, and existing full regression suite.
