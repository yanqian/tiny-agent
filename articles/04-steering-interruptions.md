# Designing a Tiny Agent from Scratch — Part 4: Steering & Interruptions

English · [简体中文](zh-CN/04-steering-interruptions.md)

In [Part 3](03-context-management.md), we separated the original message history from the context sent to the model. The agent could manage a growing history, but the user could still provide input only before the run started.

What if the user changes their mind while a tool is running? What if they want to queue another task rather than interrupt the current one?

**An interactive agent needs an explicit policy for when new input becomes part of execution.**

## 1. Two Queues, Different Consumption Points

Imagine asking an agent to investigate an incident. While it is working, you might send one of three messages:

- **Steering:** "Do not read the metric. Report only the incident information."
- **Follow-up:** "When you finish, summarize the findings in Chinese."
- **Cancellation:** "Stop."

Steering changes the current task. Follow-up schedules another task after the current one completes. Cancellation attempts to stop execution rather than change the model's instructions.

![Explicit input routing and consumption points](assets/04-input-routing.svg)

The difference between the two queues is not their data structure, but when the messages are consumed. We use explicit CLI commands rather than asking a model to classify the user's intent. Each queue is a mutex-protected FIFO. The input reader can submit concurrently, but only the agent loop mutates message history.

A successful submission means the message was queued, not that it has already been applied or will necessarily survive a failed run.

## 2. Steering at Safe Points

It is tempting to drain the steering queue immediately before every model call. That is not enough.

A single model response can contain multiple tool calls. A new instruction might arrive during the first tool, when the remaining calls still reflect the old plan.

We check for steering before constructing context, again before main inference (context construction can itself invoke a model), before each tool dispatch, and before accepting a final answer.

The currently running tool is allowed to finish. When steering is observed at a dispatch boundary, we conservatively skip every remaining call in that batch and ask the model to reconsider. The harness does not try to infer which old calls are still appropriate.

![Complete the tool protocol before injecting steering](assets/04-steering-batch.svg)

Part 3 established that a tool-call batch and its matching results form an indivisible interaction. Simply inserting a user message halfway through the batch would break that invariant. We instead produce a correlated tool observation for each skipped call:

```json
{
  "status": "skipped",
  "reason": "USER_STEERING",
  "message": "Tool was not executed because a new user instruction arrived."
}
```

Each observation carries the original call ID. After the batch is complete, we append the new user messages in FIFO order. With full history, the next inference sees both the executed results and the skipped calls; bounded selection still preserves whole tool groups.

In a live run, the model requested read_incident and read_metric together. While the incident tool was running, we submitted the instruction not to read the metric. The incident result was preserved, the metric call was skipped, and the final answer contained only incident information.

Interestingly, the model called read_incident again before answering, even though its previous observation was still present in full history. No context selection or compaction was enabled. Retaining information is not the same as using it efficiently. We do not automatically deduplicate tool calls: repeated reads can be legitimate.

Steering is not immediate preemption. An instruction arriving after a tool's last queue check cannot prevent that dispatch. Nor does a skipped call forbid the model from requesting it again. Enforcing such a prohibition belongs to permission management, not steering.

## 3. User Instructions Are Not Tool Observations

Our previous Context Manager pinned the initial system and user messages and selected recent complete tool groups. Steering introduces additional user messages throughout history.

Dropping an old tool observation may lose evidence. Dropping a user instruction may lose a constraint that is still relevant to execution.

We therefore pin every user message verbatim, preserving its relative position in the selected history. Sliding window may omit older tool groups and assistant messages. Compaction summarizes older non-user evidence, with the instructions supplied separately to the summarizer. The actual instructions remain user messages, not a summary.

![Sliding window and compaction both preserve steering instructions](assets/04-pinned-instructions.svg)

In this example, both strategies keep S1 and S2 and the newest tool group G3. Sliding window omits G1 and G2; compaction replaces their evidence with a summary at the original-history boundary before G3. The original history is unchanged.

The selection rule remains small:

```go
for i, message := range history {
    if i == 0 || message.Role == "user" || i >= start {
        selected = append(selected, message)
    }
}
```

