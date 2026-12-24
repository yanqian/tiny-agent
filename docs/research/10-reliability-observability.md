# Part 10 — Reliability & Observability

[简体中文](../zh-CN/research/10-reliability-observability.md)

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

## 10B: Reliability across persistence boundaries

The earlier unit tests already exercise checkpoint failures, replay safety, cancellation, permission rechecks and budget settlement. The remaining question is whether the same guarantees hold when the Agent, real disk checkpoint store, keyed ticket handler and structured trace are used together.

The author accepted two deterministic integration tests, with no new production mechanism. Use Go's standard testing package and temporary directories; inject a single save error through the existing checkpoint callback. All other checkpoint writes use the actual store. The model is a fixed fake response; no API calls are made.

| Test | Injected failure | Required evidence |
| --- | --- | --- |
| `TestReliabilityCheckpointFailureBeforeDispatch` | Reject the `tool_executing` save, before dispatch | One model request; no handler call or ticket file; previous `model_returned` snapshot remains loadable; trace contains no tool event and ends with `CHECKPOINT_FAILED`. |
| `TestReliabilityResumeCommittedTicketFromDisk` | Reject the `tool_returned` save, after the real keyed ticket write succeeded | One committed ticket and a recoverable `tool_executing` snapshot with its original key. A new Agent loads that snapshot, replays the same call, receives the same observation, preserves the Run/Task IDs and budget, and completes. The ticket file is byte-identical; trace records successful tool execution but failed first Run, then a completed Resume with a new operation ID. |

Run the two tests without an API key:

```bash
go test ./internal/checkpoint -run '^TestReliability' -v
go test ./...
go test -race ./...
go vet ./...
```

**Verification (2026-12-23, author-reported):** both reliability integration tests passed, and the author confirmed the local formatting, full Go tests, race detector and vet checks passed after pulling `235be4a`. The editing environment does not have a working Go toolchain, so these checks were not independently rerun there. No new live model call was required.

The two passing tests show the specified behavior at the simulated persistence boundaries: no tool dispatch after the failed pre-dispatch save, and no duplicate ticket after recovery from the saved in-flight key. In the latter case the tool finish is successful, the first Run fails with `CHECKPOINT_FAILED`, and the resumed Run completes. These are assertions on the tested paths, not estimates of a production failure rate.

The injection simulates a failed checkpoint callback, not a real filesystem outage or abrupt process/power loss. The new Agent is a fresh instance in the same test process, and the recovery input is read from disk. This does not extend the 6D/6E recovery guarantees to concurrent processes or unkeyed external operations. Trace remains observational and best effort; the first successful tool finish does not imply the Run or its checkpoint succeeded.

## 10C: Evaluate the task, not only the Run

The author chose a small retrospective evaluation using the existing 8C, 9A and 10A live records. No production code, model judge, additional live model calls or separate evaluation framework.

A completed Run establishes that the harness reached its normal completion boundary, not that the answer is correct or that the steps were useful. Evaluate the following separately, against the original task and its recorded evidence:

- **Correctness:** does the answer preserve the required facts, distinguish request counts from unique people, and acknowledge unavailable evidence? Does a requested artifact contain reusable instructions rather than the old example value?
- **Instruction following:** did the agent perform the requested action, use the relevant procedure or delegation, and respect any explicit output or behavioral constraints? An exact marker is a deterministic string check when required, not a universal measure of answer quality.
- **Efficiency:** count actual model and tool calls, note failed or unnecessary calls, and report observed tokens and wall time if available. Extra necessary work is not a failure; fewer calls alone do not imply a better answer.

Use manual review for the semantic judgments and existing logs/Trace for observable behavior. In the table, **Pass** means the case met its stated criteria, **Partial** means the central task succeeded with a material acceptance or execution deviation, and **Fail** would mean a required task outcome was missing or incorrect. Missing evidence is unknown, not a pass. These are retrospective case judgments, not a statistically validated benchmark or an aggregate score.

### Offline evaluation report (2026-12-23)

