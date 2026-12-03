# Workshop 02 — Advanced Experiments

Companion to [Part 2](../articles/02-tool-system.md). This workshop reproduces the four exploratory comparisons and the final release-candidate smoke test.

## 0. Setup

Use Go 1.26.1 or newer. Save any local changes before switching branches.

```bash
git fetch origin
git switch --track origin/part-02-tool-system
```

If the branch already exists locally, use git switch part-02-tool-system followed by git pull --ff-only.

Use the same secure OPENAI_API_KEY and OPENAI_MODEL setup as [Workshop 01](01-agent-loop.md). Do not share credentials. The demo uses synthetic records, and live calls may incur charges.

## 1. Verify the implementation

```bash
go fmt ./...
go test -v ./...
go vet ./...
go run ./cmd/tiny-agent -h
```

The new -tool-contract option selects baseline or documented descriptions. It must appear before the prompt. The CLI default is documented; historical comparisons explicitly select baseline or documented. The tests should verify that the variants differ only in descriptions.

## 2. Experiment A — original contract

```bash
go run ./cmd/tiny-agent -debug -tool-contract baseline -tool-result text -recovery-policy baseline -tool-calls multiple \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

Record the actual trace. Part 1 observed a same-response dependency failure, but this run may succeed instead.

## 3. Experiment B — documented contract

```bash
go run ./cmd/tiny-agent -debug -tool-contract documented -tool-result text -recovery-policy baseline -tool-calls multiple \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

Use the same model and run limits. The only intentional change is the tool descriptions. Does the model discover checkout_errors before requesting the metric? If a lookup fails, does it recover?

## 4. Repeat and record

Run each variant several times, alternating A and B to reduce ordering effects. Record the model identifier, commit and available configuration. Keep the prompts identical. One successful run is not evidence of a general reliability improvement.

Success criteria: report checkout failures, retrieve 120 failed requests in the last five minutes, and explicitly state that the affected-user count is unknown. Do not treat request count as user count.

| Variant | Trial | Model calls | Tool calls | Tool errors | Metric retrieved? | Task complete? |
| --- | --- | --- | --- | --- | --- | --- |
| A | 1 | | | | | |
| B | 1 | | | | | |
| A | 2 | | | | | |
| B | 2 | | | | | |
| A | 3 | | | | | |
| B | 3 | | | | | |

Record both failures and successes. Debug output contains raw arguments and observations; use only non-sensitive data. The project author's six observed runs are recorded in [Part 2, Section 2](../articles/02-tool-system.md#2-tool-contract--tell-the-model-how-to-use-an-api). Your results may differ.

## 5. Discussion

If improved descriptions help, what information was previously missing? If both variants fail, is it a contract issue, a model decision issue, or something the harness should enforce?

Do not change the system prompt, execution strategy or output representation during this comparison. Those are separate experiments.

## 6. Runtime refactoring — regression checks

After the contract experiment, the same registration and dispatch logic has been extracted into a concrete Runtime. No new flags or API calls are required for this exercise.

```bash
go test -v ./internal/tool -run '^TestRuntime'
go test -v ./internal/agent
go test ./...
go vet ./...
```

Inspect [runtime.go](../internal/tool/runtime.go) and [agent.go](../internal/agent/agent.go). Verify that unknown tools and invalid arguments still produce observations, cancellation terminates the run, and observation call IDs remain the responsibility of the agent. Rerun Exercise B as a smoke test if desired; model variability is not evidence of a runtime regression on its own. These checks are not a new controlled live experiment.

## 7. Structured error comparison — Phase 2C

Pull the latest development branch and run go fmt ./..., go test -v ./..., and go vet ./... before the live comparison. Record the model and commit:

```bash
printf 'Model: %s\n' "$OPENAI_MODEL"
git rev-parse HEAD
```

Keep the baseline contract fixed. It produced the wrong metric argument in the earlier trials, giving us a recovery opportunity without deliberately corrupting a tool.

```bash
for i in 1 2 3; do
  for format in text structured; do
    echo "=== Trial $i: $format ==="
    go run ./cmd/tiny-agent -debug -tool-contract baseline \
      -tool-result "$format" -recovery-policy baseline -tool-calls multiple \
      "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
  done
done
```

The text variant preserves the old observation. The structured variant adds status, tool name, original arguments and a typed error code. Successful observations are identical. No automatic retry is performed.

