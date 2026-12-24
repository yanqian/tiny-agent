# Tool System — Research notes

[简体中文](../zh-CN/research/02-tool-system.md)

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

## Phase 2C — Error observation comparison

### Observed error-recovery results

Model: `gpt-4o-mini` (alias, not a pinned snapshot). Recorded revision: `5efb80878b87da5bd9d477e73a6395eaf659a91f`. The author supplied one pilot pair followed by three alternating text/structured pairs. The prompt and baseline contract were unchanged. Sampling configuration and latency/token cost were not recorded.

| Trial | Format | Model calls | Tool calls | Tool errors | Correct attribution | Recovered | Task complete |
| --- | --- | ---: | ---: | ---: | --- | --- | --- |
| Pilot | Text | 2 | 2 | 1 | No | No | No |
| Pilot | Structured | 2 | 2 | 1 | No | No | No |
| 1 | Text | 2 | 2 | 1 | No | No | No |
| 1 | Structured | 2 | 2 | 1 | Yes | No | No |
| 2 | Text | 2 | 2 | 1 | No | No | No |
| 2 | Structured | 2 | 2 | 1 | Yes | No | No |
| 3 | Text | 2 | 2 | 1 | No | No | No |
| 3 | Structured | 2 | 2 | 1 | Yes | No | No |

All eight runs proposed both tools in the first model response, looked up the wrong metric name (demo-42), and ended after the second model invocation. No run attempted checkout_errors. In the three repeated pairs, text correctly attributed the failed lookup in 0/3 cases versus 3/3 with structured errors. Including the pilot, the counts are 0/4 versus 3/4. Attribution means identifying demo-42 as the failed lookup target, not necessarily recognizing the mistake or knowing how to fix it.

For example, a text response claimed that checkout_errors was not found; a structured response instead stated that an attempt to retrieve the metric based on the name demo-42 failed. The latter is closer to the trace, but still does not complete the task.

Recovery and task completion were 0/4 for both formats. The richer error envelope appears to help attribution in these runs, but did not induce recovery. It changes both serialization and explicit metadata; we cannot attribute the difference to JSON alone. These are small exploratory samples, not general reliability estimates.

**An informative error response is not a recovery policy.** Knowing what failed and deciding what to do next are separate concerns. A next candidate experiment could hold the error format fixed and vary explicit system-level recovery guidance. Another could use an actionable error hint while keeping the rest of the contract unchanged. Neither is implemented or tested here. A deterministic task-specific completion check may be appropriate for critical requirements, but should not blindly retry every error or hard-code this fixture into a general agent.

## Phase 2D — System recovery guidance

### Observed recovery-guidance results

Model alias: `gpt-4o-mini`. Recorded revision: `636c973dd028a31b43e5da3993a818665c643c8d`. Three alternating baseline/guided pairs supplied by the project author. Both variants used baseline tool descriptions and structured error observations.

| Trial | Policy | Model calls | Tool calls | Tool errors | Failed metric argument | Recovery | Task complete |
| --- | --- | ---: | ---: | ---: | --- | --- | --- |
| 1 | Baseline | 3 | 2 | 0 | — | N/A | Yes |
| 1 | Guided | 2 | 2 | 1 | demo-42 | No | No |
| 2 | Baseline | 2 | 2 | 1 | demo-42_metric | No | No |
| 2 | Guided | 2 | 2 | 1 | demo-42 | No | No |
| 3 | Baseline | 2 | 2 | 1 | demo-42 | No | No |
| 3 | Guided | 2 | 2 | 1 | demo-42 | No | No |

Baseline trial 1 retrieved the incident, then queried checkout_errors in a separate model response, and correctly reported 120 failed requests in five minutes with unknown affected-user count. This is a success without failure, not a recovery. All other runs proposed two tool calls in the first response, failed to retrieve the metric, then produced a final answer without a corrected lookup.

Guided trial 1 explicitly distinguished checkout_errors (the related metric) from demo-42 (the failed lookup), yet did not act on that distinction. Baseline trial 3 identified the failed request but also speculated that checkout_errors might not exist; the trace does not support that inference.

Task completion was 1/3 baseline versus 0/3 guided. Conditional recovery was 0/2 versus 0/3. Aggregate model calls were seven versus six, and both variants made six tool calls. The guided instructions did not produce recovery in this sample. We cannot conclude that guidance reduces performance, that all prompts are ineffective, or that the model is intrinsically incapable of recovery. This is a small exploratory comparison with an unpinned model alias and no recorded sampling configuration, token usage or latency.

**Guidance is not enforcement.** The runtime currently accepts a nonempty final answer with no tool calls even when the requested metric was never retrieved. That is normal loop termination, not verified task completion. A next candidate experiment is a provider-enforced single-call-per-response setting, which targets premature batching rather than recovery. A bounded, task-specific completion check is a separate possible intervention; neither is implemented here.

## Phase 2E — Call generation comparison

Model alias: `gpt-4o-mini`. Revision: `84d36eb7473885c28a03788f030bbd1738fdfbc1`. Three alternating pairs per workload, twelve total tasks. Each run executed exactly two tools.

| Workload | Mode | Trials | Model calls/run | Max calls/response | Total tool errors | Core completion |
| --- | --- | ---: | ---: | ---: | ---: | --- |
| Dependent | Multiple | 3 | 2 | 2 | 3 | 0/3 |
| Dependent | Single | 3 | 3 | 1 | 0 | 3/3 |
| Independent | Multiple | 3 | 2 | 2 | 0 | 3/3 |
| Independent | Single | 3 | 3 | 1 | 0 | 3/3 |

In each dependent/multiple run, the model requested the metric demo-42 instead of checkout_errors and stopped without recovery. Each dependent/single run observed the incident first and then successfully queried checkout_errors. Both independent modes retrieved both records; multiple used two instead of three model invocations. Handlers were sequential in every case.

Core completion measures retrieval and the required report, not perfect faithfulness. Dependent/single trial 3 speculated that the affected-user count could be higher than the request count; independent/single trial 2 suggested it was likely no greater than the request count. Neither comparison is established for the entire incident by a five-minute request count. Sampling parameters, latency, token usage and a pinned model snapshot were not recorded. These results describe this fixture and small sample only.

## Detailed narrative and reproduction

The [archived experiment narrative](02-tool-system-experiments.md) preserves the longer release-candidate article, including representative traces, methodology and negative results. The [advanced workshop](../../workshops/02-tool-system-advanced.md) retains the full reproduction exercises. The main article and main workshop deliberately focus on the contract comparison and deterministic runtime checks.

## Final default-configuration verification (2026-12-03)

The project author supplied a successful local smoke-test trace using the final CLI defaults (documented / structured / baseline / multiple). Three model invocations, two tool calls, zero tool errors. The first call read incident demo-42, the second read checkout_errors, and the final answer reported 120 failed checkout requests in five minutes with affected-user count unknown. The trace did not include the exact local SHA or model identifier. The previous attempt failed before contacting the model because environment configuration was missing.

The PR head `8f2f52496d38b5507e88c53ecb1ec3025719ce2e` passed [Go checks](https://github.com/yanqian/tiny-agent/actions/runs/47060216504) (formatting, tests and vet using the repository toolchain). The follow-up documentation-only changes do not alter Go sources. This smoke test is separate from the 32 exploratory tasks; it does not establish a general success rate.
