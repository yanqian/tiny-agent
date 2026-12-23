# Designing a Tiny Agent from Scratch — Part 6: Session & State Management

English · [简体中文](zh-CN/06-session-state-management.md)

In [Part 5](05-permission-security.md), we established that the model proposes actions, but the harness authorizes their execution.

So far, however, our agent has lived entirely inside a single process. When the process exits, its conversation history disappears. If it stops halfway through a task, the work already completed may also be lost.

But starting over is not always acceptable. What if the agent has already spent several minutes investigating an incident? What if it has already created a ticket?

**An agent task should not be tied to the lifetime of a process.**

## 1. Persisting a Conversation

Let's start with a simple example.

We ask our agent to investigate an incident, `demo-42`. It reads the incident, retrieves the related metric, and reports that 120 checkout requests failed in the last five minutes.

After the process exits, we start another instance and ask:

> How many requests failed?

The new instance cannot answer because it has no conversation history.

We can solve this by introducing a Session:

```go
type Session struct {
    ID      string
    History []llm.Message
}
```

A Session stores completed conversation history across multiple runs. We save it in a local JSON file, such as `.tiny-agent/sessions/demo-6a.json`.

![Two processes sharing a session](assets/06-session-continuity.svg)

In our experiment, the first run investigated the incident using two tool calls. The second run loaded the same session and answered the follow-up question without calling any tools.

| | First run | Second run |
| --- | ---: | ---: |
| Restored messages | 0 | 6 |
| New user messages | 1 | 1 |
| Model calls | 3 | 1 |
| Tool calls | 2 | 0 |
| Saved messages | 6 | 8 |

In this experiment, each model call adds one assistant message and each tool call adds one tool observation. The first run saves 1 user + 3 assistant + 2 tool messages = 6. The second restores 6 and adds 1 user + 1 assistant message = 8. The system prompt is supplied by the current run and is not saved in the Session.

Without the original session, the model could not determine the number of failed requests in our control runs.

We don't need a database or a memory retrieval system to achieve conversation continuity. For now, persisting the original message history is enough. The Context Manager introduced in Part 3 still determines which messages are sent to the model.

## 2. Why a Session Is Not Enough

A Session lets us start another run using our previous conversation. But what if the current task fails before it finishes?

Suppose the agent is allowed to make only two model calls. The first leads to `read_incident` and its observation. The second proposes `read_metric`, but the budget is exhausted before the metric tool is dispatched.

Should we save this history into the Session?

A Session represents completed conversation history. Saving a partially executed tool-call batch would break that contract, but discarding it would lose work already done.

Even if we kept the incomplete history, we would still need to know the task's status, its consumed budget, and its execution progress. Conversation history records what happened in the conversation. Execution state records where the task stopped.

We therefore need to maintain execution state separately from the Session.

This is why we separate three concepts:

| Concept | Responsibility |
| --- | --- |
| Session | Conversation continuity across runs |
| Run | The lifecycle of an agent execution |
| Task | A unit of work within a run |

![A session can be reused across runs, with tasks inside each run](assets/06-run-task-state.svg)

A Session can be reused across multiple Runs, and a Run may execute multiple Tasks through the follow-up mechanism introduced in Part 4. The Session is not a ledger of those Runs.

The Run maintains its own working history. Only when the entire Run succeeds do we commit that history to the Session.

At the same time, we make the execution state explicit:

```go
type TaskState struct {
    ID            int
    Status        ExecutionStatus
    MaxModelCalls int
    ModelCalls    int
    Step          int
}
```

The Run also tracks its identity, history, latest Task and context compaction state. Model calls, including compaction calls, consume the task budget; a Step is a loop iteration, not necessarily a single model call.

Initially, this state exists only in memory. We have made execution progress explicit, but we still cannot recover it if the process disappears.

## 3. Persisting Execution Progress

If we want to recover an interrupted Run, we need to persist its state before the process disappears.

But when should we save it?

