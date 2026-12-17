# 006 — Persist completed conversation history first

Status: Phase 6A design confirmed; implementation draft pending verification.

Question: How can a second invocation continue the previous conversation when Run's history currently dies with the process?

Options: Keep one process alive; persist completed conversation history; persist partial execution state for exact recovery.

Decision: Persist completed history in a local JSON file keyed by an explicitly selected session ID. Keep transient execution state in Run/Task, not in Session. Use the current system prompt on every run; persist original messages rather than selected or compacted model context. Save only after successful completion of a whole Run.

Why: This demonstrates cross-process conversational continuity without introducing the substantially different problem of recovering incomplete tool execution. It preserves the current deterministic authorization and execution boundaries.

Consequences: Failed or cancelled runs do not change the prior snapshot. Existing external effects are not rolled back. Local history can grow and contains sensitive conversation data. Concurrent writers, durable approval, checkpoints and recovery are deferred. Atomic replacement reduces ordinary partial-file risk but does not guarantee power-loss recovery.

Evidence: Tests and live experiments are specified in [Phase 6A](../specs/006-session-state-management.md); results are not yet recorded.
