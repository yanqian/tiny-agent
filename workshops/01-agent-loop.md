# Workshop 01 — Run and Explore the Agent Loop

[简体中文](zh-CN/01-agent-loop.md)

Companion to [Part 1: The Agent Loop](../articles/01-agent-loop.md).

In this workshop you will run the Go implementation, observe how the model calls tools, reproduce an investigation, and explore its execution boundaries. You do not need to change any source code.

## 0. Prerequisites

- Git and Go 1.26.1 or newer (see [go.mod](../go.mod)).
- A terminal (commands below use a macOS/Linux shell).
- For live exercises only: an OpenAI API key and a model available to your account that supports Chat Completions function calling. API requests may incur charges.
- All incident and metric records in this workshop are synthetic.

## 1. Get the code

For a new checkout:

```bash
git clone https://github.com/yanqian/tiny-agent.git
cd tiny-agent
git switch --detach v0.1.0
go version
```

For an existing checkout, first make sure your local work is saved:

```bash
git status
git fetch origin --tags
git switch --detach v0.1.0
```

The v0.1.0 tag preserves the original Part 1 implementation. A detached HEAD is expected when following a tagged workshop. If you prefer subsequent formatting and CI improvements, use the main branch; return to the tag for the original implementation.

## 2. Verify the harness without an API key

```bash
go test -v ./...
go vet ./...
```

The six tests in [agent_test.go](../internal/agent/agent_test.go) use a scripted model and do not contact the API. Look for PASS for the agent package. Packages without tests may display [no test files]; that is not an error.

To check the budget behavior in isolation:

```bash
go test -v ./internal/agent -run '^TestBudgetSkipsFinalTool$'
```

The test asserts that a requested tool is not executed when no model-call budget remains. To exercise the entire scripted feedback loop:

```bash
go test -v ./internal/agent -run '^TestLoop$'
```

This verifies that later model invocations receive correlated tool observations. It does not test whether a real model chooses the correct tools.

## 3. Configure the real model

Supply OPENAI_API_KEY through your usual secure environment or secret manager. For an interactive terminal, this command prompts without echoing the key and exports it (it avoids putting the actual key in the command history):

```bash
printf 'OpenAI API key: '
IFS= read -r -s OPENAI_API_KEY
printf '\n'
export OPENAI_API_KEY
export OPENAI_MODEL="your-tool-capable-model"
```

Replace the model placeholder with the actual model identifier available to your API account. Do not commit keys or share them in screenshots. ChatGPT subscriptions and API billing are separate.

Check configuration without printing the secret:

```bash
test -n "$OPENAI_API_KEY" && echo "API key is set"
printf 'Model: %s\n' "$OPENAI_MODEL"
go run ./cmd/tiny-agent -h
```

Flags must appear before the prompt. Defaults: eight model calls and a 60-second deadline. The optional -debug flag prints raw tool arguments, call IDs, and observations. Use it only with non-sensitive data.

## 4. Exercise A — A direct answer

```bash
go run ./cmd/tiny-agent -debug "What does HTTP 500 mean?"
```

Expected shape (illustrative, not a captured run):

```text
step 1: model
step 1: tool calls=0
HTTP 500 means ...
```

Observe: one model invocation and no tool execution if the model answers directly. This CLI still exposes tools; the example demonstrates the zero-tool path of the same harness, not a separate tool-free implementation.

## 5. Exercise B — One tool call

```bash
go run ./cmd/tiny-agent -debug "Read incident demo-42 and summarize it."
```

Typical path:

```text
step 1: model
step 1: tool calls=1
tool: read_incident
  ...
step 2: model
step 2: tool calls=0
...
```

Inspect the arguments and observation. The incident ID should be demo-42; the observation reports checkout failures, an unknown affected-user count, and the related metric checkout_errors. The tool result should inform the final answer.

## 6. Exercise C — A natural multi-step request (Article Experiment A)

```bash
go run ./cmd/tiny-agent -debug "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

In the recorded run in the article, the model requested both tools in the same response, used demo-42 as the metric name, received "error: metric not found", and stopped after two model calls.

Your result may differ. If it succeeds, inspect whether the correct metric name was discovered before use. If it fails, record the exact argument and observation. Do not try to force a failure or change the implementation just to match the article.

Questions to consider:

- Were the two calls generated in one response or in separate iterations?
- Did the second tool use the correct metric name?
- If a tool failed, did the model try to recover?
- Did the final answer actually satisfy the user's request?

## 7. Exercise D — Explicit dependencies (Article Experiment B)

```bash
go run ./cmd/tiny-agent -debug \
  "First call read_incident for demo-42. Wait for its result. Then extract the related metric name from the result and call read_metric. Finally, report the impact and unknowns."
