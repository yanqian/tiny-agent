# Part 9 — Subagents & Delegation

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
