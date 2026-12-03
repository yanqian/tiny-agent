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

## Observed results — contract-only comparison

Source: six local CLI traces supplied by the project author (three alternating baseline/documented pairs). The natural user prompt was identical. Both variants used the same synthetic fixtures, schemas, handlers and loop. The exact model identifier, sampling configuration and local commit SHA were not captured in the supplied logs; these should be recorded in future trials.

| Variant | Trial | Model calls | Tool executions | Tool errors | Metric retrieved? | Task complete? |
| --- | --- | ---: | ---: | ---: | --- | --- |
| Baseline | 1 | 2 | 2 | 1 | No | No |
| Documented | 1 | 3 | 2 | 0 | Yes | Yes |
| Baseline | 2 | 2 | 2 | 1 | No | No |
| Documented | 2 | 3 | 2 | 0 | Yes | Yes |
| Baseline | 3 | 2 | 2 | 1 | No | No |
| Documented | 3 | 3 | 2 | 0 | Yes | Yes |

In every baseline run, step 1 proposed read_incident with id=demo-42 and read_metric with name=demo-42. The incident returned checkout_errors, while the metric lookup returned "error: metric not found". Step 2 terminated without attempting the corrected lookup. In every documented run, step 1 read the incident, step 2 queried checkout_errors and obtained 120 failed checkout requests in five minutes, and step 3 returned the answer with the affected-user count unknown.

The documented variant completed 3/3 tasks versus 0/3 for baseline, with nine versus six model invocations in aggregate and six tool executions each. This supports the contract hypothesis for this fixture and these runs; it does not establish a general success rate or prove which individual description change mattered. Token cost and latency were not measured.

Next: retain the baseline for comparison and use the documented contract as the candidate for further development. Consider runtime extraction and structured error semantics independently; there is no evidence here that a DAG scheduler or mandatory single-call policy is necessary.

## Phase 2B — Runtime extraction

Extracted registration and dispatch into a single concrete Runtime rather than separate interface layers. Agent.Run retains execution budget, batch protocol validation, sequential ordering, tracing and call-ID correlation; handlers retain structural and domain validation. Observation format and both contract variants remain unchanged. No automatic retries or concurrency added. Automated checks passed in a Go 1.23.2 temporary validation copy with all ten Go file blob hashes matching revision 8bc6f215be297b0291bf2faae1562ade0caba8e8. The temporary go.mod requirement was lowered for that check only. Target Go 1.26.1 and post-refactor live API validation remain pending. See the spec for validation scope.
