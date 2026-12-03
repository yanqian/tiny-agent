# Designing a Tiny Agent from Scratch — Part 2: The Tool System

In [Part 1](01-agent-loop.md), we built a minimal agent loop. The model could request a tool, the harness could execute it, and the result could guide the next model invocation.

But a working loop is not enough. In one incident investigation, the model used an incident ID as a metric name. The tool ran correctly, yet the agent failed to retrieve the requested metric.

This brings us to the next engineering problem: how do we design tools that a model can use correctly?

## 1. A Tool Is an API

A backend developer reading an API document needs to know what an endpoint does, when to call it, how to construct its request, and what the response means.

An LLM needs the same information.

![A developer and an LLM consuming an API](assets/02-api-consumers.svg)

**A tool is an API designed for an LLM as its consumer.**

The important difference is when decisions are made. A developer can read the documentation and encode a known data dependency in a program. An agent often discovers that dependency at runtime, using the results of earlier calls.

Our tool system therefore needs to serve two consumers: the model, which decides what to call, and the harness, which must execute the request correctly.

In Tiny Agent, a tool already has two parts:

```go
type Handler func(context.Context, string) (string, error)

type Entry struct {
    Definition llm.Tool
    Execute    Handler
}
```

The definition describes the tool to the model. The handler is the executable implementation. We will build on this simple distinction rather than introduce a framework.

## 2. Tool Contract — Tell the Model How to Use an API

A useful contract explains four things:

| Question | Example |
| --- | --- |
| What? | Retrieve a metric. |
| When? | When its exact metric name is known. |
| How? | Pass a string containing the metric name. |
| Result? | Failed-request count, time window and limitations. |

The JSON Schema describes the shape of a request. The description explains its meaning and when the tool is appropriate. Neither replaces runtime validation.

### The problem

Our demo exposes two read-only tools:

- `read_incident(id)` returns an incident record including its related metric name.
- `read_metric(name)` returns the metric data.

The user asks:

> Investigate demo-42. Report the impact and unknowns. Look up its related metric.

The incident ID is demo-42, while the related metric name is checkout_errors. The latter is only discovered by reading the incident.

Originally, the metric description was simply:

```text
Read a synthetic metric by name.
```

The model sometimes generated both calls in one response, using demo-42 for both arguments. Running those calls sequentially did not fix the problem: both arguments had already been generated before either tool returned.

![Tool arguments generated before and after an observation](assets/02-contract-comparison.svg)

### Improve the contract

We made both descriptions more explicit. Here is an excerpt from the documented metric contract:

```text
Retrieve a synthetic metric by its exact metric name.
For an incident investigation, first obtain the related
metric name from the incident record and use it only
after receiving that result.
The name is a metric name, not an incident ID.
```

The incident description also explains that its response contains the related metric name. Both variants use identical schemas, handlers and fixture data.

We kept the user request and execution logic unchanged and ran three tasks with each contract:

| Observed per task | Baseline | Documented |
| --- | ---: | ---: |
| Model invocations | 2 | 3 |
| Tool executions | 2 | 2 |
| Completed investigations | 0/3 | 3/3 |

The documented variant obtained the incident first, then retrieved checkout_errors: 120 failed requests in five minutes, with the affected-user count unknown.

This is a small exploratory comparison, not a universal reliability result. But it illustrates why we should improve tool documentation before building complicated orchestration mechanisms.

The user should describe the goal; the tool contract should explain how to use the API.

## 3. Tool Runtime — Execute the Request

A clear contract helps the model choose a tool, but the model should not execute arbitrary code or bypass validation. The harness remains responsible for dispatch.

In Part 1, Agent.Run built a map of handlers and performed the lookup itself. As the tool system grows, that logic deserves a small boundary of its own.

![The agent delegates tool management to the runtime](assets/02-runtime.svg)

We extract a concrete Runtime rather than introduce separate registry and executor interfaces:

```go
type Runtime struct {
    handlers    map[string]Handler
    definitions []llm.Tool
}
```

Its constructor registers entries, rejects invalid or duplicate names, and preserves definition order. Definitions returns the contracts advertised to the model. ExecuteWithFormat looks up a handler and runs it.

The agent uses it like this (excerpt):