| Case and source | Correctness | Instruction following / deviations | Execution and verdict |
| --- | --- | --- | --- |
| [8C: learn metric-evidence-review](08-skills-learning.md#observed-8c-live-results-2026-12-22) | Correct request count and unknown users; persisted method does not memorize 120 | Save succeeded and reusable marker guidance present. Final answer added a period to the marker. | 3 model / 2 tool calls, both tools succeeded. **Pass** for requested creation; final-answer marker deviation noted. |
| [8C: transfer to payment claim](08-skills-learning.md#transfer-to-a-new-task) | Correctly rejects the inference from 80 failed requests to 80 unique customers | Loaded the learned procedure in a fresh process; marker appeared as a bullet with trailing period. A metric lookup failed and was acknowledged; the supplied claim could be reviewed without it. | 3 model / 2 tool calls, 1 failed lookup. **Partial**; cross-task reuse succeeded with execution and formatting deviations. |
| [9A: original delegation](09-subagents-delegation.md#observed-live-result-2026-12-22) | Report used the child findings: 120 failed requests, five minutes, unknown affected users. No fabricated unique-user count. | Requested delegation succeeded. The child answer rendered the metric name imprecisely, and the parent made an unnecessary `read_metric("Checkout errors")` call. The no-repeat acceptance criterion concerns execution quality, not an enforced user permission. | 6 model / 4 tool calls (including delegation), 1 failed lookup. **Partial**. |
| [9A: retest with structured evidence](09-subagents-delegation.md#live-retest--passed-2026-12-22) | Report preserves the exact metric, request count, interval and unknown affected users | Same original prompt; child returns explicit arguments and observations, parent uses them without extra lookup. | 5 model / 3 tool calls, no failed lookup. **Pass** for this case. |
| [10A: independent batched delegation](#live-experiment-2026-12-23-passed) | Report correctly distinguishes the 120 failed requests in five minutes from unknown unique users | Exactly one requested batch delegation; one incident and one metric read in the children; no repeat parent query. | 6 model / 3 tool calls, all successful; 2,235 input + 297 output tokens; 10,440 ms root wall time. **Pass**. |

The 8C creation verdict preserves the earlier functional pass: the user requested the method include the marker, and the skill's procedure did include it. The final-answer punctuation is a recorded deviation, not an additional retrospective requirement for passing creation. The 9A original report is substantially correct: the extra lookup is an execution-quality deviation, not a fabricated result. Do not infer an explicit unique-user caveat in the original parent report merely because it was present in the child answer. Keep both partial-success traces rather than deleting them after the retest.

Historical tool counts include the delegation call along with child tool invocations. The older 8C and 9A logs do not establish provider token counts or whole-run latency; those metrics remain unknown. In 10A count model finishes across all Run IDs, not summed parent/child task-budget counters.

### Reproduce the objective metrics without a model call

Use the archived anonymized 10A events:

```bash
jq -s '{
  runs: ([.[] | select(.event == "run_finished")] | length),
  model_calls: ([.[] | select(.event == "model_finished")] | length),
  tool_calls: ([.[] | select(.event == "tool_finished")] | length),
  failed_tools: ([.[] | select(.event == "tool_finished" and .outcome != "success")] | length),
  reported_model_usage: ([.[] | select(.event == "model_finished" and .usage != null)] | length),
  input_tokens: ([.[] | select(.event == "model_finished" and .usage != null) | .usage.input_tokens] | add),
  output_tokens: ([.[] | select(.event == "model_finished" and .usage != null) | .usage.output_tokens] | add),
  root_ms: ([.[] | select(.event == "run_finished" and .parent_run_id == null) | .duration_ms] | first)
}' docs/research/examples/part-10/delegation-10a.jsonl
```

Verified offline: 3 runs, 6 model calls, 3 tool calls, 0 failed tools, 6 reported usages, 2,235 input tokens, 297 output tokens, 10,440 ms root duration. Independent parsing also confirmed 24 events and 12 paired operation IDs. The archive is metadata only; correctness and instructions must still be checked against the recorded task and answer. For a partial/incomplete trace, these are observed counts, not proof of complete execution or total billed usage.

### Conclusions and limits

- 8C demonstrates reusable user-directed procedure creation and transfer, but not strict formatting, autonomous learning or improved efficiency.
- 9A supplies a concrete before/after comparison: one fewer model call (6 → 5) and one fewer extra failed lookup (1 → 0) on the recorded same-prompt retest. The structured evidence and guidance changed together, with one trial per version and nondeterministic model output; the observation cannot establish causation or general improvement.
- 10A shows an inspectable successful batched trace and actual observed usage. It is a different task setup from the single-delegation 9A comparison, not a controlled performance benchmark. Do not sum overlapping child durations or infer latency superiority.

No extra paid trials or new implementation are needed to close this chapter's evaluation demonstration. Larger representative datasets, repeated controlled comparisons, calibrated automated judges and production monitoring are potential future work, not requirements of Tiny Agent's current prototype.

## Article and workshop

[Part 10 article](../../articles/10-reliability-observability.md) and [Workshop 10](../../workshops/10-reliability-observability.md) were reviewed and accepted by the author. The main workshop reuses the archived trace and deterministic tests; a new live run is optional. No additional provider call was made in preparing these documents.

## Publication and verification (2026-12-23)

- The author reviewed the article and approved the final wording and diagrams. The workshop's archived Trace queries were checked offline; no additional live API experiment was required.
- Author-local final regression on `fc6d9b2`: `go fmt ./...`, `go test ./...`, `go test -race ./...`, `go vet ./...`, and `gofmt -l` passed; `git status --short` was empty. These are author-reported local results.
- [PR #10](https://github.com/yanqian/tiny-agent/pull/10) [CI](https://github.com/yanqian/tiny-agent/actions/runs/51345713061) passed (formatting, tests, vet). The PR was merged into main as `d638613faf91929fa74748c341b2e59279b9358f`; [main CI](https://github.com/yanqian/tiny-agent/actions/runs/51345961737) also passed.
- The author pushed the annotated tag `v0.10.0`; the remote tag was verified to resolve to the merge commit. [v0.10.0](https://github.com/yanqian/tiny-agent/tree/v0.10.0) preserves the validated implementation.

This completes the original ten-part series. The research backlog retains open questions; completion does not imply production readiness or general agent-quality guarantees.
