# Workshop 03 — Context Management

Companion to [Part 3](../articles/03-context-management.md). Three live tasks demonstrate the trade-off; results can vary.

## 1. Setup and deterministic tests

Go 1.26.1 or newer. Save local changes before switching.

```bash
git fetch origin
git switch main
git pull --ff-only
go mod download
go test ./...
go vet ./...
```

For pre-merge review, use `part-03-context-management` instead. Once v0.3.0 is published, use `git switch --detach v0.3.0` for the frozen implementation. For API key setup see [Workshop 01](01-agent-loop.md). Set OPENAI_MODEL to an available tool-capable model; the recorded experiments used gpt-4o-mini-2024-07-18. Token estimation requires a model supported by the tokenizer.

The fixtures are synthetic. Live calls can incur charges. Debug prints raw tool inputs, observations and summaries.

## 2. Compare the three strategies

```bash
prompt="Investigate demo-42. Report the impact and unknowns. Look up its related metric."

go run ./cmd/tiny-agent -context-budget 0 -trace-estimate -trace-usage -debug "$prompt"

go run ./cmd/tiny-agent -context-budget 325 -compact=false -trace-estimate -trace-usage -debug "$prompt"

go run ./cmd/tiny-agent -context-budget 325 -compact=true -trace-estimate -trace-usage -debug "$prompt"
```

The threshold of 325 is deliberately tight and selected from the earlier experiment. The full-history estimate was 339 on the recorded trace. Check the no-ID field estimate for budget compliance and distinguish history size from selected message count. Include all auxiliary usage in totals. Model responses may vary; a budget error or incomplete final answer is a meaningful outcome, not a test harness failure.

A complete answer identifies checkout failures affecting some users, unknown affected-user count, checkout_errors, and 120 failed requests in five minutes (requests, not unique users). Do not infer completion from a zero exit code.

## 3. Inspect deterministic behavior

```bash
go test -v ./internal/contextmanager
go test -v ./internal/agent
```

Read [group.go](../internal/contextmanager/group.go), [manager.go](../internal/contextmanager/manager.go) and [compact.go](../internal/contextmanager/compact.go). Look for group atomicity, latest-group retention, an unchanged original history, the rolling offset and budget errors. Main and auxiliary calls share the model-call limit.

## Optional: a tighter budget

```bash
go run ./cmd/tiny-agent -context-budget 310 -compact=true -trace-estimate -trace-usage -debug "$prompt"
```

In the recorded run the compacted input estimate was 319, so the agent returned a budget error. No automatic retry or silent truncation is performed. See the [research notes](../docs/research/03-context-management.md) for the estimator experiments and full comparison.