Saving only after each Agent Loop iteration is not sufficient. An iteration may contain a model call followed by several tool calls, and a failure can occur anywhere between them.

Instead, we create checkpoints at operation boundaries.

![Checkpoint boundaries around model calls and tool dispatch](assets/06-checkpoint-boundaries.svg)

We save the execution state before each model or tool operation and again once its result has been accepted. The same boundaries apply to compaction model calls. The checkpoint contains the Run ID, current Task State, original history, execution phase, compaction state and the Tool Call ID when applicable.

We keep only the latest checkpoint for each Run in `.tiny-agent/checkpoints/<RunID>.json`. Checkpointing is opt-in, and a failed pre-operation write stops dispatch.

There is an important distinction between **Status** and **Phase**.

| Status | Phase |
| --- | --- |
| Lifecycle of the Run | Last attempted operation boundary |
| Running | ModelReturned |
| Failed | ToolExecuting |
| Completed | ModelReturned |

These are example combinations, not a fixed mapping. A failed Run may have stopped immediately after a model returned a tool call, or while dispatching that tool. Those are different recovery situations.

Similarly, a checkpoint marked `running` does not mean its original process is still alive. The process may have disappeared before it could update its status.

A checkpoint records what the agent knows about its execution progress. It does not necessarily record everything that happened.

## 4. Continue the Task, Instead of Starting Over

Let's return to the budget exhaustion example.

Our checkpoint contains the observation from `read_incident` and the pending `read_metric` call. We don't need another model invocation to decide what to do next. The model has already made that decision.

The harness finds the unobserved suffix of the latest tool-call batch directly from History by matching Tool Call IDs with their observations.

![Resume only the pending tool call and continue the existing loop](assets/06-resume-pending.svg)

There is another question: what happens to the execution budget?

If we reset the budget on every resume, a user could repeatedly resume a Run and bypass its original limits.

Instead, we preserve the consumed budget and allow the user to explicitly extend it.

```bash
go run ./cmd/tiny-agent -resume "$RUN_ID" -extra-steps 2 -debug
```

In our experiment:

| | Before recovery | After extension | After completion |
| --- | ---: | ---: | ---: |
| Maximum model calls | 2 | 4 | 4 |
| Consumed model calls | 2 | 2 | 3 |
| Remaining budget | 0 | 2 | 1 |

The recovered agent executed `read_metric`, made one additional model call, and completed the original Task. It did not execute `read_incident` again.

The Run ID and Task ID also remained unchanged.

We are not starting another task. We are continuing the original one.

## 5. When We Don't Know Whether a Tool Executed

The previous example stopped before the pending tool was dispatched.

But suppose the process disappears after saving a `tool_executing` checkpoint for `read_metric`. After restarting, the harness cannot determine whether the tool actually executed.

For our read-only demo tools, we allow another invocation when replay safety is explicitly declared in trusted tool configuration. Our Tool Registry therefore includes a `ReplaySafe` property.

In a second recovery experiment, the agent retried the pending metric query and completed the Task. It used one additional model call (2/8 to 3/8), without extra budget or a repeated incident query.

However, read-only does not mean the result will be identical. The world may have changed between the two calls.

More importantly, what if the tool creates something?

## 6. Recovering External Side Effects

Imagine we introduce a new tool: `create_ticket(title)`.

There are two possible failure scenarios: before the ticket is created, or after it is created but before the agent saves an observation.

![Two interruption windows with the same checkpoint and different external states](assets/06-side-effect-windows.svg)

A local checkpoint cannot distinguish these situations.

We could query the external service for an authoritative operation status, or stop and ask the user to resolve the uncertainty. Another approach is to retry the same operation using an **idempotency key**.

For a tool with a trusted `ExecuteWithKey` handler, the harness generates an opaque key before initial dispatch. It saves the key alongside the Tool Call ID in the `tool_executing` checkpoint, then passes it to the handler separately from the model's arguments. If the process disappears, the recovered agent uses the original key instead of generating a new one.

