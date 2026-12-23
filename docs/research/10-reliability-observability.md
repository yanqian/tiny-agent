# Part 10 — Reliability & Observability

## 10A: Observe actual execution

Part 9's delegation experiment showed two independent child loops and six model calls, but the human-readable logs required manual counting. Part 3 also observed that a printed model-step message does not necessarily mean a request was sent. A checkpoint records a recovery boundary, not all observed operations.

The accepted design is a separate opt-in JSONL trace. Instrument the existing main and compaction model dispatch, shared tool dispatch and Run/Resume entry points. Reuse Runtime failure codes and the existing provider Usage. A child receives correlation metadata via the delegation context, not parent History. See the [decision](../decisions/010-reliability-observability.md) and [specification](../specs/010-reliability-observability.md).

### Deterministic verification

Tests prepared for start/finish correlation, usage presence/absence, failure codes in both observation formats, steering skips, compaction, accepted Resume and concurrent delegation (including child failure). The writer tests check concurrent JSONL output and sticky I/O failure. Existing execution tests remain in place. Go formatting, tests, race detector and vet are pending: the editing environment does not have a working Go toolchain. No live provider call was made for this implementation.

### Live experiment (pending)

Reuse the Part 9B experiment once rather than introduce new paid cases. Use a new output filename on every run.

```bash
mkdir -p .tiny-agent/traces

go run ./cmd/tiny-agent \
  -delegate \
  -tool-calls single \
  -steps 8 \
  -trace .tiny-agent/traces/delegation-10a.jsonl \
  "Use delegate_tasks exactly once for two independent tasks:
  (1) Read incident demo-42 using read_incident and summarize only the incident record.
  (2) Read checkout_errors using read_metric and explain what it measures.
  Combine their findings into one report without repeating successful lookups."
```

Inspect the same run without making another model call:

```bash
TRACE=.tiny-agent/traces/delegation-10a.jsonl

jq -r '[.event, .run_id, (.parent_run_id // "-"), (.tool // .model_kind // "-"), (.outcome // "-"), (.duration_ms // "-")] | @tsv' "$TRACE"

jq -s '[.[] | select(.event == "model_finished")] | group_by(.run_id) | map({run_id: .[0].run_id, model_calls: length, usage_reported: map(select(.usage != null)) | length})' "$TRACE"

jq -s '[.[] | select(.event == "model_finished") | .usage | select(. != null)] | {reported_calls: length, input_tokens: map(.input_tokens) | add, output_tokens: map(.output_tokens) | add}' "$TRACE"

jq -s '[.[] | select(.event == "tool_finished" and .outcome != "success")]' "$TRACE"
```

Expected if the model follows the same plan as the previous experiment: two parent calls and two calls per child (six actual requests), three tool invocations (one delegation and two read-only tools), three distinct Run IDs, and the child runs linked to the same delegation operation. Provider usage may be absent; sums only cover reported calls, not necessarily total usage or price. Actual outcomes and durations remain to be recorded; no latency improvement is claimed.

## Remaining questions

10B: how can we test execution failure and recovery with deterministic fault injection, using existing checkpoints? 10C: how can we evaluate task outcomes separately from mechanical success, without unnecessarily expensive live experiments?
