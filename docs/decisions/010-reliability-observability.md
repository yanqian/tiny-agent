# 010 — Observe execution at the existing boundaries

[简体中文](../zh-CN/decisions/010-reliability-observability.md)

Status: 10A–10C decisions accepted; 10A live Trace and 10B local integration tests passed as reported by the author; 10C historical evaluation recorded. Article review completed; final author-local regression and PR/main CI passed. Released as v0.10.0.

**Question:** How can we understand what actually happened in a run, including compacted model calls, failed tools and concurrent child runs?

**Alternatives:** extend the human-readable debug log; persist execution events alongside checkpoints; write an independent structured trace.

**Decision:** opt-in JSONL metadata written at the existing model and Runtime boundaries. Include observed start/finish events, duration, outcome, provider usage when reported and direct Runtime failure codes. Link children to the parent delegation invocation. Keep checkpoints, original History and debug logging unchanged.

**Consequences:** traces can be grouped and counted without parsing model-facing observations or replaying a run. The trace does not contain the full request/response or prove the external operation's outcome. A failed write does not stop the run; a missing finish may indicate interruption or lost trace data. No tracing service, pricing table, new framework or additional model call.

## 10B — Test the persistence boundaries without new production mechanisms

**Decision:** inject checkpoint callback failures before dispatch and after a successful keyed ticket write, using a fake model and the existing on-disk stores with Trace. Resume through a fresh Agent instance. This tests the existing guarantees without introducing a recovery manager or paying for new model calls. The tests do not model power loss or concurrent recovery.

## 10C — Evaluate recorded tasks before introducing a framework

**Decision:** manually assess correctness and instruction following against existing cases; count observed calls, errors, tokens and latency where evidence exists. Keep negative results and missing metrics visible. No model judge, statistical performance claim, or new live experiment is needed for this chapter. See [research evidence](../research/10-reliability-observability.md).
