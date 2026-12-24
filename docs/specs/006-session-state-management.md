# Part 6A — Conversation sessions

[简体中文](../zh-CN/specs/006-session-state-management.md)

Status: Phase 6A live experiments 1–4 observed on 2026-12-17; see [research notes](../research/06-session-state-management.md). Author confirmed Phase 6B go fmt, go test and go vet on 2026-12-17 after pulling 6135ad9; see research notes. Phase 6C checkpoint implementation available; the 6D recovery experiments use its incomplete checkpoints. Phase 6D implemented; author confirmed local Go checks and both live recovery experiments on 2026-12-18. Phase 6E implemented; both live side-effect recovery experiments passed on 2026-12-18; the author confirmed final local Go formatting, tests, race tests, vet and the default live smoke test on 2026-12-19.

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

## Phase 6C — Operation-level checkpoints

- Optional CLI `-checkpoint` writes the latest RunState for each Run ID in
  `.tiny-agent/checkpoints/<RunID>.json`. A synchronous trusted callback
  receives a detached copy of the state. Without it, no checkpoint file is
  created and the original CLI behavior remains.
- Status remains the overall run/task lifecycle; Phase describes the last
  attempted operation boundary. Ready marks task initialization or a skipped
  operation after steering. ModelCalling reserves the task budget before model
  invocation; ModelReturned records the accepted main assistant message or
  accepted compaction state. ModelKind distinguishes main from compaction.
  ToolExecuting records the exact ToolCallID before Runtime dispatch, not
  proof of permission, invocation or external effect. ToolReturned records a
  correlated observation (including denial or structured tool failure).
- Save at initial/new task ready, before and after main/compaction model calls
  (after the compaction result is accepted), before and after each tool call,
  at task completion, and at ordinary terminal run exit. Incomplete or
  invalid model results may leave ModelCalling; runtime errors may leave
  ToolExecuting. Terminal status does not erase the last attempted phase.
- Write failures stop subsequent operations and return ErrCheckpoint. A failed
  pre-model write refunds that in-memory reservation; an accepted pre-operation
  snapshot can conservatively count a reservation even if cancellation or
  process exit occurs immediately afterward. Steering is checked again after
  checkpoint I/O before main inference and tool dispatch; a superseded main
  reservation is refunded and a new Ready checkpoint is saved.
- A failed post-operation write does not undo external effects. No terminal
  write is retried after ErrCheckpoint: the last successful on-disk snapshot
  is retained. If an ordinary terminal save fails, return an error and do not
  commit Session memory. Successful terminal checkpoint precedes the
  in-memory Session commit; CLI session disk save remains separate, not atomic
  with checkpoint. Task completion callbacks may already have emitted an answer.
- Files use owner-only permissions, temporary file and rename; they are plaintext
  and may include original messages, system prompt, tool arguments/results and
  compaction summaries. Only use synthetic data. No fsync/power-loss guarantee.
  One latest file per run, no event log, no checkpoint load/resume API.
- Queues, active approvals, grants, model configuration, external side effects
  and exact resume semantics are not persisted. A queued follow-up may be lost
  if interrupted before its next ready checkpoint. A Ready or in-flight
  boundary alone does not establish safely resumable state.

Validation: deterministic checkpoint order and correlation for a multi-tool
batch; failure injection at five phases and terminal save; budget failure
preserves pending proposal; steering during checkpoint I/O; compaction
boundary; atomic replacement, file permissions, ID rejection and bad path.
Full Go checks confirmed by the author on the 6D branch; incomplete checkpoint
recovery observed in 6D. A [normal completed checkpoint and matching
Session](../research/examples/part-6/README.md) are archived; the original
incomplete snapshots and full boundary traces are not all available.

## Phase 6D — Execution recovery

- `-resume RUN_ID` loads the existing local checkpoint, automatically continues
  checkpoint writes under that ID, and takes no new input or session ID.
  `-extra-steps N` (default 0) extends the saved maximum model-call budget by
  N without resetting consumed calls or task/step counters. Reject negative
  or overflowing budgets and resume without remaining model-call capacity
  before dispatch. Explicit `-steps` and interactive mode are not supported
  with resume.
- Accept only running, failed or cancelled runs at main model_returned with
  pending calls, or tool_executing with the first unobserved call's ID.
  Validate the stored ID, task counters/status, session ID, completed history
  prefix and pending batch correlation. Reject invalid/missing checkpoints,
  completed runs, compaction model returns and other phases.
- Remaining calls are a suffix of the latest assistant batch, using existing
  observations to skip completed calls. Before running any pending call, all
  pending tools must be registered with ReplaySafe=true. This is deliberately
  stricter than retry safety for the never-dispatched model_returned case.
  Permission checks still occur through the existing runtime (after the
  pre-dispatch checkpoint, before the handler); no previous grants are
  inherited. Permission denials remain tool observations.
