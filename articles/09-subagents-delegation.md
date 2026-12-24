# Designing a Tiny Agent from Scratch — Part 9: Subagents & Delegation

English · [简体中文](zh-CN/09-subagents-delegation.md)

In [Part 8](08-skills-learning.md), we gave the agent reusable methods for completing tasks. The same Agent Loop still performs all the work.

Consider a larger investigation. We might want to inspect several incidents, review their metrics and combine the findings into a report. A single agent can do all of this, but each intermediate interaction becomes part of its History.

What if the agent could delegate a piece of work and receive the result instead?

**How can an agent delegate work without building another execution engine?**

## 1. A Subagent Is Another Agent Loop

An ordinary tool performs an operation. For example, `read_incident` returns an incident record.

A subagent can perform a task that requires several decisions: read the incident, decide which metric to retrieve, interpret the evidence and produce an answer.

| | Ordinary tool | Subagent |
| --- | --- | --- |
| Input | Operation arguments | A self-contained task |
| Execution | A handler | Another Agent Loop |
| Output | An observation | An answer and evidence |

There is no need to create a different kind of agent or give it a predefined role. We create a fresh instance of the Agent we already have.

The difference is the execution boundary: the child has its own History, Run State and Task budget. The parent receives a result rather than every intermediate message.

This is useful when a subtask can be described independently. If the original task is simple or tightly coupled, running everything in one loop may be easier and cheaper.

## 2. Delegate Through the Tool System

We introduce an opt-in tool:

```text
delegate_task(task)
```

The model supplies the task, including the information the child needs. The harness builds a restricted child Agent and calls the existing `RunWithState` method. When the child finishes, the handler returns an ordinary observation to the parent.

![Parent and child use the same Agent Loop implementation with separate Histories](assets/09-delegation.svg)

We deliberately do not copy part of the parent's History. For example, if the child needs to investigate `demo-42`, its task must contain that incident ID. It starts with the normal system prompt and the supplied task as the user message.

There is no inherited Session, Memory, loaded Skill, checkpoint, approval grant or interactive queue. The child may use the same model and Context Manager configuration, but its execution state is independent.

The caller controls what the child can do. For now, it only receives the registered read-only `read_incident` and `read_metric` tools. Each call still goes through its own Runtime and the current permission policy. Delegation itself cannot grant permission to another tool.

## 3. Return Evidence, Not Just an Answer

We asked the parent to delegate the investigation of `demo-42`. The child read the incident and its related metric, then returned a natural-language report.

Although the child used the correct metric identifier, `checkout_errors`, its report described it as "Checkout errors". The parent then called `read_metric` using that phrase, and the lookup failed.

The final report was correct, but the parent had lost an exact identifier and performed unnecessary work.

Instead of asking the child to produce another summary, we can preserve the original observations from its History. The harness now returns two fields:

- `answer`: the child's final answer.
- `evidence`: the original tool names, arguments and observations.

For example, the metric portion of a result looks like this (abridged):

```json
{
  "answer": "The affected user count is unknown.",
  "evidence": [
    {
      "tool": "read_metric",
      "arguments": "{\"name\":\"checkout_errors\"}",
      "observation": "120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
    }
  ]
}
```

The harness extracts the evidence from the recorded tool calls and their matching observations. Arguments remain strings containing the original JSON text. Failed tool observations are preserved as well. No additional model call is needed.

The result is still one ordinary observation in the parent's History. It does not copy the child's entire conversation. The tool description encourages the parent to use sufficient existing evidence before looking up more information.

We repeated the original experiment:

| | Direct investigation (earlier run) | Initial delegation | Delegation with evidence |
| --- | ---: | ---: | ---: |
| Parent model calls | 3 | 3 | 2 |
| Child model calls | 0 | 3 | 3 |
| Total model calls | 3 | 6 | 5 |
| Extra failed parent lookups | 0 | 1 | 0 |

The second delegation returned the exact recorded observations, and the parent completed its report without another lookup. This is a successful retest of the handoff, not a guarantee that the model will always avoid redundant work. The child also happened to preserve the identifier in its answer this time.

Notice that even the corrected delegation takes more calls than the direct investigation. Isolation reduces the need to carry intermediate messages into the parent's History, but there is additional coordination and possibly more input text from the evidence.

## 4. Run Independent Tasks in Parallel

Synchronous delegation gives us an isolated execution boundary, but the parent still waits for each child before continuing.

If the tasks are independent, it can be useful to run them concurrently. We add another tool:

```text
delegate_tasks(tasks)
```

For example, the user supplies both the incident ID and metric name, allowing one child to read the incident and the other to read the metric independently.

The model supplies two to four task strings. The harness allocates a budget to each child, starts one goroutine per task, and waits for all of them using a `sync.WaitGroup`. It returns one array of results in the original task order, even if the children finish in a different order.

This is an explicit batch operation. We do not change ordinary tool dispatch to run all tool calls concurrently.

### Share a budget without sharing a counter

Each child needs a limit, but giving each one the parent's entire remaining budget would allow the total to exceed the parent's limit.

Instead, reserve one model call for the parent to process the results. Divide the remaining calls equally among the children, with a maximum of four calls per child.

```go
childBudget := min(4, (remaining - 1) / numberOfChildren)
```

Single delegation uses the same reservation and four-call cap. Integer division leaves any remainder with the parent. If the budget is insufficient to give every child at least one call, we reject the batch before execution.

Every child counts its own model calls. Only after all children finish does the parent add their actual usage to its budget. An ordinary child failure returns an error for that task; it does not discard successful results from other children. Failed attempts still consume budget. Unused allocations become available to the parent again.

![Static allocation, parallel child execution and actual model-call settlement](assets/09-parallel-delegation.svg)

## 5. Does Parallel Delegation Work?

We asked the agent to run the two independent tasks in one batch with a total budget of eight model calls.

The trace shows both children starting before either finishes. One reads the incident, the other reads the metric. They each complete in two model calls, and the parent receives their results together.

| | Model calls |
| --- | ---: |
| Parent selects the batch | 1 |
| Child 1 reads and summarizes incident | 2 |
| Child 2 reads and explains metric | 2 |
| Parent produces final report | 1 |
| **Total** | **6** |
| **Remaining** | **2** |

At batch return, the recorded counter is `parent_model_calls=5 remaining=3`. This is the total charged to the parent task so far, including the four child calls, not five calls made by the parent model itself.

The final report correctly distinguishes 120 failed requests in five minutes from an unknown affected-user count. The parent does not repeat the lookups.

This experiment demonstrates concurrent execution, shared budget accounting and result aggregation. We have not measured whether this approach saves time or tokens. For this small task, delegation adds calls; its value is the independent execution boundary.

## 6. Keep the Execution Boundary Small

Delegation does not introduce a new permission or recovery system. The parent still uses the existing Agent Loop and Tool Runtime.

- **Permission:** children only receive the fixed read-only subset of tools, subject to the current base policy. No inherited interactive approvals or recursive delegation.
- **Cancellation:** the children share the parent deadline and cancellation signal. The parent waits for them to exit and settles their calls. Steering and follow-up instructions keep their existing safe points.
- **Failure:** a batch can report successful and failed tasks together. We do not automatically retry a failed child or return its incomplete evidence.
- **Persistence:** only the ordinary parent observation and settled budget enter the parent checkpoint. Children have no separate persisted state. A pending delegation is not safe to replay because its previous model usage may be unknown.

Static allocation is deliberately simple: a child cannot borrow an unused allocation from another child during execution, and the parent waits for the slowest one. The shared model, read handlers and context estimators must support concurrent use. Our CLI serializes shared tokenizer access and batch trace callbacks.

The [research notes](../docs/research/09-subagents-delegation.md) preserve the failed lookup, corrected run and batch trace. Scripted tests cover overlapping execution, isolation, budget exhaustion, permission, cancellation, partial failure and replay rejection. The author confirmed the local Go checks; the tests do not establish general model reliability.

## 7. The Current Architecture

![Tiny Agent Part 9: a delegation handler starts another instance of the existing Agent Loop](assets/09-current-architecture.svg)

We have added two tools and a small amount of coordination code, not an Agent Manager. The child uses the same Agent Loop, Context Manager and Runtime implementation as the parent, with independent state and a restricted configuration.

The next question is how to observe and evaluate these executions, especially when the model or a tool behaves unexpectedly.

The next planned topic is **Reliability & Observability**.

---

Implementation: [delegation tools](../internal/tool/delegate.go) · [child execution and result aggregation](../internal/agent/delegate.go) · [batch tests](../internal/agent/delegate_batch_test.go) · [Workshop 09](../workshops/09-subagents-delegation.md) · [research notes](../docs/research/09-subagents-delegation.md) · [specification](../docs/specs/009-subagents-delegation.md) · [design decisions](../docs/decisions/009-subagents-delegation.md)
