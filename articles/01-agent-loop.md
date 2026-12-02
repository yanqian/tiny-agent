# Designing a Tiny Agent from Scratch — Part 1: The Agent Loop

Building an AI agent is surprisingly easy. Building one that is reliable, controllable, and extensible is a different engineering problem.

As a backend engineer, I want to understand the software around the model rather than start with a framework. How does an agent decide when to stop? What happens when its context grows? Who decides whether a proposed action is allowed?

These are familiar systems engineering questions. This series starts with a small Go implementation and introduces new components only when we encounter problems that require them.

> This is a first implementation draft. The execution trace below is illustrative; automated tests are included but their execution and a live model experiment have not yet been verified.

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

There are no tools and no agent loop here. For many tasks, this is all we need.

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

A fixed sequence no longer fits. We need a way to repeat the decision-and-observation cycle.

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

The full code also checks cancellation, validates assistant responses and tool call IDs, and handles tool failures.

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

## 6. A small experiment

The following is an illustrative trace, not a captured live-model response.

| Model invocation | Proposed action | Observation |
| --- | --- | --- |
| 1 | read_incident(demo-42) | Checkout failures; related metric checkout_errors |
| 2 | read_metric(checkout_errors) | 120 failed requests in five minutes; unique users unknown |
| 3 | Return answer | No further tool call |

A suitable answer would explain that some checkout attempts failed, report the 120 failed requests, and explicitly distinguish that number from the count of affected users.

The exact tool sequence is not guaranteed for a real model. It could request multiple tools together, answer earlier, or fail to produce a useful response. That is why the deterministic test and the live experiment serve different purposes.

To run the live experiment with a model that supports Chat Completions tool calling:

```bash
export OPENAI_MODEL=your-tool-capable-model
# Supply OPENAI_API_KEY securely through your environment.
go run ./cmd/tiny-agent -steps 8 -timeout 60s \
  "Investigate demo-42. Report impact and unknowns. Look up its related metric."
```

The CLI prints step numbers and tool names to stderr and the final answer to stdout. It deliberately does not log credentials or message contents.

## 7. Testing the harness

The [test suite](../internal/agent/agent_test.go) substitutes a scripted model for the real API. This isolates the control flow from model variability.

It checks direct answers, a multi-tool sequence with correlated observations, missing records, model failures, cancellation and exhaustion of the model-call budget. In particular, the budget test checks that the last requested tool is not executed.

```bash
go fmt ./...
go test ./...
go vet ./...
```

These are the validation commands, not a claim that they have already passed. A live experiment additionally requires credentials and a compatible model.

## 8. What is still missing?

The implementation makes several trade-offs. Tools execute sequentially to simplify ordering and failure handling. History is kept entirely in memory. There is no persistent session or general authorization policy. The fixed, read-only demo registry deliberately avoids arbitrary shell commands and external side effects.

As the agent grows, these simplifications become engineering problems:

- How do we register and validate a larger set of tools?
- What happens when the message history exceeds the context window?
- How can a user change the task while the model is running?
- How should permission checks and human approvals work?
- How can we recover after a process crash without repeating a side effect?
- What information should survive across sessions?

We do not need to solve all of these problems today. A tiny agent is useful precisely because it gives us a small system in which we can investigate each problem independently.

In the next article, we will focus on the tool system: how to define, register, validate and execute tools reliably.

Building an AI agent is not just an AI problem. It is a systems engineering problem.

## References and further reading

- [Implementation](../internal/agent/agent.go)
- [Phase 1 behavior specification](../docs/specs/001-agent-loop.md)
- [OpenAI function calling guide](https://platform.openai.com/docs/guides/function-calling)
- [Go context package](https://pkg.go.dev/context)
- [Original Chinese research draft](../docs/research/01-agent-loop-draft-zh.md)
