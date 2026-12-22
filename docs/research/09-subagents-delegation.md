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

Implementation and tests prepared; the workspace's executable named `go` rejects the fmt/test/vet commands and `gofmt` is unavailable. The Go checks, CI and live experiment are pending. No paid model calls were made in the implementation workspace.