```

The recorded successful run had this sequence:

```text
step 1: model
step 1: tool calls=1
tool: read_incident
  arguments={"id":"demo-42"}
  observation=... Related metric: checkout_errors.

step 2: model
step 2: tool calls=1
tool: read_metric
  arguments={"name":"checkout_errors"}
  observation=120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count.

step 3: model
step 3: tool calls=0
```

This trace is abridged from the article; the CLI prints quoted strings and call IDs. The model may still take a different path.

Task success criteria: the final answer reports checkout failures, 120 failed requests in five minutes, and that the number of affected users is unknown. It must not conflate requests with unique users.

Notice that no Go code was changed between the two article experiments. The explicit prompt supplies part of the execution plan. A later article will explore how to move this responsibility out of the user prompt.

## 8. Exercise E — Execution boundaries

### Model-call budget

```bash
go run ./cmd/tiny-agent -debug -steps 1 "Use the read_incident tool to read demo-42."
```

If the model requests a tool, expect model call budget exhausted and a nonzero exit status, with no tool execution. If it instead answers directly, normal termination is allowed. The unit test in Step 2 is the deterministic check.

### Deadline

```bash
go run ./cmd/tiny-agent -debug -timeout 1ms "Investigate demo-42."
```

Expect a deadline-related error in a typical live request. Exact wording and timing can vary. The timeout applies to the run, not compilation performed by go run.

### Cancellation

Start an ordinary live investigation and press Ctrl+C while it is running. Cancellation is cooperative; if the run completes before the keypress, there is nothing left to cancel.

### Tool failure

```bash
go run ./cmd/tiny-agent -debug "Use read_incident to look up the incident demo-99 and explain the result."
```

If the tool is called with that ID, it returns error: incident not found. Observe how the model handles the error. The harness passes it back as an observation rather than automatically retrying or treating it as a fatal run error.

## 9. Record your observations

Use the same model and code revision for comparisons. Record the model identifier, commit, prompt, and actual output. Model behavior can vary even with identical inputs.

```bash
git rev-parse --short HEAD
printf 'Model: %s\n' "$OPENAI_MODEL"
```

| Exercise | Model calls | Tool executions | Tool errors | Task outcome |
| --- | --- | --- | --- | --- |
| A — Direct answer | | | | |
| B — Single tool | | | | |
| C — Natural investigation | | | | |
| D — Explicit dependencies | | | | |
| E — Execution boundaries | | | | |

Optional: repeat C and D several times and compare outcomes rather than treating a single success as proof of reliability. Each live run may incur API charges.

## 10. Troubleshooting

| Symptom | Check |
| --- | --- |
| Tag not found | Run git fetch origin --tags and retry the checkout in Step 1. |
| Go version mismatch | Check go version against go.mod. |
| set OPENAI_API_KEY and OPENAI_MODEL | Both variables must be set and timeout must be positive. |
| model HTTP status 401 | Check the key, account/project access, and whether the key is for the OpenAI endpoint. |
| model HTTP status 403 or 404 | Check project permissions and the selected model identifier. |
| model HTTP status 429 | Check API rate limits, usage limits and billing. |
| No detailed tool trace | Put -debug before the prompt. |
| metric not found | Inspect the metric name; the demo accepts checkout_errors, not demo-42. |
| model call budget exhausted | Inspect the trace; increase -steps only if additional calls are appropriate. |

The current adapter reports HTTP status rather than the detailed provider error body. For a 401, you can independently check authentication without printing the key:

```bash
curl -sS -o /dev/null -w 'HTTP %{http_code}\n' \
  https://api.openai.com/v1/models \
  -H "Authorization: Bearer $OPENAI_API_KEY"
```

A successful models request does not guarantee access to every model. Never share an unredacted provider error that might contain credential details.

## 11. What you should take away

- A single model invocation is enough for some tasks.
- Tool results become observations for subsequent model calls.
- Sequential tool execution does not automatically resolve dependencies between calls generated in the same response.
- Execution limits and error handling belong to the harness.
- Normal termination does not prove task completion.
- Deterministic unit tests and live experiments provide complementary evidence.

Read [Part 1](../articles/01-agent-loop.md) for the design discussion and [the core loop](../internal/agent/agent.go) for the implementation.

The next workshop will accompany Part 2: Tool System. It will build on the dependency and error-recovery questions exposed here.
