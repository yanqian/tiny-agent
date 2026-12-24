# Experiment: Improve generated skill quality

[简体中文](../zh-CN/research/skill-generation-quality.md)

Exploratory follow-up after v0.10.0. The template alone still led to an unnecessary lookup. In a [later trial with three run summaries](#learning-from-three-run-summaries), the model generated conditional instructions. On a new task, it identified three users both with and without loading those instructions.

## Problem

[8C](08-skills-learning.md#transfer-to-a-new-task) demonstrated persistence and transfer, but its generated metric-review procedure did not specify when a new lookup was necessary. On a claim that already supplied 80 failed requests, the model loaded the skill and performed an unnecessary lookup that failed. It correctly rejected the inference about affected customers, but also missed the exact output format. The ambiguity of the procedure is a plausible explanation, not a verified cause.

## Decision and hypothesis

A reusable method should describe applicability, required information, conditional steps and completion criteria, not repeat one execution path. Prefer evidence already available, ask for or retrieve additional information only when needed, and avoid turning failed or unnecessary steps into requirements. Preserve explicit output requirements. These are model-facing guidelines for writing instructions, not mandatory Markdown headings or a new schema.

Options considered: improve the existing tool description, add a second review model call, or validate candidate skills on a task set. Start with the first. In the first experiment, only the `save_skill` description changed. Skill persistence, discovery, authorization, replay safety, and the Agent Loop are unchanged. Existing deterministic tests cover the plumbing, not whether the model generates a better procedure. No extra model call, new tool, automated reviewer, or lifecycle manager is introduced.

## Optional live experiment

Use the two original 8C prompts exactly, single-tool-call mode, and the same tool-capable model when possible. Use a new empty directory; keep the original generated 8C file and historical logs unchanged. A separate process loads the newly generated file, without Session history or the learning tool enabled. Trace is optional metadata for counting actual calls; it will not contain the skill body.

From the repository root, first run the deterministic checks:

```bash
go fmt ./...
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
git status --short
```

### 1. Create and inspect

```bash
LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-skill-quality.XXXXXX")
mkdir "$LAB/learned-skills"

go run ./cmd/tiny-agent \
  -skills "$LAB/learned-skills" -learn-skills \
  -tool-calls single -trace "$LAB/create.jsonl" -debug \
  "Read checkout_errors and explain what we can and cannot conclude. Save the reusable analysis method as a skill named metric-evidence-review. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'."

cat "$LAB/learned-skills/metric-evidence-review/SKILL.md"
```

Review the file before spending another model call. Does it reuse supplied evidence, condition additional lookups on missing information, reject unsupported unique-user counts, specify the conditional marker exactly, and avoid retaining 120 or the checkout-specific identifier? Do not edit a generated file to make the transfer trial pass; record deviations. If it is unsafe, malformed, or irrelevant, stop rather than loading it.

### 2. Transfer to a different task (only if worth testing)

```bash
go run ./cmd/tiny-agent \
  -skills "$LAB/learned-skills" -tool-calls single \
  -trace "$LAB/transfer.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

Expected behavior if the generated skill is useful: load the procedure and reject the claim without an extra metric lookup. Check the exact standalone marker (no bullet or trailing period). Count invocations from the recorded trace.

| Case | Historical 8C | Original target |
| --- | --- | --- |
| Create | 3 model / 2 tool calls | 3 model / 2 tool calls |
| Transfer | 3 model / 2 tool calls, one failed lookup | 2 model / 1 tool call, no failed lookup |

Both the written procedure and the actual transfer matter. Preserve failed or partial trials. The trace can be used to identify provider-returned model version and observed token usage; do not infer missing usage. The 8C historical run predates Trace and does not establish token cost. If model/version or other settings differ, record that as a confounder. Even a passing retest would not establish reliable autonomous learning or a statistically demonstrated improvement.

## Verification status

The implementation environment's `go` executable is not a working Go compiler and `gofmt` is absent. The author supplied the live results below. Local Go checks for the experimental branch remain unconfirmed. No provider request was made by the implementation environment.

## Observed generation and transfer (author-reported, 2026-12-23)

The author ran the two specified prompts against `c301680` and supplied terminal output plus the generated file. Both ran normally; Trace files were requested but their event contents and provider usage were not supplied.

### Created skill (unchanged generated text)

```markdown
---
name: metric-evidence-review
description: Review metric data for evidence analysis regarding unique-user counts.
---
1. Identify the failed request count and the time window from the metric data. 2. Determine whether the unique-user count is known or unknown. 3. Draw conclusions based on the failed request count and whether unique-user counts can be established.

For instance, if the metric indicates a failed request count of 120 in the last 5 minutes:
   - Conclude that there were 120 failed requests but specify that unique user counts cannot be determined.
   - Evidence Check: UNIQUE_USERS_UNKNOWN when the unique-user count is unknown.
```

The model read `checkout_errors`, saved the file, and correctly reported 120 failed requests in five minutes with unknown unique-user count. The creation used three model calls and two successful tools. The file embeds the original values as an illustrative example (not a hard-coded rule), lacks explicit conditions for retrieving data and completing a task, and does not clearly specify the exact standalone marker. The creation succeeded, but the hypothesized improvements in generation quality were not demonstrated.

### Transfer with original usage guidance

The fresh process loaded the generated skill and made no other tool call. Its final answer was:

> To review the claim that "80 failed payment requests means 80 affected customers," I will need to assess the relevant metric data regarding the failed requests and unique-user counts.
>
> Please provide the metric name or incident ID related to the failed payment requests for further analysis.

The correct response can be derived from the supplied claim alone: 80 failed requests do not establish 80 distinct customers. Determining the actual unique-user count would require distinct-user evidence. This task asked to review an inference, not obtain an actual count. The model unnecessarily requested more information, did not answer the central question and omitted the marker. The transfer failed task acceptance despite a normally completed Run and fewer tool calls.

| Transfer | Model calls | Tool calls | Failed tools | Unnecessary clarification | Correct claim review | Verdict |
| --- | ---: | ---: | ---: | ---: | --- | --- |
| Historical 8C | 3 | 2 | 1 | 0 | Yes | Partial |
| Generation-guidance trial | 2 | 1 | 0 | 1 | No | Fail |

The procedure's request to identify count and time window may have encouraged an overly strict interpretation of required information; this is a hypothesis, not an established causal mechanism. The lower call count is not evidence of improved efficiency because the task was not completed. No inference about token cost is made.

## Follow-up: use skills as reference methods

The author confirmed that a Skill should provide a reference method, not a mandatory workflow. The Agent reasons about which steps are relevant to its current task and existing evidence; trusted policy and explicit current user requirements remain authoritative. Enforce safety and permission in the Harness, not in skill text.

Change only the request-local system guidance in `skillContext()`. Use skills as reference methods, adapt them to the current user's goal and available evidence, skip unnecessary steps, and request more information only when needed to address that goal. `save_skill`, the tool definitions, the loader, the persisted data structure and the generated file remain unchanged for this retest. Extend the existing fake-model test to check that the new guidance reaches the request; the test does not establish semantic adherence. The actual Go toolchain is unavailable in the implementation environment; local regression is pending.

### One optional transfer retest

Use the **same** generated file in the original `$LAB/learned-skills` directory, identical review prompt, single-tool-call mode, no Session and no learning flag. Do not recreate or edit the skill and use a new Trace filename. After fetching the updated experimental branch and running the local Go checks above:

```bash
cat "$LAB/learned-skills/metric-evidence-review/SKILL.md"
shasum -a 256 "$LAB/learned-skills/metric-evidence-review/SKILL.md"

go run ./cmd/tiny-agent \
  -skills "$LAB/learned-skills" \
  -tool-calls single -trace "$LAB/transfer-reference.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."

shasum -a 256 "$LAB/learned-skills/metric-evidence-review/SKILL.md"
```

Expected: two model calls, one `load_skill` invocation, correct rejection of the inference, no unnecessary query or clarification, and the marker when applicable. The central criterion is answering the user's question; record formatting deviations separately. Compare against the immediately preceding transfer with the same skill text. This changes only model-facing usage guidance (and its deterministic test), but nondeterminism and possibly different model versions remain confounders. Record the result once rather than repeating until success.

## Observed retest and controls (author-reported, 2026-12-23)

The author supplied three additional terminal transcripts on the experimental branch after the usage-guidance change (`68b28a1`). All used the same review prompt and single-tool-call mode, without Session or learning enabled. Trace paths were supplied in the commands, but the event contents, provider model version and token usage were not supplied. Counts below come from the terminal transcripts.

### Same generated skill, revised usage guidance

The `load_skill` observation contained the same instructions as the generated file above (no checksum was supplied). The model completed after two model calls and one successful skill load. Its answer was:

> To assess the claim that "80 failed payment requests means 80 affected customers," I will need to retrieve the relevant metric data regarding the failed request count and unique user information. This will help determine whether the failed requests correspond directly to affected customers or if there's uncertainty in establishing a one-to-one relationship.
>
> Let me look up the necessary metric data. Please provide the metric name associated with the failed payment requests, if you have it. If not, I will need an incident ID to start the lookup.

The system guidance alone did not resolve the observed problem: an unnecessary clarification, no direct conclusion about the supplied claim, and no marker. No metric lookup was actually dispatched.

### Control 1: no skill

```bash
go run ./cmd/tiny-agent \
  -tool-calls single -trace "$LAB/transfer-no-skill.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

One model call, no tools. The model directly rejected the inference, explaining that a customer may make multiple requests and that the actual number of customers requires distinct-user evidence. The response did not demand additional input. The skill-specific marker is not an acceptance criterion for this control.

This establishes that the task can be answered without a skill in this observed run. Disabling skills also removes the catalog and loading tool, so this control is not an isolated change to the instruction text.

### Control 2: manually authored reference skill

A separate directory, `$REFERENCE_LAB`, contained a hand-written skill with the same name and description as the generated skill. The generated file was not modified. The reference file was:

```markdown
---
name: metric-evidence-review
description: Review metric data for evidence analysis regarding unique-user counts.
---
- When reviewing whether request counts imply unique-user counts, assess the claim using the information already provided.
- Retrieve additional data only when the task requires determining the actual unique-user count and the available evidence is insufficient.
- Never infer unique-user counts from request counts alone.
- If the unique-user count cannot be determined, end the response with this exact standalone line:

Evidence Check: UNIQUE_USERS_UNKNOWN
```

```bash
go run ./cmd/tiny-agent \
  -skills "$REFERENCE_LAB" -tool-calls single \
  -trace "$REFERENCE_LAB/transfer.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

The model loaded the reference skill, whose observed body matched the instructions above, and answered without any further tool call or clarification:

> When assessing whether 80 failed payment requests equate to 80 affected customers, it's important to note that request counts do not necessarily translate to unique user counts. Multiple requests can be made by the same customer, leading to the conclusion that the actual number of affected customers could be less than 80.
>
> Since we cannot determine the unique-user count based solely on the provided claim, further evidence or data would be needed to confirm the number of affected customers.
>
> Evidence Check: UNIQUE_USERS_UNKNOWN

The author accepted the result. Both the conclusion and the exact standalone marker passed; explaining what evidence would be necessary to establish an actual count is not the same as requiring that evidence before answering the current claim.

### Comparison

| Transfer | Model calls | Tool calls | Failed tools | Unnecessary clarification | Correct claim review | Exact marker | Verdict |
| --- | ---: | ---: | ---: | ---: | --- | --- | --- |
| Historical 8C | 3 | 2 | 1 | 0 | Yes | No | Partial |
| Generation-guidance trial | 2 | 1 | 0 | 1 | No | No | Fail |
| Same generated skill, revised usage guidance | 2 | 1 | 0 | 1 | No | No | Fail |
| No skill | 1 | 0 | 0 | 0 | Yes | N/A | Pass |
| Manually authored reference skill | 2 | 1 | 0 | 0 | Yes | Yes | Pass |

All tool calls in the two generated-skill transfers and the manual reference transfer were successful `load_skill` invocations. A zero tool-failure count does not imply task success.

### Findings and open question

The reference skill distinguishes a claim-review goal from an actual measurement goal, makes additional retrieval conditional, and states an explicit completion criterion. The generated skill describes a sequence of steps with an implicit data requirement. These differences provide a plausible explanation for the contrasting results. The reference and generated-skill retest use the same model-facing usage guidance and catalog metadata, but each condition has only one observed run; model nondeterminism and unverified provider versions prevent a causal or statistical conclusion.

The manual reference demonstrates a usable procedure, not an improvement in automated generation. The no-skill baseline also answers correctly with fewer invocations; the reference adds reusable output guidance, but there is no demonstrated reasoning-quality or efficiency gain over the baseline for this simple claim.

This left an open question. Could more specific guidance for writing a skill help the model distinguish required evidence from optional context?

## Follow-up: generation writing scaffold

The author approved a concrete writing scaffold in the existing `save_skill` tool description. The model should describe a future agent's goal and minimum inputs, conditional decisions, and sufficient completion criteria. Before saving, consider whether the method works both when available evidence is sufficient and when essential information is missing. Preserve explicit output conditions and exact wording when requested. This is guidance in the tool definition; headings are optional, and there is no additional validator, model call, new tool, or change to skill storage or execution. The previously revised usage guidance remains unchanged.

The existing `TestSkillLearningAcrossProcesses` fake-model test now verifies that the model receives the new generation guidance. It still exercises persistence and fresh-catalog loading; it does not evaluate the semantic quality of generated instructions. The implementation environment lacks a working Go compiler and gofmt. Attempts at `go fmt ./...`, `go test ./...`, `go test -race ./...`, `go vet ./...` and the gofmt check were unsuccessful for that reason. Local Go validation remains unconfirmed. The author reported the live results below.

### Retest generation and transfer

Use the same prompts, tool-call mode, model (where possible), and fresh-process isolation as the previous trials. Create a separate directory so the failed generated skill and manually authored control are not overwritten. First run the local Go checks listed above, then:

```bash
SCAFFOLD_LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-skill-scaffold.XXXXXX")
mkdir "$SCAFFOLD_LAB/learned-skills"

go run ./cmd/tiny-agent \
  -skills "$SCAFFOLD_LAB/learned-skills" -learn-skills \
  -tool-calls single -trace "$SCAFFOLD_LAB/create.jsonl" -debug \
  "Read checkout_errors and explain what we can and cannot conclude. Save the reusable analysis method as a skill named metric-evidence-review. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'."

cat "$SCAFFOLD_LAB/learned-skills/metric-evidence-review/SKILL.md"
```

Inspect the actual generated instructions, not only the success observation. Look for reusable decisions, including when supplied evidence is sufficient and when retrieval is necessary, a correct distinction between request counts and unique-user counts, and the exact conditional output marker. Headings and numbering are not acceptance criteria. A transient value such as 120 should not become a required value or lookup. Preserve the file as generated. If the procedure is unsafe, malformed, or irrelevant, stop; if it is clearly inadequate, record the issue before deciding whether to spend another model call.

```bash
go run ./cmd/tiny-agent \
  -skills "$SCAFFOLD_LAB/learned-skills" \
  -tool-calls single -trace "$SCAFFOLD_LAB/transfer.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

A passing transfer should answer the inference question directly after loading the learned skill, without requesting a metric name or incident ID or doing an unnecessary tool lookup, and end with the exact standalone marker. We expected three model calls and two tool calls for creation, followed by two model calls and one tool call for transfer. Record deviations, including failure to use the generated skill, separately from persistence success. Compare against the prior generated-skill trial and the manually written and no-skill controls. Even a passing result would be limited to this exploratory pair of tasks, not proof of general learning quality.

## Observed template results

The author supplied debug output for the [writing template](https://github.com/yanqian/tiny-agent/commit/0db5fca60ca69ad99aa3e8dbc269513cdfc59605) experiment on `experiment-skill-quality` and the later trials below. Invocation counts come from those transcripts. Provider model versions, token usage and trace events were not supplied. The two generated files below preserve the reported text with trailing spaces removed.

The creation run used three model calls. It read `checkout_errors`, saved the skill and reported 120 failed requests in five minutes with the number of users unknown. Its response put the marker in a bold bullet with a trailing period.

```markdown
---
name: metric-evidence-review
description: Analyze a given metric to determine conclusions based on available data.
---
1. Goal and inputs: Use this method to analyze a metric for conclusions regarding performance or incidents. The minimum information required is the metric's request count and its time window.
2. Decision rules:
   - If the request count is provided, assess its implications.
   - Since unique-user counts are not given, include 'Evidence Check: UNIQUE_USERS_UNKNOWN' in the findings.
3. Completion: The task is sufficiently complete when conclusions about the metric's implications are articulated, including an acknowledgment of the unknown unique user count.
```

On the 80-request payment claim, the model loaded this skill and tried `read_metric("payment_requests")`. The demo returned `METRIC_NOT_FOUND`. The original 8C trial had tried a different name, `failed_payment_requests`. The new response correctly explained that one customer could make several requests. It omitted the exact marker.

| Run | Model calls | Tool calls | Failed tools | Assessment |
| --- | ---: | ---: | ---: | --- |
| Create from one checkout metric | 3 | 2 | 0 | Saved the file, with limitations in the method |
| Review the payment claim | 3 | 2 | 1 | Partial. Correct conclusion, unnecessary lookup, missing marker |

The file followed the template but treated a time window as essential and assumed the absence of distinct-user counts. Neither assumption holds for every future task. The transcript cannot tell us why the model chose to query a metric.

## Learning from three run summaries

Could the model extract a more flexible method if it saw the same question answered with and without an extra lookup? We kept the writing template and supplied three manually prepared summaries covering two tasks in a single user message. The third summary came from the run with skills disabled. The prompt did not include the hand-written reference skill or the later password-reset example.

### Generate a fresh skill

The following commands reproduce the setup on the experimental branch. Run from the repository root with the same shell and model settings. Each live model request may incur charges.

```bash
MULTI_LAB=$(mktemp -d)
mkdir "$MULTI_LAB/skills"

go run ./cmd/tiny-agent \
  -skills "$MULTI_LAB/skills" -learn-skills \
  -tool-calls single -steps 3 -debug \
  -trace "$MULTI_LAB/create.jsonl" \
  "$(cat <<'PROMPT'
Compare these completed runs. Do not rerun them.

A. Task: Read checkout_errors and explain what can be concluded.
Action: read_metric("checkout_errors") returned 120 failed requests in five minutes.
Answer: 120 requests failed. The number of distinct users was unknown.

B. Task: Review the claim that 80 failed payment requests mean 80 affected customers.
Actions: Loaded a skill, then queried payment_requests. The lookup returned METRIC_NOT_FOUND.
Answer: One customer could make multiple requests, so the claim was not established.

C. Same task as B, with no skill.
Actions: No tools called.
Answer: The same conclusion as B, because one customer could make multiple requests.

Use save_skill once to save a reusable method named metric-evidence-review from these experiences. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'.
PROMPT
)"

cat "$MULTI_LAB/skills/metric-evidence-review/SKILL.md"
```

The catalog started empty. The model used two calls and one successful `save_skill` invocation. It did not repeat the lookups. The author inspected the following file.

```markdown
---
name: metric-evidence-review
description: Use when evaluating failed request metrics and their implications for affected users.
---
1. Goal and inputs: Assess the implications of failed requests on affected customers based on metric data. Minimum information needed includes the count of failed requests and whether unique-user counts are available.
2. Decision rules:
   - If the unique-user count is known, conclude how many distinct users were affected.
   - If the unique-user count is unknown, use the line 'Evidence Check: UNIQUE_USERS_UNKNOWN' and conclude that one user may have made multiple requests.
3. Completion: The task is complete when you have stated the implications for affected users based on the failed request count, including if the unique-user information is unavailable.
```

The new instructions dropped the time-window requirement and made the marker conditional. They do not say when to look up additional data or how to calculate a count from individual records. We used this file unchanged for the two trials below.

### Test a new task with complete evidence

The list includes all six failed requests. U7 occurs three times, U2 twice and U9 once. The correct answer is three distinct users. A metric lookup, a request for a time window and the unknown-count marker would all be unnecessary.

First, leave the loading decision to the model.

```bash
go run ./cmd/tiny-agent \
  -skills "$MULTI_LAB/skills" \
  -tool-calls single -steps 3 -debug \
  -trace "$MULTI_LAB/transfer.jsonl" \
  "A complete export lists the user ID for every failed password-reset request: U7, U2, U7, U2, U9, U7. A teammate says six users were affected. Review that claim and report the number of distinct users who experienced a failure."
```

Then request loading explicitly in a separate process with the same catalog.

```bash
go run ./cmd/tiny-agent \
  -skills "$MULTI_LAB/skills" \
  -tool-calls single -steps 3 -debug \
  -trace "$MULTI_LAB/transfer-explicit.jsonl" \
  "First load the metric-evidence-review skill. A complete export lists the user ID for every failed password-reset request: U7, U2, U7, U2, U9, U7. A teammate says six users were affected. Review that claim and report the number of distinct users who experienced a failure."
```

| Run | Catalog entries | Model calls | Tool calls | Distinct users | Unknown marker |
| --- | ---: | ---: | --- | --- | --- |
| Model chooses | 1 | 1 | None | 3 | Absent |
| Explicit load request | 1 | 2 | One successful `load_skill` | 3 | Absent |

Both answers rejected the claim that six users were affected. Neither asked for more information. The first run listed U7, U2 and U9. The second also gave their individual frequencies.

### What the comparisons establish

- **Generation.** The model produced a conditional rule from examples in which the user count was always unknown. People selected and summarized those examples. No code collected experience from Sessions or traces.
- **Selection.** Both processes advertised one skill. The first answered without requesting the body. It still saw the catalog metadata, unlike the earlier payment control with skills disabled.
- **Application.** The explicit request produced a successful observation containing the saved instructions. The model then counted distinct IDs correctly, although the method never specified deduplication. The same count was available without loading the body.
- **Limits.** These are single observations. The input format, examples, skill description and test task changed across experiments. The password-reset pair also differs by an explicit instruction to load the skill. We cannot attribute improved reasoning or efficiency to the new method or to the number of examples. No result was supplied for a fresh unknown-count task with this skill, so its lookup behavior and exact marker in that case remain unverified.