If mandatory input cannot fit, the agent fails explicitly rather than silently dropping instructions. This policy can itself increase the fixed input over a long run. We leave instruction consolidation and conflict resolution for later research. Preserving an instruction does not guarantee the model will obey it.

Two live runs with compaction enabled used estimated budgets of 450 and 355 tokens. Both retained the steering instruction and produced Chinese answers distinguishing failed requests from affected users. At 355, compaction actually ran, but the answer lost some incident details. **Preserving instructions does not guarantee preserving facts or completing the task.** The [comparison](../docs/research/04-steering-interruptions.md#steering-with-compaction) records the estimates and usage.

In another run, steering arrived during compaction. The compacted context fit the 325-token budget with only three estimated tokens to spare. The new instruction invalidated that fit. The agent rebuilt context and returned a budget error before main inference, instead of dropping the instruction or sending stale context. A context that fits now may not fit after new input arrives. See the [failure trace](../docs/research/04-steering-interruptions.md#steering-arriving-during-compaction).

## 4. One Run, Multiple Tasks

Follow-up requires a different lifecycle. The next task often depends on information from the previous one, so starting an entirely fresh agent invocation would lose useful history.

![Outer task loop and inner execution loop](assets/04-double-loop.svg)

We add an outer loop around the existing inference-and-tool loop. History, tool runtime, compaction state and the run deadline survive task transitions. Each task receives a fresh model-call budget; steering continues within the current budget.

At a candidate final answer, the harness makes one decision:

1. If steering is pending, append it and continue the current task.
2. Otherwise, commit the answer and start the oldest pending follow-up, if any.
3. Otherwise, commit the answer, close admission to both queues and exit.

Checking the queues separately and then exiting would create a race: a producer could submit between the empty checks and closure. We hold the queue locks in a fixed order while making the transition. The diagram shows the logical flow; the steering decision, follow-up selection and admission closure are atomic, before the completion callback. New input after a task transition belongs to the next task. A normal exit either consumes accepted input or rejects new submissions as closed; failures can leave accepted input unprocessed.

The optional OnTaskComplete callback publishes each committed answer before the next task runs. It is synchronous and runs outside queue locks. A superseded candidate answer does not trigger it.

In the live follow-up experiment, the initial investigation took three model calls and two tools. The queued Chinese summary took one additional model call and no tools. Both answers were emitted, and the second task used the previous findings.

There is no persistent session or idle waiting in this implementation. A run exits when both queues are empty at completion.

## 5. Cancellation Is Not Rollback

Cancellation is already supported by Go's context.Context. We propagate one caller-owned context through main inference, auxiliary compaction and tool execution.

In a live cancellation run, we cancelled during a synthetic tool's artificial delay. The run returned context canceled without a tool observation or another dispatch. The trace demonstrates propagation through that execution path, not a measured cancellation latency or cancellation of remote inference.

Cancellation is cooperative. A handler may ignore the signal, and an external effect may already have occurred. Our deterministic tests include a noncooperative handler that commits a simulated effect even though the run reports cancellation. Cancelling a request cannot promise to undo its effects.

We also tested in-flight HTTP client cancellation and concurrent admission at successful exit. The author ran the latter race-detector test 100 times, with 50 trials per invocation: 5,000 trials passed. This is evidence for the tested interleavings, not proof of all possible schedules.

## 6. The Current Architecture

![Tiny Agent Part 4 architecture](assets/04-current-architecture.svg)

The Agent Loop remains the coordinator. An optional interactive CLI submits to the two queues or cancels the shared run context. The outer loop owns task transitions, the inner loop owns inference and dispatch, and Context Manager preserves user instructions across context selection.

The six live traces are individual demonstrations, not a statistical evaluation. The three compaction-enabled traces record the model snapshot and token usage; the initial three do not. Precise timing was not recorded. Full history and noninteractive execution remain the defaults.

In Part 5, we will distinguish a user's steering instruction from an enforceable permission: who decides whether an operation is allowed, and where the harness must enforce that decision.

---

Implementation: [agent loop](../internal/agent/agent.go) · [steering](../internal/agent/steering.go) · [follow-up](../internal/agent/followup.go) · [workshop](../workshops/04-steering-interruptions.md) · [research notes](../docs/research/04-steering-interruptions.md) · [specification](../docs/specs/004-steering-interruptions.md)
