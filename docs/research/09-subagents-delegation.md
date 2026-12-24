# Part 9 — Subagents & Delegation

[简体中文](../zh-CN/research/09-subagents-delegation.md)

## Question

Single Agent Loop can already coordinate multiple tools. A subagent adds an independent history and execution boundary for a delegated subtask; concurrency is a separate concern. This does not inherently reduce total calls, latency or errors.

## Confirmed starting design (2026-12-22)

The author chose model-directed synchronous delegation through an ordinary tool instead of predefined specialist roles or an Agent Manager. The parent supplies a self-contained natural-language task, including necessary context, not a slice of parent History. Use the existing RunWithState to execute a fresh child Run and return only the final answer as a tool observation. Restrict the child to registered read-only incident/metric tools and current permission. No recursive delegation, child session, checkpoint, memory or skill injection, approval grants or interactive queues. Child budget comes from the parent task: charge actual calls (including failure/compaction), reserving a parent model call. Cancel through the same context and return ordinary child failures as tool observations. Defer parallel execution and recovery of pending delegation.

## Planned live experiment

Opt-in `-delegate`; the demo policy allows delegation only with the flag. Other policies retain their existing permissions. Use fresh history and synthetic data:

```bash
go run ./cmd/tiny-agent -delegate -tool-calls single -steps 8 -debug \
  "Delegate the investigation of demo-42 to a subagent. Use its findings to produce the final incident report."
```

Expected illustrative path: parent model -> delegate_task -> child model -> read_incident -> child model -> read_metric -> child final answer -> parent final answer. Check the prefix `subagent:` in nested debug output and the `delegate: start` / `delegate: finish` counters. A child with three calls would consume three of the eight total calls; the parent would use two and finish with three remaining. The parent history records the delegation and its final observation, not the nested tool exchanges. Compared with the historical ordinary investigation (three calls, six non-system messages), the illustrative delegated path uses five calls and four parent non-system messages. Actual model behavior may differ. No claim about performance or improved judgment follows from this isolated trial. One paid trial is enough for the functional demonstration; do not repeat solely to match the ideal path.

## Deterministic validation plan

Scripted models exercise fresh history, disabled delegation, tool filtering and no recursion, current policy, actual budget settlement with failures, strict task arguments, cancellation, parent checkpoint accounting and refusal to resume a pending delegation. Run:

```bash
go fmt ./...
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
```

Implementation and tests prepared; the workspace's executable named `go` rejects the fmt/test/vet commands and `gofmt` is unavailable. At implementation time, Go checks, CI and the live experiment were pending; subsequent author-run evidence is recorded below. No paid model calls were made in the implementation workspace.

## Observed live result (2026-12-22)

The author ran the planned command on `part-9-subagents-delegation` and supplied the terminal transcript. The model used `delegate_task` once with a self-contained task: "Investigate the incident with ID demo-42, collecting details such as impact, affected user count, and any related metrics."

```text
Parent step 1: delegate_task
delegate: start parent_model_calls=1 child_max_model_calls=4
  Child step 1: read_incident("demo-42")
  Child: affected users unknown; related metric checkout_errors
  Child step 2: read_metric("checkout_errors")
  Child: 120 failed requests in 5 minutes; not unique users
  Child step 3: final answer
delegate: finish status=completed child_model_calls=3 parent_model_calls=4 remaining=4
Parent step 2: read_metric("Checkout errors")
  METRIC_NOT_FOUND
Parent step 3: final answer
```

The child answer conveyed the incident impact, unknown affected-user count, 120 failed checkout requests over five minutes and the distinction between requests and unique users. It rendered the exact metric identifier `checkout_errors` as the human-readable "Checkout errors". The parent then attempted an additional lookup with that human-readable name, received the structured `METRIC_NOT_FOUND` error, and still returned a correct report using the child findings.

