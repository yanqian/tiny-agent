# Designing a Tiny Agent from Scratch — Part 1: The Agent Loop

English · [简体中文](zh-CN/01-agent-loop.md)

Building an AI agent is surprisingly easy. Building one that is reliable, controllable, and extensible is a different engineering problem.

As a backend engineer, I want to understand the software around the model rather than start with a framework. How does an agent decide when to stop? What happens when its context grows? Who decides whether a proposed action is allowed?

These are familiar systems engineering questions. This series starts with a small Go implementation and introduces new components only when we encounter problems that require them.

If you want to follow along with the code, use the [Part 1 hands-on workshop](../workshops/01-agent-loop.md). It includes setup, unit tests, live exercises and troubleshooting.

> Section 6 records two real local API experiments using synthetic incident data. Local Go validation was confirmed by the project author.

## 0. Start with a single LLM invocation

Before building an agent, let's start with the simplest possible application: a user sends a message to an LLM, and the application returns the response.

![User Input → LLM → Response](assets/00-single-llm.svg)

For example, ask the model to explain what HTTP 500 means. The model can answer using its existing knowledge and the information in the prompt. The application does not need to execute any external action.

In Go, the interaction can be expressed as a single call (using the model interface introduced later):

```go
reply, err := model.Generate(ctx, []llm.Message{
    {Role: "user", Content: "What does HTTP 500 mean?"},
}, nil)
```

There are no tools and no agent loop in this illustrative direct invocation. The workshop uses the zero-tool-call path of our final CLI, which still offers tool definitions to the model. For many tasks, one model call is all we need.

But what if the question is not what HTTP 500 means, but how many checkout requests failed in our own system? The model cannot reliably know that information unless we provide it. We could fetch it ourselves and put it into the prompt. Alternatively, we could let the model request the information it needs.

That is the problem tool calling solves.

## 1. Why do we need tool calling?

Imagine a CLI that answers questions about incident records. A user asks:

> Investigate demo-42. What was the impact, and what remains unknown? Look up the related metric if available.

If we know in advance which records are needed, we can retrieve them in Go and send the data to a model once. For a fixed task this is often the simplest solution. A loop is not inherently better.

But suppose we want the same CLI to handle a variety of requests. Some require no external information. Others require a record whose contents determine which metric to query next. The sequence of actions is no longer fixed by the application.

The model needs a way to propose an action. The application needs a way to execute that action and return its result.

This is where tool calling enters the picture.

## 2. A single tool call

Our example exposes two read-only tools backed by synthetic data:

- `read_incident(id)`: retrieve an incident record.
- `read_metric(name)`: retrieve a related metric.

Each tool has a name, description and JSON parameter schema. The model receives these definitions along with the conversation. It may return a structured request instead of a final answer.

For example, the model might request:

```json
{
  "id": "call_1",
  "type": "function",
  "function": {
    "name": "read_incident",
    "arguments": "{\"id\":\"demo-42\"}"
  }
}
```

Notice the separation of responsibilities. The model has not read a record. It has merely requested that the application read one.

The Go program looks up the requested tool in a registry, validates the arguments and executes the handler. The record says some checkout requests failed, the number of affected users is unknown, and the related metric is named checkout_errors.

For a simple question about this incident alone, the application can send the assistant's tool request and the corresponding tool result back to the model, then return its final answer.

![User input, model, tool execution, observation and final response](assets/01-single-tool-call.svg)

This example uses two model invocations and one tool execution. We could implement this as a fixed sequence without a general-purpose loop if we knew there would be exactly one tool call.

But the investigation request is different: the incident record reveals the name of a related metric. We do not necessarily know the next tool or its arguments before seeing the first result. What if the second result reveals that yet another lookup is needed?

A fixed two-call sequence no longer fits if the number of required actions is not known in advance. A task-specific workflow could still encode known dependencies, but here we want the model to choose the next action dynamically. We need a way to repeat the decision-and-observation cycle.

