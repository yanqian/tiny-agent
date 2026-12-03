# Tool System — Research notes

## Starting point

Part 1 observed a real failure: the model proposed read_incident("demo-42") and read_metric("demo-42") in the same response. The second argument satisfied the JSON schema but was not a valid metric name. Serial execution did not resolve the data dependency. The model subsequently saw checkout_errors and the error observation but did not retry. A more explicit user prompt produced a successful three-invocation run.

See [Part 1, Section 6](../../articles/01-agent-loop.md). These are individual observations, not a statistical baseline.

## Design lens

A tool is an API designed for an LLM as its consumer. Human developers also need to know what an API does, when to call it, how to supply arguments, and what its results and failures mean. The main distinction is that the LLM makes these choices at runtime instead of a developer encoding a known dependency in application code.

Separate three concerns:

- Contract: capability, applicability, input meaning and provenance, output meaning, errors and prerequisites.
- Runtime: registration, lookup, validation, execution and result encoding.
- Orchestration: deciding which actions may share a model response and which require a fresh observation.

## Hypotheses to test

1. More informative tool contracts reduce semantic argument mistakes.
2. A system-level dependency rule improves sequencing beyond local descriptions.
3. One tool request per model response can prevent same-response dependency mistakes, but may increase model calls and cannot ensure correct arguments.
4. Structured errors with stable codes and actionable guidance may help the model recover; this does not guarantee a retry.

Hold the user request, fixtures, model identifier and available settings constant. Repeat each variant and record actual outcomes. Distinguish the number of calls proposed together from the runtime's scheduling strategy.

## Open questions

- Should input validation belong to the handler or shared runtime? What is structural validation versus domain lookup?
- How should the runtime distinguish recoverable tool errors from cancellation and fatal protocol failures?
- What result representation makes the difference between requests and unique affected users unambiguous?
- How can independent tools be grouped without pretending that later arguments can depend on an earlier observation in the same response?
- When does a bounded retry belong to the runtime instead of the model?

Do not implement permission grants, persistent idempotency, a DAG scheduler or context compaction in this phase. Those are future research topics. The first intervention is contract-only so we can observe its effect before adding more complexity.
