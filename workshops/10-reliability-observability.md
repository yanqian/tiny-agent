# Workshop 10 — Reliability & Observability

[简体中文](zh-CN/10-reliability-observability.md)

Companion to [Part 10](../articles/10-reliability-observability.md). Inspect a recorded execution, test two persistence failures, and evaluate task quality. The main exercises require no API key or paid model call.

## 1. Setup

Go 1.26.1 or newer, plus `jq` for the offline Trace exercises. Use the released v0.10.0 tag for this workshop. Review or save local changes before switching versions.

```bash
git fetch origin --tags
git switch --detach v0.10.0
```

For a fresh clone and optional API setup, see [Workshop 01](01-agent-loop.md).

## 2. Inspect a real Trace (offline)

Use the [archived JSONL file](../docs/research/examples/part-10/delegation-10a.jsonl). This preserves the events and values of the author's 10A run, with consistent aliases replacing original correlation IDs.

```bash
TRACE=docs/research/examples/part-10/delegation-10a.jsonl

jq -r '[.event, .run_id, (.parent_run_id // "-"), (.tool // .model_kind // "-"), (.outcome // "-"), (.duration_ms // "-")] | @tsv' "$TRACE"
```

Count actual model calls, including both children:

```bash
jq -s '[.[] | select(.event == "model_finished")] |
  group_by(.run_id) |
  map({run_id: .[0].run_id, calls: length})' "$TRACE"
```

Expected: two calls for each of the three Run IDs, six calls in total. Do not add the parent and child budget counters.

Measure observed usage and the parent wall time:

```bash
jq -s '[.[] | select(.event == "model_finished" and .usage != null)] |
  {reported_calls: length,
   input_tokens: (map(.usage.input_tokens) | add),
   output_tokens: (map(.usage.output_tokens) | add)}' "$TRACE"

jq -s '[.[] | select(.event == "run_finished" and .parent_run_id == null)] |
  .[0].duration_ms' "$TRACE"
```

Expected: 6 reported calls, 2,235 input tokens, 297 output tokens, and a 10,440 ms parent Run. Missing Usage in another trace does not mean zero tokens.

Check tool invocations and failures:

```bash
jq -r 'select(.event == "tool_finished") |
  [.tool, .outcome, .operation_id] | @tsv' "$TRACE"
```

Expected: one `delegate_tasks`, one `read_incident`, and one `read_metric`, all successful. Find the start event with the same operation ID. Both child runs reference the parent's delegation operation ID.

## 3. Test two checkpoint failures

```bash
go test ./internal/checkpoint -run '^TestReliability' -v
```

The two integration tests are deterministic. They use fake model responses, real local JSON stores in temporary directories and an injected checkpoint callback failure.

| Test | Expected behavior |
| --- | --- |
| `TestReliabilityCheckpointFailureBeforeDispatch` | Run fails before the ticket handler starts; last saved snapshot remains loadable; no tool-start Trace event. |
| `TestReliabilityResumeCommittedTicketFromDisk` | The ticket write succeeds but saving the tool Observation fails. A fresh Agent loads the in-flight checkpoint, reuses the original key and completes without creating another ticket. |

Both tests passed on the author's local machine. The second test is especially important: its first Trace records a successful tool invocation and a failed Run. The resumed invocation has a different operation ID, the same logical Tool Call ID and a successful Run.

These tests simulate specific callback failures, not an actual process crash, power loss or concurrent recovery.

For the full local regression:

```bash
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
```

The last command should produce no output. None of these tests requires a live model.

## 4. Evaluate a task (offline)

Open the [9A original result and retest](../docs/research/09-subagents-delegation.md#observed-live-result-2026-12-22). Ask:

- Did the report preserve the incident facts and unknown user count?
- Did the parent use the child's findings?
- Did it make unnecessary or failed lookups? How many model calls were made?

The original report was substantially correct but made an extra failed lookup (6 total model calls). The retest added structured evidence and completed without that lookup (5 calls).

Compare your judgment with the [10C evaluation report](../docs/research/10-reliability-observability.md#10c-evaluate-the-task-not-only-the-run). These are observations of specific cases rather than a statistically established improvement.

## Optional: Create your own live Trace

The main workshop is already complete. Run this only if you want to see events from a new model execution; it may incur API charges. Set `OPENAI_API_KEY` and `OPENAI_MODEL` as in Workshop 01. Use synthetic data and a new output filename each time.

```bash
mkdir -p .tiny-agent/traces

go run ./cmd/tiny-agent \
  -delegate -tool-calls single -steps 8 \
  -trace .tiny-agent/traces/my-delegation.jsonl \
  "Use delegate_tasks exactly once for two independent tasks:
  (1) Read incident demo-42 using read_incident and summarize only the incident record.
  (2) Read checkout_errors using read_metric and explain what it measures.
  Combine their findings into one report without repeating successful lookups."
```

Set `TRACE=.tiny-agent/traces/my-delegation.jsonl` and reuse section 2. The CLI refuses to overwrite an existing Trace file. Actual model behavior may differ; record the deviation rather than repeatedly paying to match the archived result.

See the [research notes](../docs/research/10-reliability-observability.md) and [specification](../docs/specs/010-reliability-observability.md) for the evidence and limits.