## 3. From one tool call to an agent loop

Instead of ending after executing a tool, we append its result to the conversation and call the model again. The model can use the new information to answer or propose another action.

![A minimal agent loop: model decisions, tool execution and observations](assets/01-agent-loop.svg)

*Figure 3. The minimal agent loop.* The diagram shows the normal execution path. Budget checks, error handling and cancellation are enforced by the harness but omitted from the main flow for clarity. The assistant's tool-call message is also appended to history before executing tools.

A single iteration is not the whole agent. It consists of one model invocation, possibly followed by tool execution. The outer loop determines whether another iteration is needed.

We can now see the important distinction between an ordinary model invocation and this agent: the latter implements a feedback loop between model decisions and external observations.

## 4. Building the minimal loop in Go

The model boundary is deliberately small:

```go
type Model interface {
    Generate(context.Context, []Message, []Tool) (Message, error)
}
```

This interface gives us a way to replace the real model with a deterministic test double. The actual implementation uses the Chat Completions message format, which keeps the example short at the cost of some provider-specific coupling.

Here is an abridged version of the loop in [agent.go](../internal/agent/agent.go):

```go
for step := 1; step <= a.MaxSteps; step++ {
    reply, err := a.Model.Generate(ctx, history, definitions)
    if err != nil {
        return "", err
    }
    history = append(history, reply)

    if len(reply.ToolCalls) == 0 {
        return reply.Content, nil
    }
    if step == a.MaxSteps {
        return "", ErrBudget
    }

    // For every validated tool request:
    // execute its registered handler and append a tool message
    // with the matching call ID.
}
```

The full code also checks cancellation, validates assistant responses and tool call IDs, and handles tool failures. The loop can process several tool requests from one model response. They execute sequentially, and their observations become available to the model on its next invocation.

Why do we store the assistant message as well as the tool result? A tool result is not just an arbitrary string in a conversation. It answers a particular request. The call ID establishes that relationship, especially when several tools are requested in one response.

Our history is a slice of messages. It is runtime state, not a persistent memory system. Every subsequent model request includes the accumulated history.

The loop has no independent planner. The model chooses the next action, and the harness controls how that action is executed.

## 5. Making the Agent Loop Bounded

So far, the model decides whether to answer or request another tool. But should the harness always let it continue?

A useful agent loop needs both a normal stopping condition and limits that prevent it from running indefinitely.

### 5.1. Normal termination

When the model returns a nonempty answer without any further tool calls, our agent ends the run.

```go
if len(reply.ToolCalls) == 0 {
    if strings.TrimSpace(reply.Content) == "" {
        return "", errors.New("empty final response")
    }
    return reply.Content, nil
}
```

This is a protocol-level stopping condition, not proof that the user's goal has been achieved. For example, a coding agent might claim that it has modified a file without actually doing so. Tasks with independently verifiable outcomes need additional completion checks.

### 5.2. Maximum iterations

What if the model never returns a final answer? It might repeatedly request the same incident record without making progress.

An unbounded loop would keep consuming time and tokens. Instead, we limit the number of model invocations:

```go
for step := 1; step <= a.MaxSteps; step++ {
    // Invoke the model and process its response.
}
```

One subtle question is what to do when the last permitted model invocation requests a tool.

Suppose the budget is three model calls:

| Step | Model response | Harness action |
| --- | --- | --- |
| 1 | Request an incident record | Execute the tool and append its result |
| 2 | Request a related metric | Execute the tool and append its result |
| 3 | Request another tool | Stop: model-call budget exhausted |

There is no fourth model invocation available to process another observation. We therefore choose not to execute the last tool request.

```go
if step == a.MaxSteps {
    return "", ErrBudget
}
```

This check comes after normal termination, so the model can still return a final answer on its last permitted invocation.

This is a deliberate design choice, not a universal rule. Another harness could execute the tool and preserve its result for a later run. Avoiding the extra execution is particularly useful once tools have external side effects.

