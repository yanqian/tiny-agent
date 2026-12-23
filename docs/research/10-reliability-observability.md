# Part 10 — Reliability & Observability

## 10A: Observe actual execution

Part 9's delegation experiment showed two independent child loops and six model calls, but the human-readable logs required manual counting. Part 3 also observed that a printed model-step message does not necessarily mean a request was sent. A checkpoint records a recovery boundary, not all observed operations.

The accepted design is a separate opt-in JSONL trace. Instrument the existing main and compaction model dispatch, shared tool dispatch and Run/Resume entry points. Reuse Runtime failure codes and the existing provider Usage. A child receives correlation metadata via the delegation context, not parent History. See the [decision](../decisions/010-reliability-observability.md) and [specification](../specs/010-reliability-observability.md).

### Deterministic verification

Tests prepared for start/finish correlation, usage presence/absence, failure codes in both observation formats, steering skips, compaction, accepted Resume and concurrent delegation (including child failure). The writer tests check concurrent JSONL output and sticky I/O failure. Existing execution tests remain in place. The author confirmed local formatting, Go tests, race detector and vet passed on 2026-12-23. The editing environment could not run the Go toolchain independently.

### Live experiment (2026-12-23, passed)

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

Expected if the model follows the same plan as the previous experiment: two parent calls and two calls per child (six actual requests), three tool invocations (one delegation and two read-only tools), three distinct Run IDs, and the child runs linked to the same delegation operation. Provider usage may be absent; sums only cover reported calls, not necessarily total usage or price. Observed in the author's run on the 10A implementation (`d7f0426`), using `gpt-4o-mini-2024-07-18`:

| Scope | Model calls | Input tokens | Output tokens | Run duration |
| --- | ---: | ---: | ---: | ---: |
| Parent (own requests only) | 2 | 1,268 | 170 | 10,440 ms (includes children) |
| Child: incident | 2 | 487 | 48 | 3,965 ms |
| Child: metric | 2 | 480 | 79 | 4,142 ms |
| Total requests | 6 | 2,235 | 297 | 10,440 ms wall time |

- Three run start/finish pairs, six model pairs, three tool pairs: all 24 events accounted for by 12 distinct operation IDs. All operations succeeded and all runs completed. Both children link to the same parent Run ID, Tool Call ID and delegation operation ID. Only the two expected read-only lookups were executed.
- The parent delegated for 4,143 ms, close to the longer child run rather than the sum of the child durations. Parent main calls took 2,916 and 3,380 ms. The child lifetimes overlapped. No single-agent latency comparison was performed, so this is evidence of concurrency, not of an overall speedup.
- Usage was reported for all six model calls (2,532 total input + output tokens, zero cached tokens reported). Parent task budget accounting ended at 6/8, inclusive of the children's four calls; summing task counters across runs would double-count them.
- One adjacent event pair was out of timestamp order because concurrent emitters capture time before the serialized write. Use operation IDs to pair invocations and timestamps to reconstruct temporal relationships; file order alone is insufficient.
- The final report preserved the distinction between failed requests and unique affected users. These observations validate this execution path, not arbitrary model outputs, crash-safe logging or external side-effect recovery.

[Archived trace](examples/part-10/delegation-10a.jsonl): all 24 events reconstructed from the author's pasted `jq .` output. Run, operation and tool-call identifiers are consistently replaced with descriptive local aliases; all other values and original event order are preserved. This is metadata-only evidence, not a replayable conversation. No additional provider calls were made.

## Remaining questions

10B: how can we test execution failure and recovery with deterministic fault injection, using existing checkpoints? 10C: how can we evaluate task outcomes separately from mechanical success, without unnecessarily expensive live experiments?
