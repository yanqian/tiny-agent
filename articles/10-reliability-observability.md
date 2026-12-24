# Designing a Tiny Agent from Scratch — Part 10: Reliability & Observability

English · [简体中文](zh-CN/10-reliability-observability.md)

In [Part 9](09-subagents-delegation.md), the agent delegated an incident investigation to a child. The child found the right information, but the parent made an unnecessary metric lookup that failed. It still produced a correct report.

The Run completed. Was it a good execution?

As the agent gains more capabilities, a final answer alone tells us less about how it got there. We need to know what happened, whether execution respected our guarantees, and whether the work actually solved the user's problem.

**How do we tell whether an agent is working well, rather than merely reaching the end of its loop?**

## 1. Observe the Execution, Not Just the Answer

Our existing logs print messages such as `step 1: model` and `tool: read_incident`. They are useful when reading a simple run. With subagents and concurrent execution, it becomes harder to reconstruct which calls belonged to which run, how long they took and where an error occurred.

We already have History and Checkpoints, but neither is intended for this job.

| Record | What it tells us |
| --- | --- |
| History | What the model and tools said |
| Checkpoint | The latest saved execution state used for recovery |
| Execution Trace | Which operations were attempted and what happened |

We could extend the human-readable log again. Instead, we add an optional structured Trace file. Each line is a JSON event (JSONL), so ordinary tools such as `jq` can filter and aggregate it.

A Trace records the start and finish of a Run, model call or tool invocation. This includes compaction model calls, accepted Resume attempts and child runs. A tool skipped by steering has its own skipped event rather than a fictitious invocation.

For example, these are two events from the same model invocation (abridged from our recorded trace):

```json
{"event":"model_started","run_id":"parent","operation_id":"op-02","model_kind":"main"}
{"event":"model_finished","run_id":"parent","operation_id":"op-02","outcome":"success","duration_ms":2916,"usage":{"input_tokens":487,"output_tokens":43,"cached_tokens":0}}
```

The full events also contain timestamps and the current Task and Step counters where applicable. The model name and Usage are recorded when returned by the provider. A missing Usage is not zero usage.

The `operation_id` pairs the start and finish of one actual execution. The Tool Call ID identifies the tool request made by the model.

For example, in [Part 6](06-session-state-management.md), the agent crashes while executing `create_ticket` and later resumes the same tool call from its checkpoint:

| ID | First attempt | After Resume |
| --- | --- | --- |
| Run ID | R1 | R1 |
| Tool Call ID | T1 | T1 |
| Operation ID | OP1 | OP2 |

The model made one tool request, but the harness attempted it twice. A new Operation ID lets us distinguish the two attempts in the Trace.

## 2. Trace at the Existing Boundaries

The Agent Loop already knows when a Run, model call or tool invocation begins and ends. We record events at those points.

![The existing execution flow and the events emitted at each boundary](assets/10-trace-boundaries.svg)

For example, the model call in [`trace.go`](../internal/agent/trace.go) now looks like this (abridged):

```go
id, start := a.beginTrace(state, trace.Event{
    Event: "model_started",
})

response, err := a.Model.Generate(ctx, messages, definitions)

a.finishTrace(state, trace.Event{
    Event: "model_finished",
    Usage: response.Usage,
    // Outcome and error code are derived from err.
}, id, start)
```

- `beginTrace` generates an Operation ID with `rand.Text()` and records the start time.
- `finishTrace` reuses that ID and records the elapsed time and outcome.
- Both events use the existing Run ID from `RunState.ID`.

Run and tool calls use the same tracing pattern. A tool can fail without stopping the Agent Loop. For example, when `read_metric` cannot find a metric, the Tool Runtime returns an `Observation` describing the error for the model and a separate `FailureCode` (`METRIC_NOT_FOUND`) for Trace. The model can continue, but Trace still records the failed call. The same applies to permission denials.

For delegation, each child has a new Run ID. We pass the parent's Run ID, Tool Call ID and delegation Operation ID through the existing tool context.

![Two child runs linked to the same parent delegation operation](assets/10-trace-delegation.svg)

All runs share the optional JSONL writer enabled by `-trace PATH`. It serializes concurrent writes; events may be interleaved, so use IDs to reconstruct the relationships.

Unlike a failed Checkpoint save, a failed Trace write does not stop execution. Trace is best-effort metadata, not recovery state or an audit log. It excludes raw prompts, arguments, observations, API keys, idempotency keys and raw error messages; identifiers and tool names may still be sensitive. Run completion does not include the later CLI Session-file save.

## 3. Follow a Real Delegated Run

We ran the same independent incident-and-metric tasks from Part 9 with Trace enabled. The [recorded events](../docs/research/examples/part-10/delegation-10a.jsonl) show one parent and two children.

![Actual parent and child execution intervals reconstructed from the 10A Trace](assets/10-delegation-timeline.svg)

| Run | Own model calls | Input tokens | Output tokens |
| --- | ---: | ---: | ---: |
| Parent | 2 | 1,268 | 170 |
| Child: incident | 2 | 487 | 48 |
| Child: metric | 2 | 480 | 79 |
| **Total** | **6** | **2,235** | **297** |