```go
runtime, err := tool.NewRuntime(a.Tools)
if err != nil {
    return "", err
}
definitions := runtime.Definitions()

// Inside the existing tool-call loop:
result, err := runtime.ExecuteWithFormat(ctx, call, a.ResultFormat)
if err != nil {
    return "", err
}

history = append(history, llm.Message{
    Role:       "tool",
    ToolCallID: call.ID,
    Content:    result,
})
```

The runtime does not own the conversation. The agent still decides when to invoke the model, checks the response protocol, controls the execution budget, and associates observations with their call IDs.

### Validation belongs in executable code

Consider this request:

```json
{"name": "demo-42"}
```

It is valid JSON and satisfies the metric schema, but it is not a valid metric lookup in our demo.

![Structural validation and domain validation](assets/02-validation.svg)

Structural validation checks types, required fields and extra fields. Domain validation checks whether the requested entity exists or satisfies business rules. Both checks currently live in the handlers; the runtime handles registration and dispatch. A tool contract cannot enforce either check by itself.

These responsibilities are deterministic. We can verify them with Go tests rather than repeated live model calls.

## 4. Tool Results and Errors

When an API call fails, its caller needs enough information to understand what happened.

Our original observation was:

```text
error: metric not found
```

In some runs, the model incorrectly claimed that checkout_errors was missing, although the failed request used demo-42.

The handler now returns a typed error:

```go
return "", &Failure{
    Code:    "METRIC_NOT_FOUND",
    Message: "metric not found",
}
```

The runtime can encode that failure as an observation:

```json
{
  "status": "error",
  "tool": "read_metric",
  "arguments": "{\"name\":\"demo-42\"}",
  "error": {
    "code": "METRIC_NOT_FOUND",
    "message": "metric not found"
  }
}
```

The arguments are stored as a string so even malformed input can be represented. This example uses synthetic data only; production systems should redact sensitive arguments. Successful observations remain ordinary text.

![A tool failure and a canceled run have different destinations](assets/02-error-flow.svg)

**A tool failure is not necessarily an agent failure.** A missing metric produces an observation that the model can use to revise its decision. A canceled context produces a Go error that stops the run.

In eight exploratory runs, structured errors improved attribution (3/4 versus 0/4 for text), but neither format produced a corrected lookup. Better error information is not a recovery policy. We leave recovery and completion enforcement outside the core design.

## 5. The Current Architecture

![Tiny Agent Part 2 architecture](assets/02-current-architecture.svg)

The tool system now separates tool definitions from tool execution:

- **Tool Definitions:** describe what a tool does, when to use it, and how to call it.
- **Tool Runtime:** registers tools, dispatches requests, and formats failures.
- **Tool Handlers:** validate arguments and execute domain logic.

The Agent Loop connects these pieces. It obtains tool definitions from the runtime, includes them in model requests, dispatches requested tool calls through the runtime, and appends observations to the message history. Dashed arrows show the definition flow; solid arrows show the logical execution flow. The LLM client implements the Model interface introduced in Part 1; currently only the OpenAI client is implemented. The diagram shows logical result flow: the handler returns its result through the runtime, and the agent loop wraps it as an observation and appends it to history.

The CLI defaults to documented contracts and structured errors. The original variants remain available. Optional recovery guidance and single-call generation are also retained as research switches; neither is necessary to understand the basic tool system. All handlers still execute sequentially.

There is no dependency scheduler, automatic retry mechanism, permission manager or completion verifier in this version. The [research notes](../docs/research/02-tool-system.md) preserve all 32 exploratory runs, including unsuccessful attempts and the trade-off between single and multiple calls. The [workshop](../workshops/02-tool-system.md) lets you reproduce the main comparison in just two live tasks.

## 6. What's Next?

We started with a loop that could call tools. Now we have a small tool system that separates API documentation, runtime execution and domain logic.

Every tool call and every observation still gets appended to the message history. As the agent runs longer, that history grows, and the next model invocation must consume it again.

In Part 3, we will explore Context Management: how to keep the model's working context useful and bounded.

---

Implementation: [tool package](../internal/tool/) · [agent loop](../internal/agent/agent.go) · [hands-on workshop](../workshops/02-tool-system.md) · [research notes](../docs/research/02-tool-system.md)

*Release candidate: final combined-default smoke test and target-toolchain verification are tracked separately in the [specification](../docs/specs/002-tool-system.md).*
