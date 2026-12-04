# Part 4 — Steering & Interruptions

Status: initial 4A–4B implementation, validation pending.

- A single-run SteeringQueue accepts nonblank user messages concurrently and drains FIFO at safe points. Only Agent.Run mutates history.
- Drain before model iterations and immediately before each tool dispatch. A submission after the final check for a particular tool cannot prevent that dispatch; already running tools may finish.
- On steering during a tool batch, append skipped observations with the original call IDs for all remaining calls, then append user messages. Preserve actual results. Never execute skipped calls.
- Before returning a final answer, atomically drain pending steering or close admission. If pending, continue within the existing model-call budget. A closed queue rejects submissions; acceptance is not a guarantee of consumption on failed runs.
- Steering is distinct from cancellation. Existing context cancellation and model-call budget remain in effect.
- Initial version is full-history only. Reject bounded context with steering rather than discard active instructions or break the Part 3 grammar. Context integration, follow-up, interactive CLI and broader lifecycle semantics remain pending.
- No automatic permission enforcement, rollback or semantic filtering.

Tests: FIFO, pre-dispatch steering, mid-batch steering, final-answer supersession, closed admission and incompatible context configuration.