### 5.3. Timeout and cancellation

An iteration limit controls how many times we call the model, not how long each call takes. Even a single network request could hang.

The CLI therefore creates a context with a deadline:

```go
ctx, cancel := context.WithTimeout(ctx, *timeout)
defer cancel()
```

The default is eight model calls and a total deadline of 60 seconds. The context is passed to the model adapter and tool handlers. The CLI also listens for Ctrl+C to request cancellation.

Cancellation is cooperative: the HTTP request and tool handlers must respect the context. It does not automatically undo an action that has already taken effect.

### 5.4. Handling failures

Not every error should terminate the entire run.

For example, if the model requests `read_incident("demo-99")` and the record does not exist, the harness can return the error as an observation:

```text
error: incident not found
```

The model can then try another available action or explain that the requested information is unavailable.

| Failure | Behavior in Tiny Agent |
| --- | --- |
| Unknown tool, invalid arguments, or missing record | Return an error observation to the model |
| Model request failure or invalid protocol response | Stop the run and return an error |
| Deadline exceeded or cancellation | Stop the run and return an error |
| Model-call budget exhausted | Stop before executing further tools |

We deliberately leave automatic retries, recovery and more sophisticated execution budgets for later articles.

The important distinction is that the model decides whether it wants to continue, while the harness decides whether it is allowed to continue.

## 6. Experiments: When the Agent Loop Meets Reality

The loop looks straightforward on paper. But does a working loop actually complete the user's task?

I ran two experiments against a real LLM API using the same Go implementation and the same synthetic incident data. The only intentional change between the two runs was the user prompt. The traces below are taken from the local CLI output, with call IDs omitted for readability.

### 6.1. Expected execution

Our task is to investigate incident demo-42, report its impact and unknowns, and look up its related metric.

I expected the model to discover the metric name from the incident record before requesting the metric itself:

| Model invocation | Proposed action | Expected observation |
| --- | --- | --- |
| 1 | read_incident(demo-42) | Checkout failures; related metric checkout_errors |
| 2 | read_metric(checkout_errors) | 120 failed requests in five minutes; unique users unknown |
| 3 | Return answer | No further tool call |

The important detail is that the second tool's input depends on the first tool's output. The metric name is not present in the user's original request.

### 6.2. Experiment A: A failed investigation

I started with a natural user request, without specifying which tools to use or in what order.

```bash
go run ./cmd/tiny-agent -debug \
  "Investigate demo-42. Report the impact \
and unknowns. Look up its related metric."
```

The actual execution was different from what I expected. The following is an abridged trace, retaining the actual arguments and observations:

```text
step 1: model
step 1: tool calls=2

tool: read_incident
  arguments={"id": "demo-42"}
  observation="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."

tool: read_metric
  arguments={"name": "demo-42"}
  observation="error: metric not found"

step 2: model
step 2: tool calls=0
```

The model correctly reported the checkout failures and the unknown number of affected users, but it did not retrieve the metric value. Its final answer stated:

> The related metric is identified as `checkout_errors`, however, there was an issue retrieving specific data regarding this metric (error: metric not found).

The harness completed normally, but the investigation was incomplete.

### 6.3. Understanding tool dependencies

Why did this happen?

The model generated both tool calls in its first response. It passed the incident ID, demo-42, as the metric name. At that point it had not seen the incident record, which contained the actual metric name, checkout_errors.

Even though the Go executor runs tools sequentially, their arguments were already generated before either tool ran. Executing the incident lookup first does not automatically update the arguments of the second tool.

**Sequential tool execution is not the same as dependency-aware tool calling.**

There was also a second opportunity to recover. By the next model invocation, the history contained both the correct metric name and the failed metric lookup. The model could have issued another tool call with the corrected argument, but instead returned a final answer.

This exposes two distinct problems: choosing actions before their prerequisites are available, and recovering from failed actions. Neither is solved merely by having a loop.