| Metric | Historical single-agent example | Planned delegation | Observed delegation |
| --- | ---: | ---: | ---: |
| Parent model calls | 3 | 2 | 3 |
| Child model calls | 0 | 3 | 3 |
| Total model calls | 3 | 5 | 6 |
| Parent non-system messages | 6 | 4 | 6 (inferred from trace) |
| Remaining calls with budget 8 | 5 | 3 | 2 (inferred from trace) |

The settlement log directly establishes that the child consumed three calls from the parent's budget: four spent and four remaining at child return. The final two parent calls are visible in the trace. No session or checkpoint file was saved in this trial; history sizes are derived from the observed message sequence, not direct file inspection. The scripted tests cover isolation and persisted accounting separately.

Functional delegation, child execution, budget settlement and result handling succeeded, with an extra unsuccessful lookup and loss of the exact identifier across the natural-language result boundary. The evidence does not establish why the parent chose to query again, whether delegation improves reasoning, or whether it saves tokens or latency. Retain the deviation and do not repeat the paid experiment to force the planned path.

The author confirmed that `go fmt ./...`, `go test ./...`, `go test -race ./...` and `go vet ./...` passed locally after the experiment. This is author-reported verification; no full check transcript, local formatting diff, independent Go run or PR CI was supplied. The implementation workspace made no paid calls.

Next research question: whether bounded concurrent delegation provides value for independent tasks. No parallel implementation or additional paid experiment has been approved yet.

## 9A follow-up — preserve exact evidence (2026-12-22)

The author reviewed the live trace and classified the original case as a partial pass, not a complete end-to-end delegation success: the child performed the investigation and settled its budget, but the parent unnecessarily repeated a lookup and used an imprecise identifier.

Two options were discussed: rely solely on tool guidance, or supplement the natural-language answer with original evidence. The author approved the second option with concise contract guidance. After a successful child run, the harness builds one JSON observation containing `answer` (child final answer) and `evidence` (observed child tool names, exact raw argument strings, and corresponding observations, including failed calls). Use the existing interaction-group validator and correlate per batch by call ID. Preserve raw argument text even for a malformed request. Do not forward system/user messages, intermediate assistant text or the entire child history. No extra model call, no model-generated evidence, no changes to permissions, child budget or replay behavior.

The tool description now encourages using successful returned evidence, preserving precise identifiers, and repeating lookups only to resolve missing or conflicting information. This is model guidance, not an enforcement rule. Evidence is tool output, not independent verification or authority. The returned observation can be larger than an answer alone, uses the existing context-budget checks and may persist in the parent Session or Checkpoint.

Test changes cover exact evidence despite the child's natural-language answer, failed observations, reused correlation IDs in different batches, preserving malformed argument text, absent tool evidence and not forwarding intermediate child text. The implementation workspace again attempted go fmt, tests, race tests and vet but the Go executable is not a compiler; gofmt is absent. Updated code checks and the targeted live retest are pending.

Retest the **same** original command once after local Go checks. Acceptance: child performs the intended incident and metric lookups; the parent receives exact `checkout_errors` and original observations; it completes the report using sufficient existing evidence without the redundant lookup; budget settlement agrees with actual calls. Five total calls is the illustrative path; do not force the sequence by forbidding arbitrary parent read calls or altering the user prompt.

The author favored an explicit batch tool (`delegate_tasks(tasks)`) for future parallel delegation, but parallel implementation is deferred until this synchronous result boundary has been retested.

### Live retest — passed (2026-12-22)

The author reran the same original command on the development branch after the structured result change (`fff8d28`). The supplied debug trace shows one parent `delegate_task`, followed by child `read_incident("demo-42")` and `read_metric("checkout_errors")`, and the child's final answer. Both original argument strings and both observations were present in the returned JSON envelope. The parent completed on its next model call without another tool call. Its report preserved the exact metric name, 120 failed requests in five minutes, and the unknown affected-user count.

