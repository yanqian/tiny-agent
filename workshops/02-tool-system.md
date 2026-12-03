# Workshop 02 — Build and Explore the Tool System

Companion to [Part 2](../articles/02-tool-system.md). The main exercise is one A/B comparison (two live tasks); deeper experiments are optional.

## 1. Setup and tests

Use Go 1.26.1 or newer. Save local changes before switching branches.

```bash
git fetch origin
git switch part-02-tool-system
git pull --ff-only
go test -v ./...
go vet ./...
```

If the local branch does not exist, use `git switch --track origin/part-02-tool-system`. See [Workshop 01](01-agent-loop.md) for secure API key setup. Set OPENAI_MODEL to an available tool-capable model, and check that both environment variables are set without printing the key:

```bash
echo "$OPENAI_MODEL"
test -n "$OPENAI_API_KEY" && echo "API key set"
```

The fixtures are synthetic. Live API calls may incur charges; debug output contains raw tool arguments and observations.

## 2. Main exercise — change only the contract

Run the same request twice. Explicit flags preserve the comparison despite the new CLI defaults.

```bash
for variant in baseline documented; do
  echo "=== $variant ==="
  go run ./cmd/tiny-agent -debug \
    -tool-contract "$variant" -tool-result text \
    -recovery-policy baseline -tool-calls multiple \
    "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
done
```

Watch for the argument passed to read_metric and whether the model waits for the incident observation. A successful investigation retrieves 120 failed requests in five minutes and states that the affected-user count is unknown.

In the original six runs, baseline completed 0/3 and documented completed 3/3. Your results may vary. One pair demonstrates the mechanism, not a statistical estimate.

## 3. Understand the runtime without a live model

Read [runtime.go](../internal/tool/runtime.go), [demo.go](../internal/tool/demo.go) and [result.go](../internal/tool/result.go).

```bash
go test -v ./internal/tool
go test -v ./internal/agent
```

Look for registration rejection, argument validation, unknown tools, error observations and cancellation. Notice that a missing metric is returned as an observation, while cancellation terminates the run. These tests do not require an API key.

## 4. Try the default configuration

```bash
go run ./cmd/tiny-agent -debug \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

Defaults: documented / structured / baseline / multiple. Verify the actual metric result and unknown user count; do not assume success from a zero exit code.

## Optional deeper exploration

The [advanced experiment workshop](02-tool-system-advanced.md) contains the full original comparison commands, repeated trials, recovery-guidance and call-generation experiments. The [research notes](../docs/research/02-tool-system.md) record all 32 observed tasks and limitations. You do not need to run these experiments to complete Part 2.
