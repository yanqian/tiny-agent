# Part 8 — Skills & Learning

[简体中文](../zh-CN/research/08-skills-learning.md)

2026-12-22: initial discussion, selected design and implementation preparation.

## Question and direction

Tools provide execution capabilities, Memory stores durable information and preferences, and Skills describe reusable task methods. The user identified on-demand loading and a more structured representation as the key differences from the current Memory Store. A skill is procedural knowledge; a separate storage technology is not intrinsically necessary.

The [Agent Skills overview](https://agentskills.io/home) describes a portable folder format built around SKILL.md and progressive discovery/activation. We reviewed the overview only, not individual framework implementations. Tiny Agent uses a deliberately narrow local subset of this format.

For 8A/8B, the user agreed to advertise names/descriptions in a temporary System Message and reuse the Tool Runtime for loading. Full instructions become ordinary observations. We will revisit separate Active Skills, automatic learning and lifecycle only when actual problems justify them. See [decision](../decisions/008-skills-learning.md) and [specification](../specs/008-skills-learning.md).

## Experiment plan: two live runs

Use synthetic files, default demo permission, no Memory/Session flags and a fresh run. The marker in the incident skill is not named in the user prompt or catalog description. The single-tool-call option makes the sequence easier to compare; the expected steps are illustrative, not predetermined outcomes.

Relevant task:

```bash
go run ./cmd/tiny-agent -skills ./skills -tool-calls single -debug \
  "Investigate incident demo-42."
```

Look for `skills: available=2`, `load_skill` with name `incident-investigation`, then incident and metric lookups, and a final line `Evidence Status: REQUESTS_ONLY`. Expect about four model calls if the model follows this sequence. Record deviations instead of repeatedly prompting until success.

Unrelated task:

```bash
go run ./cmd/tiny-agent -skills ./skills -tool-calls single -debug \
  "What is HTTP 503? Answer in one sentence."
```

Look for a direct answer and no skill call. This does not establish general routing quality; it only checks the two scenarios.

## Validation status

Prepared deterministic tests for parsing and snapshot lookup, permission/argument validation, discovery/observation separation (including coexistence with Memory), Session/Checkpoint isolation of the catalog, disabled mode and input budget. The current workspace executable named `go` rejects fmt/test/vet and `gofmt` is missing. On 2026-12-22 actual attempts at all requested Go checks failed for that environment reason. At that stage, no test pass or live model result could be claimed; author/CI verification remained necessary. No paid API calls were made by the implementation workspace.

## Observed live results (2026-12-22)

The author ran both planned commands on the Part 8 development branch and supplied the terminal transcripts. Both runs used `-skills ./skills -tool-calls single -debug`, fresh history, the demo policy, and no Memory or Session flags.

| Task | Discovered skills | Model calls | Skill loads | Other tool calls | Outcome |
| --- | ---: | ---: | ---: | ---: | --- |
| Investigate demo-42 | 2 | 4 | 1 | 2 | Correct skill selected; requested marker present |
| Explain HTTP 503 in one sentence | 2 | 1 | 0 | 0 | Direct, relevant one-sentence answer |

For the incident task, the observed sequence was `load_skill(incident-investigation)` → `read_incident(demo-42)` → `read_metric(checkout_errors)` → final answer. The skill observation contained its full investigation procedure, including the marker `Evidence Status: REQUESTS_ONLY`. The final answer reported 120 failed requests over five minutes and an unknown unique affected-user count, ending with that exact marker. The marker was absent from the original user input and catalog description. This is evidence of use of the loaded instructions, rather than merely discovery.

The second task returned directly after its first model call: “HTTP 503 is a status code indicating that the server is temporarily unavailable to handle the request, often due to maintenance or overload.” No skill or other tool was called.

Both exploratory functional experiments met their criteria. Against the previously observed three-model-call, two-tool-call incident workflow without skills, the first run used one additional model call and one additional tool call. This is an observed comparison to a historical run, not a controlled measurement of token cost, latency or general skill quality.

The live runs confirm that the author's CLI could build and run the implementation, and the author confirmed on 2026-12-22 that go fmt, go test, go test -race and go vet passed locally. The implementation workspace still lacks the compiler; full command logs and local diff have not been supplied. CI was subsequently verified at publication (see below). The two observations do not establish reliable semantic selection, repeated-load avoidance, behavior under compaction or across Sessions, scalability, or autonomous learning. No further paid 8A/8B runs are needed for this initial demonstration.

## 8C — Skill Learning

The user agreed to a create-only, opt-in learning mechanism: a model may propose a reusable procedure during the ordinary loop; the existing Runtime controls permission, saves a local SKILL.md and returns an observation. No extra extraction pass or Active Skills state is required. The user can inspect the file between invocations, but there is no mandatory review or semantic correctness check. Saving may occur before a task completes, and independent side effects are not rolled back by Run failure.

The author attempted the proposed command before implementation, receiving `flag provided but not defined: -learn-skills` and exit status 2. The CLI exited while parsing arguments, before calling the model. The command was a proposed experiment, not yet an available feature; the implementation adds that flag now.

### Planned live experiments

Use a new empty local directory under the ignored .tiny-agent path. Run one user-directed learning experiment and one fresh-process recall experiment.

```bash
mkdir -p .tiny-agent/learned-skills
go run ./cmd/tiny-agent \
  -skills .tiny-agent/learned-skills \
  -learn-skills -tool-calls single -debug \
  "Read checkout_errors and explain what we can and cannot conclude. Save the reusable analysis method as a skill named metric-evidence-review. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'."
```

Look for read_metric, save_skill, a final answer, and a new `.tiny-agent/learned-skills/metric-evidence-review/SKILL.md`. Inspect whether the procedure generalizes the metric evidence rather than memorizing the count 120. The expected three model calls are illustrative. Do not delete an existing local skill or repeat a paid call merely to recreate it.

```bash
cat .tiny-agent/learned-skills/metric-evidence-review/SKILL.md
go run ./cmd/tiny-agent \
  -skills .tiny-agent/learned-skills -tool-calls single -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

The second process is read-only and has no prior conversation. Look for discovery, loading the newly generated procedure, an answer distinguishing requests from unique customers and the line `Evidence Check: UNIQUE_USERS_UNKNOWN`. Expected two model calls if the model follows the procedure. The marker and task method, not the original metric value, are the evidence of transfer.

### Implementation validation

Tests prepared for exact create-only persistence, rejection of invalid paths/metadata/duplicate arguments and existing paths, permission denial, catalog snapshot isolation, independent read-only reload and refusal to replay a pending save. The implementation workspace still has no Go compiler/gofmt; actual attempts to run go fmt, go test, go test -race, go vet and gofmt -l failed (the executable named go rejects those commands). At this implementation stage, no 8C Go pass or live experiment had been confirmed. The subsequent validation is recorded below. No paid model call made by the implementation workspace. User-directed learning is the only planned live evidence; autonomous extraction quality and review/maintenance remain unverified.

## Observed 8C live results (2026-12-22)

The author ran both planned commands on the development branch and supplied the terminal transcripts and generated SKILL.md. Both fresh processes used single-tool-call mode; only the first enabled `-learn-skills`.

| Experiment | Catalog entries at startup | Model calls | Tool calls | Outcome |
| --- | ---: | ---: | --- | --- |
| Learn from checkout_errors | 0 | 3 | read_metric, save_skill | Create-only learning succeeded |
| Review the 80 failed payment requests claim | 1 | 3 | load_skill, read_metric (METRIC_NOT_FOUND) | Cross-task transfer succeeded with deviations |

### Generated skill

The first run obtained the observation that 120 checkout requests failed over five minutes and the count was not a unique-user count. The model generated a new `metric-evidence-review` skill; the author read this file from disk after the process exited:

```markdown
---
name: metric-evidence-review
description: Use when reviewing metrics with unclear unique-user counts.
---
1. Begin with the metric data to analyze.
2. If the data provides a request count without mentioning unique user counts, note that we cannot determine the unique users.
3. Clearly state the request count.
4. Conclude with 'Evidence Check: UNIQUE_USERS_UNKNOWN'.
5. If any unique-user counts are determined, summarize those findings instead.
```

The tool confirmed “Saved skill metric-evidence-review; available on next process startup”. The instructions do not retain the original count, interval or checkout metric name. The final answer correctly distinguished request count from affected users and included the marker with an added trailing period. The procedure's fourth and fifth steps could state their conditional relationship more precisely; no manual edit was made for the second trial.

### Transfer to a new task

The second run discovered one skill and selected `metric-evidence-review` without a name in the user prompt. Contrary to the anticipated two-call path, it then queried a model-chosen metric name `failed_payment_requests`. The synthetic handler returned structured `METRIC_NOT_FOUND`. The model acknowledged that failure and explained that the supplied 80 failed payment requests do not establish 80 affected customers, since one customer could make multiple requests. It included the marker in a bullet with a trailing period rather than the requested exact line. It did not claim the failed metric lookup succeeded.

This is a functional pass for persistence, discovery, loading and transfer, with deviations in execution cost and exact formatting. The extra lookup may reflect ambiguity in the generated procedure; the causal explanation is an interpretation, not independently established. The two runs used six model calls, one more than the illustrative five-call plan.

### Conclusion and limits

This demonstrates user-directed extraction of a reusable procedure and its use in a different task without the earlier conversation. It does not establish that the agent reliably identifies valuable experiences on its own, generates correct or efficient procedures, validates instructions, or reduces costs. No further paid repetitions are needed to demonstrate this limited capability. Retain the generated file and negative evidence; do not tune it merely to make the trial pass.

### Go validation and 8D scope (2026-12-22)

The author confirmed that `go fmt ./...`, `go test ./...`, `go test -race ./...` and `go vet ./...` passed locally after 8C. This is author-reported validation; the implementation workspace did not independently run the Go checks. Subsequent PR and main CI results are recorded below.

The user confirmed that 8D will not add implementation or require further paid experiments. Inspect, edit, version and remove skill files manually. Create-only learning and startup discovery remain the contract. Loaded observations may persist in earlier Sessions and Checkpoints; removing the file does not erase these histories. Semantic correctness, autonomous extraction, automatic lifecycle management, version pinning and recovery of incomplete skill writes remain open.

The [article](../../articles/08-skills-learning.md) and [workshop](../../workshops/08-skills-learning.md) describe the validated minimum with the observed deviations. Article review is complete.

## Publication and verification (2026-12-22)

- [PR #8](https://github.com/yanqian/tiny-agent/pull/8) merged into main at `7e546f59a0159f063e0d9042aada3007d8c2e1c0`.
- [PR CI](https://github.com/yanqian/tiny-agent/actions/runs/51008612188) and [main CI](https://github.com/yanqian/tiny-agent/actions/runs/51009633436) passed formatting, Go tests and vet. The race test is author-reported local validation, not a CI step.
- The author created and pushed the annotated [v0.8.0 tag](https://github.com/yanqian/tiny-agent/tree/v0.8.0); its target was verified against the merge commit. Post-release documentation changes remain on main without moving the tag.
- No additional paid model experiments were required. The observed extra metric lookup and formatting deviations remain part of the evidence; reliable autonomous learning, efficiency improvements and automatic lifecycle management remain open.
