# 006 — Persist completed conversation history first

[简体中文](../zh-CN/decisions/006-session-state-management.md)

Status: Phase 6A confirmed and live experiments observed; Phase 6B full-snapshot design confirmed and author regression passed; Phase 6C operation-level checkpoints implemented; Phase 6D execution recovery implemented, author-confirmed regression and both live experiments passed on 2026-12-18; Phase 6E implemented and both live side-effect recovery experiments passed on 2026-12-18, with author-confirmed final local Go checks and default-mode live smoke test passing on 2026-12-19.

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

## Phase 6C — Operation-level checkpoint boundaries

Question: Save once per step, or at individual operation boundaries?

Decision: Save the latest full RunState before and after model/tool operations,
with explicit Phase, ModelKind and ToolCallID separate from run status. Make
persistence opt-in. Stop subsequent operations if checkpoint write fails.

Why: A step can include more than one tool and a compaction model call.
Saving only at step completion loses finer-grained evidence. An in-flight
checkpoint captures intent, not proof of effects. A successful operation
followed by a failed save cannot be rolled back by this mechanism.

Consequences: More writes and full-history duplication; local plaintext,
atomic replacement but no power-loss guarantee. Session and checkpoint files
are separate. No automatic resume or exactly-once claims; approval and
side-effect recovery remain separate future decisions.

## Phase 6D — Resume an incomplete tool batch

Question: Can a new process continue the same task without repeating completed
operations or asking the model to rediscover the pending tool call?

Decision (author-confirmed): Support main model_returned and tool_executing
checkpoints with a pending tool batch. Derive pending calls from the original
history and correlate the in-flight call ID. Preserve the run, task, history,
compaction and consumed model budget; allow only explicit extra model calls.
Reuse the existing loop and tool runtime. A trusted registry ReplaySafe bool
defaults to false; only explicitly read-only demo tools may execute from the
pending batch. Recheck current permissions with a fresh grant store.

Why: The two 6C failure scenarios need the same continuation, not a recovery
manager or another state machine. A saved observation is sufficient to skip
an earlier tool in the batch; a missing observation at tool_executing does
not prove that the tool did not execute.

Consequences: Reject completed runs, other phases and existing session files.
Original processes must be stopped; no interactive resume, concurrent recovery,
session versioning, external side-effect recovery or exactly-once guarantee.
Current CLI configuration and live data may differ from the original run.

Evidence: [Phase 6D live recovery experiments](../research/06-session-state-management.md#phase-6d-execution-recovery-validated) on the branch based on `8c3dcf2` and author-confirmed local Go formatting, tests and vet. Both resumed the original Task and executed only the missing read-only tool call before one additional model call. The experiment does not resolve uncertain external side effects.

## Phase 6E — Idempotent tool recovery

Question: If a tool may have committed an external effect before the
Observation was saved, what makes dispatch safe on resumption?

Options: stop for manual resolution; query an authoritative operation status;
retry with the original request identity against an idempotent service.

Decision (author-confirmed): Explore keyed retry with manual refusal as the
fallback. Replay safety is a property of the concrete invocation. The trusted
registry declares an optional keyed handler; the Harness chooses the key and
persists it before first dispatch with the existing in-flight ToolCallID.
The Runtime passes it separately from model arguments and rechecks current
permission. A keyed in-flight replay must use the saved key, not mint a new
one. A not-yet-dispatched keyed call receives a new key at first dispatch.

Why: An in-flight snapshot cannot distinguish an effect that happened from
one that did not. A key alone cannot provide idempotency: the service must
honor the same operation identity, request parameters and scope. A simple
persistent synthetic ticket store puts the key-to-result record and ticket
in one atomic local replacement. No new recovery manager or workflow engine.

Consequences: The demo assumes one sequential writer, the same intact store
and no key expiry; current route/configuration must preserve the original
service scope. A keyless in-flight mutation, missing keyed capability or
unsupported phase still fails closed. Different logical tool calls get
different keys, even with identical arguments. No automatic reconciliation,
compensation, power-loss guarantee or general exactly-once claim.

Evidence: Both [Phase 6E live experiments](../research/06-session-state-management.md#observed-experiment-results-2026-12-18) passed on 2026-12-18. The before-write resume created the missing ticket; the after-write resume returned the original ticket and preserved the ticket-store SHA-256. Both reused the original key and task, and consumed only one additional model call. This validates the selected invocation-level mechanism for the synthetic store, not arbitrary mutations or exactly-once execution. Final local Go and race checks, vet, formatting and the default smoke test passed as reported by the author on 2026-12-19; see [final validation](../research/06-session-state-management.md#final-release-candidate-validation-2026-12-19). PR CI and main CI passed, and v0.6.0 was published on 2026-12-19; see the [publication record](../research/06-session-state-management.md#publication--v060).