| Metric | Original trace | Retest |
| --- | ---: | ---: |
| Parent model calls | 3 | 2 |
| Child model calls | 3 | 3 |
| Total model calls | 6 | 5 |
| Redundant parent lookups | 1 | 0 |
| Remaining model calls (budget 8) | 2 | 3 |

At child return, the trace directly reports `child_model_calls=3 parent_model_calls=4 remaining=4`; after the final parent model call, five used and three remaining are derived from the trace. The retest meets the stated acceptance criteria for this case. The child answer also happened to retain the precise identifier this time, so the trace alone cannot isolate the causal effect of structured evidence versus the revised guidance or model variability. It does not establish a universal reduction in calls, cost, or latency.

The original partial pass remains recorded. No new format/test/race/vet transcript or CI result was provided for the corrected revision; these checks remain unconfirmed. Proceed to discuss bounded batch delegation, not automatic concurrent dispatch of all tools.

## 9B — Bounded concurrent batch delegation (2026-12-22)

The author chose explicit `delegate_tasks(tasks)`, rather than making all model tool-call batches concurrent. A batch contains two to four independent self-contained tasks. The existing `-delegate` flag enables both single and batch delegation under the demo policy. Restrictive policies do not gain new grants. Reuse the single-delegation child construction and answer/evidence extraction. Each child has separate History, RunState, Runtime, grants and compaction state, and the same current read-only capability boundary. No recursion or inherited parent state.

For N tasks, reserve one parent call and assign every child `min(4, (MaxModelCalls - ModelCalls - 1) / N)` using integer division. Reject before dispatch if this is nonpositive; unused remainder and unused child allocations remain available after the batch. Start one goroutine per task, write its result to its own indexed slot, wait for all children with a WaitGroup, then add their actual calls (including failure/compaction) to parent usage. The parent state is not accessed concurrently. No dynamic redistribution. Child outputs are ordered by input rather than completion. A successful item contains task, model_calls and result (the existing answer/evidence envelope); a failed item contains task, model_calls and error. A failed run does not include partially completed evidence. No automatic retries or sibling cancellation on an ordinary child failure. Parent cancellation/deadline propagates to every child, waits for their exit, settles all usage and terminates the parent as before. The batch remains one ordinary tool observation/checkpoint boundary and is not replay-safe.

The CLI's immutable policy, demo read handlers and HTTP model can be used concurrently; serialize the shared tokenizer's codec calls and per-batch trace callbacks. Custom model implementations, read-only registered handlers and context estimators must support concurrent use. No generic parallel tool runtime, background tasks, scheduler, persistent agents or new dependencies.

Deterministic tests cover overlapping child execution using a channel rendezvous (second child finishes before the first can return its initial response), input-ordered results with exact evidence, insufficient budget, child budget exhaustion and provider failure without discarding a successful sibling, independent accounting/checkpoint settlement, disabled/denied delegation, strict argument validation, cancellation and refusal to resume an in-flight batch. The local implementation workspace attempted go fmt, go test, go test -race, go vet, and gofmt -l; the executable called go is not a compiler and gofmt is unavailable. These tests have not run successfully here. No paid model call was made.

### One optional live batch trial

```bash
go run ./cmd/tiny-agent -delegate -tool-calls single -steps 8 -debug \
  "Use delegate_tasks exactly once for two independent tasks: (1) Read incident demo-42 using read_incident and summarize only the incident record. (2) Read checkout_errors using read_metric and explain what it measures. Combine their findings into one report without repeating successful lookups."
```

Illustrative path: parent one call, two children with two calls each (their respective read plus final answer), parent one final call. Six total calls and two remaining. At batch start, the allocation is three calls to each child; settlement should report five used and three remaining before the parent's final call. Look for indexed child traces, both exact evidence entries, the final report preserving the unknown affected-user count, and no unnecessary parent lookup. The metric name is provided explicitly so the tasks do not depend on one another. Interleaved logs illustrate concurrency but do not establish latency improvement; the rendezvous test is the deterministic overlap check. A single live run is sufficient for this functional demonstration; no comparative paid timing experiment is required.