- Continue the same task through the existing tool dispatch and model loop.
  Restore the original history and compaction state; supply current CLI
  model, context, tool and permission configuration. Save subsequent
  checkpoints and commit the session only on success as in 6C.
- A checkpoint with a session ID is accepted only if that session file does
  not exist. A malformed existing session also blocks recovery. This check
  is not concurrency protection: stop the original process and do not
  execute other processes using the same run or session.
- No new persistent state, automatic recovery, durable grant restoration,
  interactive queue restoration, side-effect reconciliation, session CAS
  or locking. A later interruption at an unsupported phase remains
  unrecoverable in this phase. Only trusted synthetic local data is supported.

Validation: two live experiments (budget failure and interrupted read-only
tool) plus deterministic tests for identity/accounting, partial tool batches,
current permission, unsafe tools, unsupported/invalid state and checkpoint
load. Author confirmed local Go formatting, tests and vet on 2026-12-18.
Both live recovery experiments passed on the branch based on 8c3dcf2:
model_returned (2/2 consumed to 3/4 after explicit extension; session saved)
and tool_executing (2/8 consumed to 3/8 without extension). Both preserved
Run/Task identity, dispatched only the pending read_metric, and reached
completed. See the [actual traces and limitations](../research/06-session-state-management.md#phase-6d-execution-recovery-validated).
No independently obtained CI or race results are claimed.

## Phase 6E — Side effect recovery

- Preserve the existing `ReplaySafe` read-only contract and ordinary handler
  path. An optional trusted `ExecuteWithKey` handler represents a service
  capable of replaying the same operation with its original key and scope.
  The Harness automatically generates an opaque random key for a fresh keyed
  call, outside the model's schema and arguments. Before dispatch, record
  `IdempotencyKey` alongside the existing `ToolCallID` in the
  tool_executing checkpoint. Clear the in-flight key at other boundaries.
  Checkpoint I/O failure still stops dispatch.
- The two supported recovery phases are unchanged. For an unobserved
  in-flight mutation, require both a nonempty original key and the current
  keyed handler. A missing key on an older checkpoint must not be repaired
  by generating a new one. Never silently switch a keyed checkpoint to the
  ordinary handler. A not-yet-dispatched pending keyed call receives a new
  key at its first dispatch. Other pending mutations remain unsupported.
- Use one Runtime authorization and dispatch path. Current permission is
  checked again, with no restored grants. Keyed handler errors stop the run
  and preserve the in-flight checkpoint rather than treating an unknown
  outcome as a tool observation that could prompt a new operation. Ordinary
  handler errors and permission denials retain their existing behavior.
- `-ticket-demo` opts into the synthetic `create_ticket(title)` tool; the
  demo permission mode explicitly allows it only when enabled. Store
  tickets in .tiny-agent/tickets.json independently of checkpoints. The
  file maps each key to the ticket id/title and is atomically replaced with
  private permissions. Reusing a key with the same validated title returns
  the same result without a second write; a different title is refused.
  A different key can create a different ticket even for the same title.
  No actual external service or real incident is modified.
- `-ticket-crash before-write|after-write` is an opt-in synthetic abrupt
  process exit (status 2) at the keyed handler before the store write or
  after successful write but before the Observation. Requires a new run
  with `-ticket-demo -checkpoint`. Restore with `-resume RUN_ID -ticket-demo`
  and no crash flag. Use the same intact ticket file and workspace; never
  resume concurrently or with a changed external service scope. The caller
  must stop the original process.
- Keep the 6D budget, task, session, checkpoint I/O and phase limitations.
  No general operation ledger, query/status reconciliation, compensation,
  locks, concurrent writers, key expiry, power-loss durability or exactly-once
  semantics. Idempotency covers a retry of the same invocation only, not a
  semantically similar new tool call from the model.

Validation: deterministic tests for both windows and a persisted key round
trip, first dispatch of a pending keyed tool, permission denial, missing
key/capability, parameter mismatch, new keys, and original 6D regression.
Both representative abrupt-exit CLI experiments passed on 2026-12-18:
before-write replay created the missing ticket, and after-write replay
returned the original ticket with an unchanged ticket-store SHA-256 and
no additional ticket. Both retained the original Run, Task, ToolCallID,
IdempotencyKey and budget (1/8 → 2/8 model calls). See the [observed
results](../research/06-session-state-management.md#observed-experiment-results-2026-12-18).
Final local Go formatting, tests, race tests and vet passed as reported by
the author; the default-mode live smoke test also passed on 2026-12-19.
See the [final release-candidate validation](../research/06-session-state-management.md#final-release-candidate-validation-2026-12-19).
PR CI and main CI passed; v0.6.0 was published on 2026-12-19. See the [publication record](../research/06-session-state-management.md#publication--v060).
