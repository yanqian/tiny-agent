# Designing a Tiny Agent from Scratch — Part 3: Context Management

English · [简体中文](zh-CN/03-context-management.md)

In [Part 2](02-tool-system.md), we built a tool system that separates tool definitions from execution. Every model reply and tool result was appended to the message history. The next model call received that entire history.

This works for short tasks. What happens when an agent needs to keep working within a limited context window?

**Context management is an information management problem under a token constraint.**

## 1. The Growing Context

Our original agent sends its complete history on every iteration:

```go
response, err := a.Model.Generate(ctx, history, definitions)
```

The system prompt, user goal and tool definitions are included in every request. Each completed tool interaction adds more messages.

![Full history grows while a bounded context selects recent information](assets/03-context-growth.svg)

In a real investigation using gpt-4o-mini-2024-07-18, the three requests consumed 223, 270 and 316 input tokens respectively.

If each iteration adds a fixed amount of information, input size grows linearly with the number of model calls, while cumulative input grows quadratically. A fixed-size working context can make cumulative input grow linearly **if the number of calls remains the same**. This is a simplified model, not a prediction of actual billing.

We therefore separate two concepts:

- **History:** the original messages produced during a run.
- **Context:** the selected messages sent to the model for its next inference.

The history stays in memory. We do not need a database or a long-term memory system to make this distinction.

## 2. A Budget Before the Request

The API reports actual token usage after inference. But the harness needs to decide what fits before sending the request.

We use a local tokenizer to estimate input size, including the system prompt, user goal, tool definitions and selected history. The API's actual usage remains available for observation.

Counting the JSON representation of messages and tool definitions turned out to be a poor approximation in our small experiment. Counting individual fields and omitting correlation IDs from the estimate gave a closer result. The IDs themselves remain unchanged in the actual request.

On one three-call trace, the JSON estimate was 1,133 tokens, the field-based estimate without IDs was 885, and the API reported 809. This does not prove how the provider encodes IDs, nor guarantee that our estimate is always conservative. The [research notes](../docs/research/03-context-management.md) contain the detailed comparisons.

We deliberately choose a configurable estimated-input budget instead of trying to reconstruct the provider's accounting or maintain a usage-calibration state. The caller must leave room for estimation error and model output.

## 3. Sliding Window — Preserve Complete Interactions

We cannot simply remove the oldest messages one by one. An assistant message may request multiple tools, and every corresponding tool result must remain associated with that message.

![An assistant tool-call batch and its results form one indivisible group](assets/03-interaction-groups.svg)

Our selection unit is a complete interaction group, represented as a range in the original history:

```go
type Group struct {
    Start int
    End   int // exclusive
}
```

The Context Manager validates the history, pins the system and user messages, and selects a contiguous suffix of complete groups, starting with the newest. It estimates candidate requests together with all tool definitions. If even the fixed input or newest group cannot fit, it returns an error.

The integration is small:

```go
messages := history
if a.Context != nil {
    messages, err = a.Context.Build(history, definitions)
    if err != nil {
        return "", err
    }
}

response, err := a.Model.Generate(ctx, messages, definitions)
```

This is the sliding-window path. Replies and tool results are still appended to the original history, not the selected slice.

### The missing information problem

We reuse the incident investigation from Part 2:

> Investigate demo-42. Report the impact and unknowns. Look up its related metric.

The incident observation says checkout requests are failing for some users, the affected-user count is unknown, and the related metric is checkout_errors. The metric observation reports 120 failed requests in five minutes.

With an estimated budget of 325 tokens, the fixed input and one interaction fit, but both complete interactions do not. Once the metric is retrieved, the incident group is excluded. When the model retrieves the incident again, the metric group is excluded.

![Sliding window alternates between two necessary observations](assets/03-semantic-loss.svg)

The request remains structurally valid and the estimate stays within budget. But the model repeats the two tool calls until its execution budget is exhausted.

**Protocol integrity is not semantic integrity.**

## 4. Compaction — Keep Information, Not Just Messages

Instead of dropping an old interaction entirely, we can replace it with a short summary of the evidence it contains.

