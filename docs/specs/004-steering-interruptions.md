# Part 4 — Steering & Interruptions

Status: 4A–4B and context integration author-reported local tests and race detector passed; follow-up implementation validation pending.

- A single-run SteeringQueue accepts nonblank user messages concurrently and drains FIFO at safe points. Only Agent.Run mutates history.
- Drain before model iterations and immediately before each tool dispatch. A submission after the final check for a particular tool cannot prevent that dispatch; already running tools may finish.
- On steering during a tool batch, append skipped observations with the original call IDs for all remaining calls, then append user messages. Preserve actual results. Never execute skipped calls.
- At a candidate final answer, atomically prioritize pending steering, otherwise dequeue one follow-up, otherwise close both admissions. Steering continues within the current task budget; follow-up starts a new task. Closed queues reject submissions; acceptance is not a guarantee of consumption on failed runs.
- Steering is distinct from cancellation. Existing context cancellation and model-call budget remain in effect.
- Context selection pins the system message and all user messages verbatim, in original relative order. Complete tool groups remain indivisible. Tool-free superseded assistant answers are allowed at group boundaries. Both sliding window and compaction retain user instructions. Compaction receives all user instructions as separate context and only summarizes older non-user evidence; its offset remains an original-history boundary. Return a budget error if mandatory input cannot fit. Recheck steering before main inference after context construction. Interactive CLI and broader lifecycle semantics remain pending.
- No automatic permission enforcement, rollback or semantic filtering.

Tests: FIFO, pre-dispatch steering, mid-batch steering, final-answer supersession, closed admission, bounded steering, pinned user messages, compaction state reuse and budget errors.

## Follow-up

- Separate FollowUpQueue accepts nonblank messages in FIFO order. The inner loop never consumes it. Outer loop starts each next task by appending a user message after the previous assistant answer.
- Preserve original history, system prompt, runtime and compaction state across tasks. Reset model-call budget per task; use the same caller context and total deadline. No persistent session or independent per-task cancellation.
- At successful task completion, acquire steering then follow-up locks, consume steering first, then one follow-up if available, or close both admissions before returning. A steering message accepted after a task transition applies to the new task. A failure ends the run and closes both queues; accepted pending work may remain unprocessed.
- Run retains its existing string/error interface and returns only the last completed answer on successful run termination. Earlier answers remain in history, subject to context selection; no intermediate-result API yet.
- No total task-count cap or queue bound in this learning implementation; caller must supply a deadline for bounded run duration. No idle wait for future submissions.
