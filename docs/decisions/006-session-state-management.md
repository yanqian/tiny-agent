# 006 — Persist completed conversation history first

Status: Phase 6A confirmed and live experiments observed; Phase 6B full-snapshot design confirmed, implementation pending regression validation.

Question: How can a second invocation continue the previous conversation when Run's history currently dies with the process?

Options: Keep one process alive; persist completed conversation history; persist partial execution state for exact recovery.

Decision: Persist completed history in a local JSON file keyed by an explicitly selected session ID. Keep transient execution state in Run/Task, not in Session. Use the current system prompt on every run; persist original messages rather than selected or compacted model context. Save only after successful completion of a whole Run.

Why: This demonstrates cross-process conversational continuity without introducing the substantially different problem of recovering incomplete tool execution. It preserves the current deterministic authorization and execution boundaries.

Consequences: Failed or cancelled runs do not change the prior snapshot. Existing external effects are not rolled back. Local history can grow and contains sensitive conversation data. Concurrent writers, durable approval, checkpoints and recovery are deferred. Atomic replacement reduces ordinary partial-file risk but does not guarantee power-loss recovery.

Evidence: See [Phase 6A experiments](../research/06-session-state-management.md) and the [specification](../specs/006-session-state-management.md).

## Phase 6B — Full execution snapshot

Question: Should Run retain a full working history or only append a delta
against the Session?

Decision: Full snapshot. Initialize Run from a copy of Session (with the
current system prompt), then update only Run. Commit the completed conversation
to Session on whole-run success. Retain the unfinished snapshot in memory on
ordinary failure via RunWithState. Task owns its budget and counters; Run owns
the history and compaction state.

Why: This matches the existing loop and avoids a dependency on a versioned
Session base when later studying recovery. Incremental records would reduce
duplication but introduce reconstruction and base-version questions.

Consequences: Full history may duplicate data. We retain only the latest task
state, not a task ledger. Checkpoints, persistence, concurrent writers, resume,
and external effects are deliberately deferred. The proposed explicit budget
increase on resume remains a later design question.
