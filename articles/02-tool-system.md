# Designing a Tiny Agent from Scratch — Part 2: The Tool System

> Draft: design and contract-only experiment. Live comparison results will be added after the workshop is run. Later runtime and orchestration changes are proposals, not implemented features.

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

Part 1 represents a tool as a definition and a handler. The definition is advertised to the model; the handler is invoked by the harness. The current Agent.Run constructs the name-to-handler map and dispatches calls.

A candidate evolution is to move registration and lookup into a small registry/runtime abstraction. This would let the loop focus on model calls, execution limits and observations. We will make that change only after the first comparison is recorded.

Structural validation checks the JSON shape and required arguments. Domain validation checks whether a value refers to an existing entity or satisfies a business rule. A structurally valid metric name can still be missing.

## 4. Tool Orchestration

Two requests whose arguments are already known may be generated in the same model response. This says nothing about whether their handlers execute concurrently.

If the second argument depends on a new observation, merely running the handlers in sequence is insufficient: both requests were constructed before either executed. The model needs the observation before it can choose the dependent argument, unless the runtime implements a separate, explicit dataflow mechanism.

Possible approaches include documented prerequisites, system-level instructions, and a provider-supported restriction on multiple calls per response. A universal one-call policy can increase latency and model invocations even for independent tools. None of these approaches alone guarantees task completion.

## 5. Handling failures

An unknown metric is not the same as a network timeout or invalid JSON. The caller needs to know whether to correct its input, discover a new value, or stop.

For now, Part 1 returns a string error observation. A later candidate is a structured result containing a stable error code and useful explanation. The runtime should not blindly retry a deterministic domain failure with unchanged arguments. Automatic retries of external writes require additional guarantees that are outside the scope of this read-only example.

## 6. Experiments

The [workshop](../workshops/02-tool-system.md) compares the baseline and documented descriptions using the same natural request, fixtures, model and run limits. Record the actual traces rather than forcing the model to reproduce a particular failure.

| Variant | Intervention | Outcome |
| --- | --- | --- |
| A | Original tool descriptions | Pending |
| B | Documented tool descriptions | Pending |

Later experiments may isolate system-level dependency guidance, a one-call policy, or structured error results. Those variants are not part of the initial contract-only implementation.

## 7. What comes next?

Start with a better contract and measure how far it takes us. Then decide which problems require additional runtime controls.

A useful tool system must give the model enough information to make a decision, while keeping the actual execution under the harness's control.

See the [specification](../docs/specs/002-tool-system.md) and [research notes](../docs/research/02-tool-system.md).