![Rolling compaction retains an earlier summary and the latest raw interaction](assets/03-compaction.svg)

Our optional compaction strategy uses an auxiliary model call without tools. It takes the original goal, the previous summary, and older groups not yet compacted. It keeps the newest complete group unchanged.

The state belongs to one run:

```go
type CompactionState struct {
    Summary string
    Through int
}
```

Through is an exclusive offset into the original history. We advance it only when the new summary and remaining context fit the estimated budget. Already compacted raw groups are not submitted again. The original history is preserved.

The summary is an assistant data message, not a new system instruction. Compaction is attempted at most once per context build. If the resulting request still does not fit, the run stops with an explicit budget error.

At a budget of 310, the compacted request was estimated at 319 tokens and the run stopped. At 325, only about 30 estimated tokens remained for the summary and its framing.

The first summary retained the incident impact, unknown user count and metric name. The latest raw observation also contained the metric value. Yet the model called read_incident again instead of finishing. Later summaries lost the original impact description, and the final answer was incomplete.

These are two different problems: preserving facts and enabling the agent to resume its task. A factually adequate summary does not guarantee correct continuation. Explicit execution state may help, but we leave that design for later chapters. The [research notes](../docs/research/03-context-management.md#compaction-fidelity-and-continuation--follow-up-analysis-2026-12-03) record the evidence and open questions.

## 5. What Did We Actually Save?

We ran the same task with full history, sliding window and compaction. These are individual exploratory traces with the same model snapshot, not a statistical comparison. The 325-token threshold was chosen after observing the failed 310-token compaction run.

| Observed result | Full history | Sliding window | Compaction |
| --- | ---: | ---: | ---: |
| Estimated main input budget | Off | 325 | 325 |
| Main / auxiliary model calls | 3 / 0 | 8 / 0 | 5 / 3 |
| Executed tools | 2 | 7 | 4 |
| Peak actual main input | 316 | 270 | 299 |
| Total input tokens | 809 | 2,110 | 2,049 |
| Total output tokens | 111 | 128 | 192 |
| Final answer | Yes | No | Yes |
| Task information retained | Complete | Unfinished | Partial |

All observed cached-token counts were zero. The totals include auxiliary compaction requests.

### Why did a smaller context consume more tokens?

All three strategies repeatedly send the system prompt, user goal and tool definitions during the main agent loop. Those fixed inputs are not an extra cost unique to bounded context.

Sliding window sends less history in each request, but discarded information caused the model to repeat tool calls. Compaction preserved some of that information while adding separate summarization calls. Both strategies used more model calls overall, even though individual main requests became smaller after selection.

**A smaller context does not necessarily mean a cheaper agent run.**

The point of context management is to keep long tasks feasible within a finite window. Cost reduction is a possible benefit, not a guaranteed outcome.

## 6. The Current Architecture

![Tiny Agent Part 3 architecture](assets/03-current-architecture.svg)

The Agent Loop owns the original history, per-run compaction state and model-call budget. It obtains tool definitions from the Tool Runtime and passes them, together with history, to the Context Manager, which uses a local estimator to select messages. The loop sends the selected context and definitions to the LLM Client, receives a message and observed usage, dispatches tool calls through the runtime, and appends replies and observations to history. The diagram shows the main component relationships; intermediate returns and auxiliary inference are omitted. Compaction uses a model-call callback provided by the loop.

Main and auxiliary model calls share MaxSteps and the run timeout. The estimated context budget applies to main inference only; the auxiliary request is not constrained by that budget. This is a learning implementation, not a complete solution for arbitrarily large inputs.

Full history remains the default. Sliding window and compaction are opt-in, so readers can explore the trade-offs rather than assume compression always helps.

In Part 4, we will examine Steering and Interruptions: how new user input enters a running agent and where execution can safely stop.

---

Implementation: [context manager](../internal/contextmanager/) · [agent loop](../internal/agent/agent.go) · [workshop](../workshops/03-context-management.md) · [research notes](../docs/research/03-context-management.md) · [specification](../docs/specs/003-context-management.md)