### 6.4. Experiment B: Explicit instructions

For the second experiment, I kept the implementation unchanged and made the dependency explicit in the user prompt.

```bash
go run ./cmd/tiny-agent -debug \
  "First call read_incident for demo-42. \
Wait for its result. \
Then extract the related metric name \
from the result and call read_metric. \
Finally, report the impact and unknowns."
```

The resulting execution followed the expected feedback loop:

```text
step 1: model
step 1: tool calls=1
tool: read_incident
  arguments={"id":"demo-42"}
  observation="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."

step 2: model
step 2: tool calls=1
tool: read_metric
  arguments={"name":"checkout_errors"}
  observation="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."

step 3: model
step 3: tool calls=0
```

The model reported 120 failed checkout requests in the last five minutes and correctly stated that the number of affected users remained unknown.

![Comparison of the failed and successful investigations](assets/01-experiment-comparison.svg)

*Figure 4. Two observed execution paths using the same harness. The first run requests both tools in a single model response; the second uses the first observation to determine the next tool's argument.*

### 6.5. What we learned

| Measurement | Experiment A | Experiment B |
| --- | ---: | ---: |
| Model invocations | 2 | 3 |
| Tool executions | 2 | 2 |
| Tool errors | 1 | 0 |
| Correct metric retrieved | No | Yes |
| Investigation complete | No | Yes |

These are individual observed runs, not a benchmark or a guarantee that the revised prompt will always succeed. The exact model identifier and sampling configuration were not recorded here. To reproduce the exercises and record your own results, follow the [hands-on workshop](../workshops/01-agent-loop.md).

The experiment demonstrates the core feedback mechanism: a model can use a tool observation to decide what to do next. It also shows that a valid final response is not sufficient evidence of task completion.

There is a usability problem with Experiment B, however. A normal user should not need to know the names of our tools, their parameters, or their dependencies. The user should be able to describe the goal rather than supply the execution plan.

Possible improvements include clearer tool descriptions, system-level instructions about dependencies and error recovery, limiting tool calls per model response, and explicit dependency or completion checks in the harness. These are alternatives to investigate, not changes implemented in this experiment.

For now, I will keep the execution logic unchanged. The purpose of this first article is to understand the loop and discover its limitations, not to solve every problem it exposes.

**A working agent loop is necessary, but not sufficient, for a reliable agent.**

This gives us a concrete starting point for the next article: how should we design a tool system so that the model can use tools correctly without requiring the user to understand the implementation?

## 7. Testing a Non-deterministic System

The experiments in Section 6 raise another engineering question: how do we test a system whose decisions are made by a model that may return different responses to the same input?

We need to distinguish the correctness of the harness from the quality of the agent's decisions.

### 7.1. Separate the model from the harness

Earlier, we introduced a small model interface:

```go
type Model interface {
    Generate(context.Context, []Message, []Tool) (Message, error)
}
```

This boundary is useful not only for replacing the model provider, but also for testability. We can substitute a scripted model that returns known responses and then verify how the harness reacts.

![Testing the harness with a scripted model and observing agent behavior with a real model](assets/01-testing-harness.svg)

*Figure 5. Separating deterministic harness tests from live model experiments.*

### 7.2. Testing deterministic behavior

The [test suite](../internal/agent/agent_test.go) uses a scripted model instead of making external API requests.

| Test | What it verifies |
| --- | --- |
| `TestDirect` | A final answer without tool calls ends the run. |
| `TestLoop` | Tool observations are passed to subsequent model calls with matching call IDs. |
| `TestBudgetSkipsFinalTool` | A tool requested on the final allowed model call is not executed. |
| `TestToolFailure` | A missing record is returned to the model as an error observation. |
| `TestCancelled` | An already-canceled context prevents the model from being called. |
| `TestModelFailure` | A model failure terminates the run and propagates the error. |

These tests do not require an API key. They check how our Go code handles specific model responses, rather than whether a real model will choose those responses.

