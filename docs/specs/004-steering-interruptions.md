# Part 4 — Steering & Interruptions

Status: 4A–4B author-reported local tests and race detector passed; context integration implemented, validation pending.

- A single-run SteeringQueue accepts nonblank user messages concurrently and drains FIFO at safe points. Only Agent.Run mutates history.
- Drain before model iterations and immediately before each tool dispatch. A submission after the final check for a particular tool cannot prevent that dispatch; already running tools may finish.
- On steering during a tool batch, append skipped observations with the original call IDs for all remaining calls, then append user messages. Preserve actual results. Never execute skipped calls.
- Before returning a final answer, atomically drain pending steering or close admission. If pending, continue within the existing model-call budget. A closed queue rejects submissions; acceptance is not a guarantee of consumption on failed runs.
- Steering is distinct from cancellation. Existing context cancellation and model-call budget remain in effect.
- Context selection pins the system message and all user messages verbatim, in original relative order. Complete tool groups remain indivisible. Tool-free superseded assistant answers are allowed at group boundaries. Both sliding window and compaction retain user instructions. Compaction receives all user instructions as separate context and only summarizes older non-user evidence; its offset remains an original-history boundary. Return a budget error if mandatory input cannot fit. Recheck steering before main inference after context construction. Follow-up, interactive CLI and broader lifecycle semantics remain pending.
- No automatic permission enforcement, rollback or semantic filtering.

Tests: FIFO, pre-dispatch steering, mid-batch steering, final-answer supersession, closed admission, bounded steering, pinned user messages, compaction state reuse and budget errors.