There were also three tool invocations: the delegation call and two read-only lookups. All 24 start/finish events pair into 12 operations across the three runs.

The parent budget ended at six of eight calls. That counter already includes the four child calls. Summing the parent and child budget counters would count the children twice; count model invocation events instead.

The entire parent run took 10.440 seconds. Delegation took 4.143 seconds, close to the longer child run (4.142 seconds) rather than the sum of both child durations. This demonstrates overlapping execution, not a speedup over a single agent: we did not conduct that comparison.

We can now investigate call counts, observed token usage, errors and wall time from the same execution, without making another model request.

## 4. Test What Happens When Something Fails

Trace helps us see what happened. It does not enforce correct recovery.

In [Part 6](06-session-state-management.md), we introduced checkpoints and restricted Resume, including reusing an idempotency key for a keyed external operation. We already have tests for the individual components. Now we test how they fit together using a fake model, actual local checkpoint and ticket files, and the Trace writer.

![Two checkpoint failure boundaries: before tool dispatch and after the external write](assets/10-recovery-boundaries.svg)

**Failure before dispatch.** We inject a checkpoint callback error immediately before a ticket call. The run fails, the ticket handler is not called, and the previous model-returned checkpoint remains loadable. Trace records the Run failure, with no tool-start event.

**Failure after an external write.** We let the ticket handler finish, but inject a failure when saving its Observation. Trace records a successful tool invocation followed by a failed Run. The saved checkpoint still contains the in-flight call and its original key.

We construct a new Agent, load that checkpoint from disk and Resume. The ticket handler returns the original ticket under the same key. The file is unchanged, the Run and Task IDs are preserved, and the final model call brings the consumed budget from one to two. Trace records a new invocation of the same logical tool call.

Both integration tests passed in the author's local verification. No provider call is needed. The fault is injected at a known callback boundary, not by crashing a process or simulating power loss; the tests do not establish crash durability or exactly-once guarantees for arbitrary external services.

## 5. Evaluate the Task, Not Only the Run

A Run can complete even if its answer is wrong. Conversely, a failed lookup need not make the final answer wrong if sufficient evidence is already available.

For our tasks, we use three separate questions:

| Dimension | Question |
| --- | --- |
| Correctness | Does the answer preserve the required facts? |
| Instruction following | Did the agent follow the requested method and constraints? |
| Efficiency | Was there unnecessary work? What resources were used? |

We review the answer against the task and known evidence, and count calls, failures and reported tokens from logs or Trace. There is no need for an LLM judge or a new evaluation framework for these small experiments.

Consider the same-prompt delegation retest from Part 9:

| | Initial delegation | With structured evidence |
| --- | ---: | ---: |
| Core incident report correct | Yes | Yes |
| Extra failed parent lookups | 1 | 0 |
| Total model calls | 6 | 5 |
| Case judgment | Partial | Pass |

The initial execution produced a substantially correct report but wasted a lookup on an imprecise metric name. The revised result included the original arguments and observations, and that particular retest avoided the extra query.

The same method exposes deviations elsewhere. In Part 8, a new task successfully reused a learned Skill and rejected an incorrect inference about affected customers. It nevertheless attempted an unnecessary metric lookup and did not match the learned output marker exactly.

These observations are more useful than simply counting completed Runs. But they are only a handful of historical cases: one retest does not establish a general efficiency improvement, and fewer calls do not always mean a better answer.

The [offline evaluation report](../docs/research/10-reliability-observability.md#10c-evaluate-the-task-not-only-the-run) preserves the pass and partial-pass cases, their evidence and missing metrics. There is no aggregate success-rate claim and no additional paid trial.

## 6. The Current Architecture

![Tiny Agent Part 10: optional Trace records execution without controlling it](assets/10-current-architecture.svg)

We end the series with the same core Agent Loop. The Context Manager prepares model input, the Runtime checks permissions and dispatches tools, and the Agent owns execution state. Sessions, Checkpoints, Memory and Skills have distinct responsibilities. Delegation runs another bounded instance of the same loop.

Trace observes these execution boundaries without becoming a new source of state or controlling recovery. Deterministic tests validate the guarantees we have actually implemented. Evaluation asks whether the resulting behavior meets the user's goal.

This does not make Tiny Agent production-ready. Distributed execution, general side-effect recovery, large-scale retrieval, reliable autonomous learning and statistical evaluation remain outside the current scope.

The point of the series has been to understand why each boundary exists, and to add a mechanism only when a real problem requires it.

---

Implementation: [execution instrumentation](../internal/agent/trace.go) · [Trace writer](../internal/trace/trace.go) · [reliability tests](../internal/checkpoint/reliability_test.go) · [Workshop 10](../workshops/10-reliability-observability.md) · [research notes](../docs/research/10-reliability-observability.md) · [specification](../docs/specs/010-reliability-observability.md) · [design decisions](../docs/decisions/010-reliability-observability.md)
