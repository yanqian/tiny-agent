# Workshop 09 — Subagents & Delegation

Companion to [Part 9](../articles/09-subagents-delegation.md). Delegate a read-only investigation, then run two independent tasks concurrently. Use synthetic information only.

## 1. Setup

Go 1.26.1 or newer. Part 9 is on the development branch and has not yet been released. Review or save local changes before switching branches.

```bash
git fetch origin part-9-subagents-delegation
git switch part-9-subagents-delegation
git pull --ff-only origin part-9-subagents-delegation
go test ./...
go test -race ./...
go vet ./...
```

For a new clone, use `git switch --track origin/part-9-subagents-delegation` if the local branch does not exist.

Set OPENAI_API_KEY and OPENAI_MODEL in your environment, as in [Workshop 01](01-agent-loop.md). The two live exercises may incur charges. The tests in section 4 require no API key. Only delegation is enabled in these live runs; no Session or Checkpoint files are created.

## 2. Delegate one investigation

```bash
go run ./cmd/tiny-agent \
  -delegate -tool-calls single -steps 8 -debug \
  "Delegate the investigation of demo-42 to a subagent. Use its findings to produce the final incident report."
```

Look for:

- One `delegate_task` call and a nested `subagent:` trace.
- The child reads `demo-42` and `checkout_errors`, then returns its answer.
- The parent receives a single observation with `answer` and `evidence`, including the original tool arguments and observations.
- The final report states 120 failed requests in five minutes, without assuming the number of unique affected users.

In the recorded retest, the child used three model calls and the parent used two. At the child return, the counter reported four calls consumed and four remaining; the final parent call left three remaining. The parent performed no redundant lookup.

The first trial, before structured evidence was introduced, made an additional unsuccessful lookup of "Checkout errors". The corrected retest is the recommended exercise; there is no need to reproduce the older failure.

## 3. Run two independent tasks in parallel

```bash
go run ./cmd/tiny-agent \
  -delegate -tool-calls single -steps 8 -debug \
  "Use delegate_tasks exactly once for two independent tasks:
  (1) Read incident demo-42 using read_incident and
  summarize only the incident record.
  (2) Read checkout_errors using read_metric and
  explain what it measures.
  Combine their findings into one report without
  repeating successful lookups."
```

The metric name is included so the second task does not depend on the first. Look for two indexed child traces and a single batch observation. Output order follows the input tasks, not completion order.

Recorded example (selected lines):

```text
delegate batch: start children=2 parent_model_calls=1 child_max_model_calls=3
subagent[2]: start
subagent[1]: start
subagent[2]: step 1: model
subagent[1]: step 1: model
...
delegate batch: finish parent_model_calls=5 remaining=3
step 2: model
step 2: tool calls=0
```

Each child received a maximum of three calls but used two. The final parent call brings the total to six, leaving two. Both results contain their own task, model_calls and answer/evidence envelope. The final report preserves the exact metric identifier and the unknown user count.

The traces show overlap, but do not compare elapsed time. The two exercises used eleven model calls in the recorded successful runs; actual model behavior may vary. Record deviations rather than paying to rerun until the model follows the ideal sequence. If you only want to try concurrency, run section 3 alone.

## 4. Deterministic checks (no API calls)

From the repository root:

```bash
go test -v ./internal/tool -run 'TestDelegateTask'
go test -v ./internal/agent -run 'TestDelegate'
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
```

These tests use scripted models. In the batch overlap test, one child cannot return its initial model response until the other child finishes. This verifies concurrent execution without relying on sleep timing.

They also check exact evidence, independent History, current permission, budget exhaustion, sibling success when a child fails, input ordering, cancellation and rejection of a pending delegation during Resume. No additional live failure or timing trial is required.

See the [research notes](../docs/research/09-subagents-delegation.md) and [specification](../docs/specs/009-subagents-delegation.md) for the accepted constraints and observed results.
