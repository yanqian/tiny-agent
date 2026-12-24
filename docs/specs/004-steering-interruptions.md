# Part 4 — Steering & Interruptions

[简体中文](../zh-CN/specs/004-steering-interruptions.md)

Status: 4A–4D author-reported local tests and race detector passed; interactive CLI implemented; PR CI and three author-supplied live demonstrations passed their behavioral objectives; three additional steering-with-compaction traces recorded, including an observed budget-conflict failure path. Article and diagrams approved by the author; final default smoke and local race regression passed. Published as [v0.4.0](https://github.com/yanqian/tiny-agent/tree/v0.4.0).

- A single-run SteeringQueue accepts nonblank user messages concurrently and drains FIFO at safe points. Only Agent.Run mutates history.
- Drain before model iterations and immediately before each tool dispatch. A submission after the final check for a particular tool cannot prevent that dispatch; already running tools may finish.
- On steering during a tool batch, append skipped observations with the original call IDs for all remaining calls, then append user messages. Preserve actual results. Never execute skipped calls.
- At a candidate final answer, atomically prioritize pending steering, otherwise dequeue one follow-up, otherwise close both admissions. Steering continues within the current task budget; follow-up starts a new task. Closed queues reject submissions; acceptance is not a guarantee of consumption on failed runs.
- Steering is distinct from cancellation. Existing context cancellation and model-call budget remain in effect.
- Context selection pins the system message and all user messages verbatim, in original relative order. Complete tool groups remain indivisible. Tool-free superseded assistant answers are allowed at group boundaries. Both sliding window and compaction retain user instructions. Compaction receives all user instructions as separate context and only summarizes older non-user evidence; its offset remains an original-history boundary. Return a budget error if mandatory input cannot fit. Recheck steering before main inference after context construction. Interactive CLI routes explicit commands; no persistent session.
- No automatic permission enforcement, rollback or semantic filtering.

Tests: FIFO, pre-dispatch steering, mid-batch steering, final-answer supersession, closed admission, bounded steering, pinned user messages, compaction state reuse and budget errors.

## Follow-up

- Separate FollowUpQueue accepts nonblank messages in FIFO order. The inner loop never consumes it. Outer loop starts each next task by appending a user message after the previous assistant answer.
- Preserve original history, system prompt, runtime and compaction state across tasks. Reset model-call budget per task; use the same caller context and total deadline. No persistent session or independent per-task cancellation.
- At successful task completion, acquire steering then follow-up locks, consume steering first, then one follow-up if available, or close both admissions before returning. A steering message accepted after a task transition applies to the new task. A failure ends the run and closes both queues; accepted pending work may remain unprocessed.
- Run retains its existing string/error interface and returns only the last completed answer on successful run termination. Earlier answers remain in history, subject to context selection; optional synchronous OnTaskComplete callback delivers each committed answer before the next task.
- No total task-count cap or queue bound in this learning implementation; caller must supply a deadline for bounded run duration. No idle wait for future submissions.

## Cancellation and task completion

- Keep one caller-owned context for the run. Pass it to main and auxiliary model calls and tool handlers. Check cancellation before dispatch and before accepting a final answer. Cancellation is cooperative, not rollback; an in-flight operation can ignore cancellation or commit an effect. HTTP client cancellation does not prove remote inference stopped.
- An observed cancellation terminates the run with an error and closes both queues; queued work is not guaranteed to execute on failure. Do not dispatch remaining tools or follow-ups after observed cancellation.
- OnTaskComplete is optional and synchronous on the loop goroutine, outside queue locks. Emit once for each committed task answer, never a superseded candidate or a failed task. Run still returns its last answer on success; prior emitted answers survive later errors. The callback must return promptly and is not itself cancellable.
- Completion/next-task selection is committed by nextTask before the callback. If both queues were empty, admissions are already closed when the final callback runs. New input after a transition targets the next task. Cancellation after final completion has committed does not retroactively revoke the answer.
- Tests use channel barriers for in-flight cancellation, an HTTP test server for adapter cancellation, concurrent producers racing successful exit, and completion-event ordering and later failure. No live-provider cancellation claim.

## Interactive CLI

- Opt-in -interactive accepts newline-delimited /steer MESSAGE, /follow MESSAGE and /cancel on stdin. The reader runs separately from the agent loop and submits only through the explicit queue APIs. Reject empty or unknown commands; acknowledge queue acceptance, not task completion. EOF stops reading without cancelling the run. Scanner errors are reported; no idle waiting or reusable terminal session.
- Print each committed answer once using OnTaskComplete; do not print the returned final answer twice. Noninteractive default behavior remains unchanged. Ctrl+C and /cancel share run cancellation.
- Optional -tool-delay duration defaults to zero and wraps only synthetic demo handlers in a cancellable timer before execution. Reject negative duration. Delay does not change tool definitions or fixture results and is not a provider latency measurement.
- Reader may block in stdin until process exit; do not join a blocking terminal reader on run completion. This implementation is a one-run CLI, not a reusable background reader service.

## Live validation

See [research notes](../research/04-steering-interruptions.md#phase-4e--live-interactive-traces) for steering (remaining metric call skipped; redundant incident read), cancellation (during artificial delay), and follow-up (two answers with shared history). The initial three traces have no timing or token-usage measurements. Two subsequent [steering-with-compaction traces](../research/04-steering-interruptions.md#steering-with-compaction) record usage and demonstrate instruction retention with actual compaction at budget 355, but partial loss of incident detail. A further [live trace](../research/04-steering-interruptions.md#steering-arriving-during-compaction) queued steering during auxiliary inference. The final pre-dispatch check consumed it, rebuilt context and returned ErrBudget without a third main call. The budget-failure path is demonstrated; deterministic coverage and a successful fitting rebuild in this timing scenario remain unverified. Local final CLI race test and default smoke test passed.

[PR CI run 47297307527](https://github.com/yanqian/tiny-agent/actions/runs/47297307527) passed on `0efc7d315a345552498dc38994ba8ee55b833bbd` (formatting, unit tests and vet). The subsequent refinement changes documentation only; [PR CI run 47298457360](https://github.com/yanqian/tiny-agent/actions/runs/47298457360) passed on `44dcd655f5326623136b58ed4f50a01b554e7e40`.

## Final validation

Author approved the article and diagrams and supplied a successful default noninteractive smoke trace: three main model calls, two completed tools, no repeated calls, and a complete report (qualitative checkout impact, unknown affected-user count, checkout_errors, 120 failed requests in five minutes, explicitly not unique users). The smoke trace does not identify the exact local SHA or model snapshot. Author subsequently reported git pull --ff-only already up to date, go test -race ./... successful for all five packages (cached), and empty git status --short. A limited credential-pattern check of the current contents of all 30 PR-changed files found no OpenAI-like keys, GitHub tokens, AWS access key IDs or private-key headers. This is not a comprehensive secret audit or history scan. No Go changes in this documentation commit.

## Publication

PR #4 merged into main on 2026-12-04 at `736bb06fd2818a6281038491b565c097ebe673ed`. The remote v0.4.0 tag resolves to that commit. [Final PR CI run 47301868544](https://github.com/yanqian/tiny-agent/actions/runs/47301868544) and [main CI run 47302116258](https://github.com/yanqian/tiny-agent/actions/runs/47302116258) completed successfully. Tags v0.1.0, v0.2.0 and v0.3.0 remain unchanged. Publication does not resolve the documented open research and validation items.
