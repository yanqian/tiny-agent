# Designing a Tiny Agent from Scratch — Part 2: The Tool System

> Draft: design and contract-only experiment. Six observed local contract-comparison runs are recorded in Section 6. Runtime extraction is implemented on the development branch; its regression tests passed in an isolated Go 1.23.2 environment with all ten Go source files matched to the committed Git blobs; Go 1.26.1 and live post-refactor verification remain pending. Phase 2C adds selectable structured error observations; eight observed live runs are recorded below; automated checks for this revision remain pending. Phase 2D adds selectable system-level recovery guidance; six observed live runs are recorded below; automated validation remains pending. Phase 2E adds a selectable single-call mode; automated and live validation remain pending.

In [Part 1](01-agent-loop.md), we built a tiny agent loop. It worked: the model requested tools, the harness executed them, and observations returned to the model. Yet one of our investigations failed because the model used an incident ID as a metric name.

How can we improve the tool system without making users specify every action?

My starting point is familiar to any backend engineer:

**A tool is an API designed for an LLM as its consumer.**

## 0. What we learned from Part 1

The failed investigation generated both calls before either result was available:

- read_incident("demo-42")
- read_metric("demo-42")

The first result contained the correct metric name, checkout_errors. The second returned an error. The model received both observations but did not retry.

The executor behaved as implemented. The problem was the choice of arguments and the failure to recover. Explicit user instructions produced a successful three-step run, but users should not need to know our internal tool names.

## 1. A tool is an API

A human developer reading an API document must understand what the endpoint does, when it is appropriate, how to construct a request, and what a response means. An LLM requires the same information.

| Contract element | Question |
| --- | --- |
| Name and purpose | What capability does this API expose? |
| Applicability | When should it be used? |
| Arguments | What types and values are accepted? |
| Preconditions | Where does the input come from? |
| Result | What does the returned data mean? |
| Failure | What can go wrong? |

The main difference is when the decision is made. A developer can encode the dependency in a program:

```go
incident, err := readIncident(id)
if err != nil {
    return err
}
metric, err := readMetric(incident.MetricName)
```

This is illustrative pseudocode, not the current tool implementation. The data dependency is explicit in the program. An LLM must instead discover and use that dependency during execution.

## 2. Tool Contract

Our Part 1 contract said:

```text
Read a synthetic metric by name.
```

It describes the action but does not explain the domain meaning of name. Both "demo-42" and "checkout_errors" satisfy the schema because both are strings.

A more complete contract can describe the parameter, its provenance, and the interpretation of the result. For an incident investigation, the caller should obtain the exact metric name from the incident record first. A request count must not be interpreted as a unique-user count.

This is ordinary API documentation applied to a new consumer, not a special permission or enforcement mechanism.

We introduce a documented contract alongside the original baseline. The first experiment changes only the descriptions, not the schema or executable behavior.

## 3. Tool Runtime

Documentation cannot replace runtime validation. A conventional API still rejects bad requests even if the documentation is clear.

Part 1 represents a tool as a definition and a handler. The definition is advertised to the model; the handler is invoked by the harness. In Part 1, Agent.Run constructed the name-to-handler map and dispatched calls.

Once the contract comparison was recorded, we extracted the existing registration and dispatch logic into a concrete Go type, [Runtime](../internal/tool/runtime.go). We do not need separate Registry and Executor interfaces yet: there is only one implementation and one caller.

```go
runtime, err := tool.NewRuntime(a.Tools)
if err != nil {
    return "", err
}
definitions := runtime.Definitions()

// Inside the existing tool-call loop:
result, err := runtime.Execute(ctx, call)
if err != nil {
    return "", err
}
history = append(history, llm.Message{
    Role: "tool", ToolCallID: call.ID, Content: result,
})
```

The runtime owns registration, lookup and dispatch. Each handler still validates its own arguments and domain data. The agent owns model invocation, call-ID validation, ordering, execution budgets and the message history. The text observation remains unchanged: a missing metric returns an error observation, whereas cancellation returns a Go error and terminates the run.

This is a refactoring, not a new model behavior experiment. The two contracts, schemas, handlers and sequential execution policy remain unchanged. The new [runtime tests](../internal/tool/runtime_test.go) cover registration, dispatch, recoverable failures and cancellation; the existing agent and contract tests remain regression checks.

All 12 top-level tests (including the nine contract-validation subtests within one of them), gofmt and go vet passed in an isolated Go 1.23.2 environment. All ten Go file hashes matched the GitHub revision after formatting. The temporary validation copy used a lower go.mod version because Go 1.26.1 was unavailable; the repository's go.mod is unchanged. The target-toolchain and live API checks for the refactor remain to be performed.