### Observed live batch result (2026-12-22)

The author provided the debug trace for the planned two-task experiment on the development branch after implementation (`fb96172`). The parent proposed one `delegate_tasks` call with the two requested independent tasks. Selected observed trace lines (omitting correlation IDs, raw arguments and observations here):

```text
delegate batch: start children=2 parent_model_calls=1 child_max_model_calls=3
subagent[2]: start
subagent[1]: start
subagent[2]: step 1: model
subagent[1]: step 1: model
subagent[1]: step 1: tool calls=1
subagent[1]: tool: read_incident
subagent[1]: step 2: model
subagent[2]: step 1: tool calls=1
subagent[2]: tool: read_metric
subagent[2]: step 2: model
subagent[1]: step 2: tool calls=0
subagent[2]: step 2: tool calls=0
delegate batch: finish parent_model_calls=5 remaining=3
step 2: model
step 2: tool calls=0
```

Both children reported completed with two model calls each. Their execution intervals overlap in this trace; the second child starts first, and the first child starts before the second child completes. The returned observation is one JSON array, in input order, with task, model_calls=2, and the answer/evidence envelope for each task. The first evidence item is `read_incident` with exact arguments `{"id":"demo-42"}`; the second is `read_metric` with exact arguments `{"name":"checkout_errors"}`. Both original observations are included. The parent concludes on its next call, without additional tools. The final report explicitly retains the unknown unique affected-user count and 120 failed requests in five minutes.

| Metric | Expected | Observed |
| --- | ---: | ---: |
| Parent model calls (own loop) | 2 | 2 |
| Child 1 model calls | 2 | 2 |
| Child 2 model calls | 2 | 2 |
| Total charged model calls | 6 | 6 |
| Remaining budget (8) | 2 | 2 |
| Parent repeated lookups | 0 | 0 |

The batch settlement directly reports five total charged model calls and three remaining before the final parent model call. Final usage of six and remaining budget of two are derived from that settlement and the final visible model call; the log does not separately print the final counter. The functional live case passed, validating overlapping execution, static allocation, actual settlement and aggregated evidence for this independent pair. It does not establish latency/cost superiority, general reliability or a live partially failed batch. Deterministic test cases were prepared for failure, permission and cancellation boundaries; corrected-revision Go formatting, tests, race tests, vet and CI are not yet confirmed by this transcript. No further paid trial is needed for this functional demonstration.

### Author-local verification

After the live batch run, the author confirmed that the requested local Go checks passed (go test, go test -race and go vet). This is author-reported verification of the latest delegated-execution revision; no individual command transcript, formatting listing or PR CI result was supplied. The workspace did not independently rerun Go or make paid API calls. The two delegation modes and the corrected evidence boundary are now live-validated for the recorded cases. Keep the original partial pass and defer dynamic budget scheduling, asynchronous or recursive delegation, long-lived subagents and performance comparisons. Article and Workshop are prepared for review on the development branch; release and CI remain pending.

## Publication and verification (2026-12-23)

- [PR #9](https://github.com/yanqian/tiny-agent/pull/9) merged into main at `3f08061e426836ebd5ea62665e92516bc9f0bde7` after article review.
- [PR CI](https://github.com/yanqian/tiny-agent/actions/runs/51270107759) and [main CI](https://github.com/yanqian/tiny-agent/actions/runs/51270313255) passed formatting, Go tests and vet. The race test remains author-reported local validation, not a CI step.
- The author created and pushed the annotated [v0.9.0 tag](https://github.com/yanqian/tiny-agent/tree/v0.9.0); its target was verified against the merge commit on 2026-12-23. Post-release documentation changes are on main without moving the tag.
- No additional paid model experiments were required. The initial failed parent lookup is preserved alongside the successful evidence-handoff retest and batch trial. Dynamic scheduling, asynchronous or recursive delegation, automatic retries and performance comparisons remain out of scope.