| Format | Trial | Failed lookup? | Correctly attributed error? | Corrected lookup? | Task complete? | Model calls |
| --- | --- | --- | --- | --- | --- | --- |
| text | 1 | | | | | |
| structured | 1 | | | | | |
| text | 2 | | | | | |
| structured | 2 | | | | | |
| text | 3 | | | | | |
| structured | 3 | | | | | |

For attribution, inspect the final answer or subsequent action: a failure for demo-42 does not imply checkout_errors is absent. For recovery, look for a subsequent read_metric call using checkout_errors that succeeds. If the initial lookup succeeds, recovery is not applicable. Keep these runs in the task-success denominator but not the recovery denominator. Record raw traces only for synthetic data. The author's eight runs are recorded in [detailed experiment narrative](../docs/research/02-tool-system-experiments.md). Neither format recovered; structured errors improved attribution in the three repeated pairs. Your results may differ.

## 8. Recovery guidance comparison — Phase 2D

Use the same model as the error experiment (gpt-4o-mini if available). Do not change the tool descriptions or error format.

```bash
git pull --ff-only
go fmt ./...
go test -v ./...
go vet ./...
printf 'Model: %s\n' "$OPENAI_MODEL"
git rev-parse HEAD
for i in 1 2 3; do
  for policy in baseline guided; do
    echo "=== Trial $i: $policy ==="
    go run ./cmd/tiny-agent -debug -tool-contract baseline \
      -tool-result structured -recovery-policy "$policy" -tool-calls multiple \
      "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
  done
done
```

| Policy | Trial | Failed lookup? | Corrected lookup? | Task complete? | Model calls | Tool calls |
| --- | --- | --- | --- | --- | --- | --- |
| baseline | 1 | | | | | |
| guided | 1 | | | | | |
| baseline | 2 | | | | | |
| guided | 2 | | | | | |
| baseline | 3 | | | | | |
| guided | 3 | | | | | |

A successful corrected lookup after a failed lookup counts as recovery. If the first lookup succeeds, report prevention separately and mark recovery N/A. If the model terminates after an error, inspect whether it accurately identifies the failed request. Task completion uses the same criteria as the contract comparison. Scripted tests establish configuration and loop behavior, not live model compliance. The author's six observed runs are recorded in [detailed experiment narrative](../docs/research/02-tool-system-experiments.md). Baseline completed one task without error; neither policy recovered from a failed lookup. Your results may differ.

## 9. Single vs multiple tool calls — Phase 2E

Use the same model as before. Run formatting, tests and vet, then record the model and revision. The multiple mode omits the provider option; single sends parallel_tool_calls=false. Both execute handlers sequentially.

```bash
git pull --ff-only
go fmt ./...
go test -v ./...
go vet ./...
printf 'Model: %s\n' "$OPENAI_MODEL"
git rev-parse HEAD
for workload in dependent independent; do
  if [ "$workload" = dependent ]; then
    prompt="Investigate demo-42. Report the impact and unknowns. Look up its related metric."
  else
    prompt="Independently retrieve incident demo-42 and metric checkout_errors. Report both results and distinguish request count from affected-user count."
  fi
  for i in 1 2 3; do
    for mode in multiple single; do
      echo "=== $workload / Trial $i: $mode ==="
      go run ./cmd/tiny-agent -debug -tool-contract baseline \
        -tool-result structured -recovery-policy baseline \
        -tool-calls "$mode" "$prompt"
    done
  done
done
```

This runs twelve live tasks and may incur API charges. Compare within each workload rather than pooling them. Success requires both fixture results, 120 failed requests in five minutes, and unknown affected-user count. Record the maximum calls in a model response, total model calls, total tool calls, errors and task completion. A provider rejection or policy violation is an execution failure, not a successful single-call run. The independent prompt supplies both keys, so it tests batching efficiency rather than dependency discovery. The twelve observed runs are recorded in [detailed experiment narrative](../docs/research/02-tool-system-experiments.md).

## 10. Final configuration smoke test

```bash
go fmt ./...
go test -v ./...
go vet ./...
gofmt -l .
go run ./cmd/tiny-agent -h
go run ./cmd/tiny-agent -debug "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

The default CLI configuration is documented / structured / baseline / multiple. Verify both fixtures are retrieved and the final answer states 120 failed requests in five minutes, with affected-user count unknown. Report any failure; do not assume prior single-variable experiments validate the combined defaults. To reproduce Part 1 behavior in the current code, explicitly select baseline / text / baseline / multiple. For the original source use v0.1.0.
