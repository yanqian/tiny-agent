# 010 — Observe execution at the existing boundaries

Status: 10A design accepted by the author; implementation prepared, verification pending.

**Question:** How can we understand what actually happened in a run, including compacted model calls, failed tools and concurrent child runs?

**Alternatives:** extend the human-readable debug log; persist execution events alongside checkpoints; write an independent structured trace.

**Decision:** opt-in JSONL metadata written at the existing model and Runtime boundaries. Include observed start/finish events, duration, outcome, provider usage when reported and direct Runtime failure codes. Link children to the parent delegation invocation. Keep checkpoints, original History and debug logging unchanged.

**Consequences:** traces can be grouped and counted without parsing model-facing observations or replaying a run. The trace does not contain the full request/response or prove the external operation's outcome. A failed write does not stop the run; a missing finish may indicate interruption or lost trace data. No tracing service, pricing table, new framework or additional model call.