Replay safety belongs to a **specific invocation**, not just the tool. Even if `create_ticket` supports idempotency now, we cannot safely retry an earlier mutation dispatched without such a key. That recovery is refused. If a keyed handler returns an error, the harness preserves the in-flight checkpoint rather than turning an uncertain outcome into an observation that could lead the model to propose a new operation.

### The responsibility of the external service

Generating a key is not enough. The external service must honor it.

![The service creates the ticket once per key or returns the original result](assets/06-idempotent-service.svg)

For our experiment, we implement a synthetic ticket service using a separate JSON file, `.tiny-agent/tickets.json`. The key and ticket record are persisted together through one atomic file replacement. When the same key is received again with the same title, the service returns the original ticket without another write. A different title with the same key is rejected.

We deliberately terminate the agent at two different points.

**Experiment 1: Before the ticket is written.** The ticket store does not exist when the process exits. After recovery, the agent reuses the saved key and creates the missing ticket.

**Experiment 2: After the ticket is written, but before the observation is saved.** The ticket already exists when the process exits. After recovery, the agent sends the same request with the same key and receives the existing ticket ID.

| | Before-write exit | After-write exit |
| --- | --- | --- |
| Ticket exists at interruption | No | Yes |
| Original key reused | Yes | Yes |
| Recovery creates a ticket | Yes | No |
| Original Task completes | Yes | Yes |
| Consumed / maximum model calls | 1/8 → 2/8 | 1/8 → 2/8 |

In the second experiment, the ticket ID and the SHA-256 hash of the ticket store were identical before and after recovery. The store still contained only the two tickets from the two experiments.

The tool was dispatched again, but the business effect was not duplicated.

**We are not guaranteeing that a tool executes exactly once. We are preventing duplicate effects when the same invocation is retried against an idempotent service.**

This depends on the same request, service scope and retained key. If the model proposes a different logical tool call, it receives a new key, even when the arguments are identical. The local fixture assumes one sequential writer and does not model key expiry or power-loss durability.

## 7. The Current Architecture

![Tiny Agent Part 6 persistence and recovery architecture](assets/06-current-architecture.svg)

The Session stores completed conversation history. The Checkpoint Store records execution progress. The external service manages the idempotency of its own operations.

We deliberately avoid introducing a separate Resume Manager or workflow engine. Recovery reconstructs the original execution state and reuses the existing Agent Loop and Tool Runtime.

We also keep recovery deliberately limited:

- **Recovery scope:** Only selected unfinished tool calls can be resumed. Replay must be safe, and permission is checked again before execution.
- **Concurrency:** Recovery is manual. The original process must have stopped, and no other process should be writing the same state.
- **Consistency:** Agent state and external effects are saved separately. If an uncertain operation cannot be safely replayed, we stop for manual resolution.

See the [specification](../docs/specs/006-session-state-management.md) for the exact supported phases, Session restrictions and other recovery constraints.

Our live experiments show that the agent can remember a completed conversation, continue selected interrupted executions, and safely recover the demonstrated keyed operations. These are observations from the synthetic demo, not a general crash-consistency guarantee. The final local regression checks and default-mode live smoke test also passed; see the research notes for the exact evidence.

But saving conversation history raises another question.

As an agent accumulates more experiences, should it remember everything forever? Which information is worth preserving, and which should be forgotten?

In Part 7, we will explore **Memory Lifecycle**.

---

Implementation: [session](../internal/session/session.go) · [run state](../internal/agent/state.go) · [checkpoint store](../internal/checkpoint/store.go) · [resume](../internal/agent/resume.go) · [ticket demo](../internal/tool/ticket.go) · [workshop](../workshops/06-session-state-management.md) · [example records](../docs/research/examples/part-6/README.md) · [research notes](../docs/research/06-session-state-management.md) · [specification](../docs/specs/006-session-state-management.md) · [design decisions](../docs/decisions/006-session-state-management.md)