```bash
go fmt ./...
go test -v ./...
go vet ./...
```

The project author confirmed that local validation passed. These checks establish the tested harness behavior, not the reliability of every possible model response.

### 7.3. Testing actual agent behavior

A scripted model cannot tell us whether a real model will choose the correct tool, produce valid arguments, recover from errors, or recognize that a task is incomplete.

That is why the live experiments in Section 6 matter.

| | Unit tests | Live experiments |
| --- | --- | --- |
| Primary focus | Harness behavior | Model and harness working together |
| Model responses | Scripted | Dynamically generated |
| Reproducibility | High | May vary between runs |
| API credentials | Not required | Required |
| Evidence of task quality | Limited | Observed outcomes against task expectations |

In Experiment A, the harness executed both requested tools, passed their observations back to the model, and terminated normally. Yet the investigation did not retrieve the requested metric.

Even if all six unit tests pass, that failure can still occur. The tests verify particular control-flow properties; they do not guarantee that the model will make useful decisions.

Live experiments can reveal these problems, but individual successful runs are not a systematic evaluation. Later, we can build a collection of tasks with explicit success criteria and measure how often the agent completes them.

For debugging the current demo, the optional `-debug` flag exposes tool arguments and observations. Enable it only with non-sensitive data.

**Testing the harness and evaluating the agent are two different problems.**

## 8. From a Tiny Agent to an Agent Harness

At this point, our agent consists of a small loop, a model client, a registry of read-only tools, and an in-memory message history. The loop also enforces a model-call budget and checks for cancellation; the CLI supplies a deadline.

![The current architecture of Tiny Agent](assets/01-current-architecture.svg)

*Figure 6. The current architecture. These are logical responsibilities within the minimal implementation, not independent services.*

This is already enough to demonstrate the feedback loop. But each simplification introduces a question worth investigating.

| Current implementation | Engineering question | Later article |
| --- | --- | --- |
| A simple tool registry | How should tools describe their arguments, dependencies, and failures? | Tool System |
| Append every message to history | How do we keep the context within the model's token budget? | Context Management |
| A synchronous run with cancellation | How can users redirect the agent while it is running? | Steering & Interruptions |
| Execute registered tools directly | Who authorizes an action, and how do we enforce that decision? | Permission & Security |
| Keep execution state in memory | How can an interrupted run resume without repeating side effects? | Session & State Management |
| Start each run with fresh history | What should the agent remember across sessions? | Memory Lifecycle |
| No reusable learned procedures | How can successful approaches become reusable skills? | Skills & Learning |
| One agent loop | When should work be delegated to another agent? | Subagents & Delegation |
| Basic execution traces | How do we measure failures, task quality, latency, and cost? | Reliability & Observability |

These are questions for future stages, not features we need to implement today. Our fixed, read-only tools deliberately avoid arbitrary shell execution and external side effects; the current registry is not a general permission or sandbox system.

We started with a single LLM invocation, introduced tool calling, and gradually arrived at a bounded agent loop.

The implementation is small, but the experiments have already exposed several engineering problems: tool dependencies, error recovery, and the difference between terminating a run and completing a task.

These problems are not necessarily solved by adding more iterations or using a more capable model. They also require better engineering around the model.

For now, we will keep our agent small.

In the next article, we will revisit the tool system, starting with the problem we encountered in our first experiment: how can an agent use tools correctly without requiring the user to understand how those tools work?

Building an AI agent is not just an AI problem. It is a systems engineering problem.

## References and further reading

- [Hands-on workshop](../workshops/01-agent-loop.md)
- [Implementation](../internal/agent/agent.go)
- [Phase 1 behavior specification](../docs/specs/001-agent-loop.md)
- [OpenAI function calling guide](https://platform.openai.com/docs/guides/function-calling)
- [Go context package](https://pkg.go.dev/context)
- [Original Chinese research draft](../docs/research/01-agent-loop-draft-zh.md)