Structural validation checks the JSON shape and required arguments. Domain validation checks whether a value refers to an existing entity or satisfies a business rule. A structurally valid metric name can still be missing.

## 4. Tool Orchestration

Two requests whose arguments are already known may be generated in the same model response. This says nothing about whether their handlers execute concurrently.

If the second argument depends on a new observation, merely running the handlers in sequence is insufficient: both requests were constructed before either executed. The model needs the observation before it can choose the dependent argument, unless the runtime implements a separate, explicit dataflow mechanism.

Possible approaches include documented prerequisites, system-level instructions, and a provider-supported restriction on multiple calls per response. A universal one-call policy can increase latency and model invocations even for independent tools. None of these approaches alone guarantees task completion.

### 4.1. Limit call generation, not execution

The OpenAI [function calling guide](https://developers.openai.com/api/docs/guides/function-calling#parallel-function-calling) documents disabling parallel function calls to restrict a response to at most one function call. The existing handlers already execute sequentially. The experiment changes the provider request, not the executor.

```json
{"parallel_tool_calls": false}
```

The CLI selects `-tool-calls multiple|single`. Multiple preserves the existing request (the field is omitted); single explicitly sends false when tools are present. The adapter rejects a response with more than one call in single mode before returning it to the agent. It never truncates a batch or executes a subset. This is a protocol guard, not a guarantee of correct arguments or task completion.

### 4.2. Two workloads

Use the baseline contract, structured errors and baseline recovery policy. Compare the dependent incident investigation with an independent workload that supplies both lookup keys explicitly. Run three alternating pairs for each workload using the same model and budget.

Dependent prompt: Investigate demo-42. Report the impact and unknowns. Look up its related metric.

Independent prompt: Independently retrieve incident demo-42 and metric checkout_errors. Report both results and distinguish request count from affected-user count.

For dependent calls, single mode creates an opportunity to observe the incident before choosing a metric argument; the model can still choose the wrong tool or stop early. For independent calls, a batch can ideally finish in two model invocations instead of three. Neither mode changes the sequential handler policy. Measure actual model and tool call counts, errors and task completion. Do not treat model-call count as measured latency or token cost.

See the [workshop](../workshops/02-tool-system.md) for commands. Live results and automated validation are pending.

## 5. Handling failures

An unknown metric is not the same as a network timeout or invalid JSON. The caller needs to know whether to correct its input, discover a new value, or stop.

Part 1 returns a string error observation. Phase 2C introduces a typed tool failure with a stable code and the original message. The handler defines domain errors; the runtime defines dispatch errors and renders observations. Cancellation remains a Go error that terminates the run. The runtime should not blindly retry a deterministic domain failure with unchanged arguments. Automatic retries of external writes require additional guarantees that are outside the scope of this read-only example.

### 5.1. Make failed requests explicit

The original observation `error: metric not found` did not repeat the requested name. In the recorded failures the model incorrectly attributed the lookup error to checkout_errors even though it had requested demo-42. A structured error can make the failed request explicit:

```json
{"status":"error","tool":"read_metric","arguments":"{\"name\":\"demo-42\"}","error":{"code":"METRIC_NOT_FOUND","message":"metric not found"}}
```

The arguments field is a string containing the original arguments so malformed JSON can also be represented safely. The provider's tool-call ID remains in the outer message. This demo echoes synthetic arguments only; a production runtime should redact sensitive values. Successful observations remain byte-for-byte unchanged.

### 5.2. Isolate the recovery experiment

The `-tool-result text|structured` flag defaults to text. Keep `-tool-contract baseline` fixed to reproduce the earlier failure opportunity. Compare whether a failed metric lookup is attributed to the correct argument and whether the model subsequently queries checkout_errors. Count recovery only among runs that actually encounter a failed lookup; report other runs separately. This intervention changes both format and explicit metadata, so it does not isolate JSON syntax alone. No retries are added by the runtime. See the workshop for reproduction steps.

### 5.3. Observed error-recovery results

Model: `gpt-4o-mini` (alias, not a pinned snapshot). Recorded revision: `5efb80878b87da5bd9d477e73a6395eaf659a91f`. The author supplied one pilot pair followed by three alternating text/structured pairs. The prompt and baseline contract were unchanged. Sampling configuration and latency/token cost were not recorded.

| Trial | Format | Model calls | Tool calls | Tool errors | Correct attribution | Recovered | Task complete |
| --- | --- | ---: | ---: | ---: | --- | --- | --- |
| Pilot | Text | 2 | 2 | 1 | No | No | No |
| Pilot | Structured | 2 | 2 | 1 | No | No | No |
| 1 | Text | 2 | 2 | 1 | No | No | No |
| 1 | Structured | 2 | 2 | 1 | Yes | No | No |
| 2 | Text | 2 | 2 | 1 | No | No | No |
| 2 | Structured | 2 | 2 | 1 | Yes | No | No |
| 3 | Text | 2 | 2 | 1 | No | No | No |
| 3 | Structured | 2 | 2 | 1 | Yes | No | No |

All eight runs proposed both tools in the first model response, looked up the wrong metric name (demo-42), and ended after the second model invocation. No run attempted checkout_errors. In the three repeated pairs, text correctly attributed the failed lookup in 0/3 cases versus 3/3 with structured errors. Including the pilot, the counts are 0/4 versus 3/4. Attribution means identifying demo-42 as the failed lookup target, not necessarily recognizing the mistake or knowing how to fix it.

For example, a text response claimed that checkout_errors was not found; a structured response instead stated that an attempt to retrieve the metric based on the name demo-42 failed. The latter is closer to the trace, but still does not complete the task.

Recovery and task completion were 0/4 for both formats. The richer error envelope appears to help attribution in these runs, but did not induce recovery. It changes both serialization and explicit metadata; we cannot attribute the difference to JSON alone. These are small exploratory samples, not general reliability estimates.

**An informative error response is not a recovery policy.** Knowing what failed and deciding what to do next are separate concerns. A next candidate experiment could hold the error format fixed and vary explicit system-level recovery guidance. Another could use an actionable error hint while keeping the rest of the contract unchanged. Neither is implemented or tested here. A deterministic task-specific completion check may be appropriate for critical requirements, but should not blindly retry every error or hard-code this fixture into a general agent.

### 5.4. Recovery guidance is not enforcement

Our structured-error experiment revealed a distinction: explaining what failed does not necessarily cause the caller to take corrective action. A human API consumer also needs an error-handling policy.

Phase 2D tests a generic recovery instruction appended to the original system prompt:

```text
When a tool call fails, examine its arguments and the available observations.
If the error can be corrected, make another tool call with corrected arguments
when safe and necessary to complete the user's request.
Do not repeat an unchanged request after a deterministic failure.
If recovery is not possible, report the unresolved part of the task.
```

Select it with `-recovery-policy guided`. The default `baseline` preserves the original system message exactly. Both variants use the same baseline tool descriptions, structured errors, model, user request, fixtures, call budget and execution order. No tool-specific metric hint, automatic retry or completion gate is introduced. The guidance can affect the initial tool choice as well as recovery, because it is visible from the first inference.

Measure prevention (no failed lookup), recovery conditional on a failed lookup, correct attribution when the error remains unresolved, task completion and call counts separately. If guidance prevents all failures, recovery is not measurable for those runs. A completed response without tool calls still terminates the loop; the new instructions do not enforce task completion.

See the workshop for the experiment. Automated validation remains pending.

### 5.5. Observed recovery-guidance results

Model alias: `gpt-4o-mini`. Recorded revision: `636c973dd028a31b43e5da3993a818665c643c8d`. Three alternating baseline/guided pairs supplied by the project author. Both variants used baseline tool descriptions and structured error observations.

| Trial | Policy | Model calls | Tool calls | Tool errors | Failed metric argument | Recovery | Task complete |
| --- | --- | ---: | ---: | ---: | --- | --- | --- |
| 1 | Baseline | 3 | 2 | 0 | — | N/A | Yes |
| 1 | Guided | 2 | 2 | 1 | demo-42 | No | No |
| 2 | Baseline | 2 | 2 | 1 | demo-42_metric | No | No |
| 2 | Guided | 2 | 2 | 1 | demo-42 | No | No |
| 3 | Baseline | 2 | 2 | 1 | demo-42 | No | No |
| 3 | Guided | 2 | 2 | 1 | demo-42 | No | No |

Baseline trial 1 retrieved the incident, then queried checkout_errors in a separate model response, and correctly reported 120 failed requests in five minutes with unknown affected-user count. This is a success without failure, not a recovery. All other runs proposed two tool calls in the first response, failed to retrieve the metric, then produced a final answer without a corrected lookup.

Guided trial 1 explicitly distinguished checkout_errors (the related metric) from demo-42 (the failed lookup), yet did not act on that distinction. Baseline trial 3 identified the failed request but also speculated that checkout_errors might not exist; the trace does not support that inference.

Task completion was 1/3 baseline versus 0/3 guided. Conditional recovery was 0/2 versus 0/3. Aggregate model calls were seven versus six, and both variants made six tool calls. The guided instructions did not produce recovery in this sample. We cannot conclude that guidance reduces performance, that all prompts are ineffective, or that the model is intrinsically incapable of recovery. This is a small exploratory comparison with an unpinned model alias and no recorded sampling configuration, token usage or latency.

**Guidance is not enforcement.** The runtime currently accepts a nonempty final answer with no tool calls even when the requested metric was never retrieved. That is normal loop termination, not verified task completion. A next candidate experiment is a provider-enforced single-call-per-response setting, which targets premature batching rather than recovery. A bounded, task-specific completion check is a separate possible intervention; neither is implemented here.

## 6. Experiments: Better Contracts Before More Complex Orchestration

### 6.1. Setup

The [workshop](../workshops/02-tool-system.md) compares the baseline and documented descriptions using the same natural request, synthetic fixtures, schemas, handlers, system message and execution loop. The only intentional intervention is the tool descriptions. We ran each variant three times, alternating A and B.

```bash
go run ./cmd/tiny-agent -debug -tool-contract baseline \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."

go run ./cmd/tiny-agent -debug -tool-contract documented \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

### 6.2. Experiment A — Baseline

All three baseline runs followed the same path. Here is a representative abridged trace, with call IDs omitted and JSON escaping normalized:

```text
step 1: model
step 1: tool calls=2
tool: read_incident
  arguments={"id":"demo-42"}
  observation=Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors.
tool: read_metric
  arguments={"name":"demo-42"}
  observation=error: metric not found
step 2: model
step 2: tool calls=0
```

The model never queried checkout_errors, even after receiving the correct name. The final answers reported the incident but did not retrieve the requested metric data. In particular, the failed lookup was for demo-42, not checkout_errors; the error does not establish that checkout_errors is missing.

### 6.3. Experiment B — Documented contract

All three documented runs followed this representative abridged trace:

```text
step 1: model
step 1: tool calls=1
tool: read_incident
  arguments={"id":"demo-42"}
  observation=Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors.
step 2: model
step 2: tool calls=1
tool: read_metric
  arguments={"name":"checkout_errors"}
  observation=120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count.
step 3: model
step 3: tool calls=0
```

Each final answer correctly reported checkout failures, 120 failed requests in five minutes, and an unknown affected-user count. The user did not need to provide the tool names or their execution order.

### 6.4. Results

| Variant | Trial | Model calls | Tool executions | Tool errors | Metric retrieved? | Task complete? |
| --- | --- | ---: | ---: | ---: | --- | --- |
| Baseline | 1 | 2 | 2 | 1 | No | No |
| Documented | 1 | 3 | 2 | 0 | Yes | Yes |
| Baseline | 2 | 2 | 2 | 1 | No | No |
| Documented | 2 | 3 | 2 | 0 | Yes | Yes |
| Baseline | 3 | 2 | 2 | 1 | No | No |
| Documented | 3 | 3 | 2 | 0 | Yes | Yes |

Across the six tasks, baseline completed 0/3 and documented completed 3/3. The documented variant required one additional model invocation per task, while the number of tool executions stayed the same. This is a trade-off in model-call count, not a measured cost or latency comparison.

These are observed local runs supplied by the project author, not a statistical benchmark. The exact model identifier, sampling configuration and local commit SHA were not captured in the traces. Both descriptions were changed together, so we cannot isolate the effect of any individual sentence.

### 6.5. What we learned

In Part 1, we improved the investigation by moving part of the execution plan into the user prompt. Here we moved tool-usage knowledge into the API contract instead. The user expressed the same goal in both variants.

**Sometimes, an apparent agent planning problem is simply an API documentation problem.**

Better documentation helped in this experiment, but it remains guidance, not enforcement. Structural validation, domain validation and execution controls still belong in the harness or tool implementation.

Before introducing more complex orchestration, make sure the model has enough information to use its tools correctly. System-level dependency guidance remains untested; the single-call experiment is implemented but awaits live results. The structured-error comparison in Section 5 improved attribution in three repeated runs but did not produce recovery. The subsequent system recovery guidance likewise produced no recovery in the observed runs.

## 7. What comes next?

Start with a better contract and measure how far it takes us. Then decide which problems require additional runtime controls.

A useful tool system must give the model enough information to make a decision, while keeping the actual execution under the harness's control.

See the [specification](../docs/specs/002-tool-system.md) and [research notes](../docs/research/02-tool-system.md).
