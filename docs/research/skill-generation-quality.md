# Experiment: Improve generated skill quality

Status: exploratory follow-up after v0.10.0. Generation-guidance comparison completed with deviations and a failed transfer. A separate change to usage guidance is prepared for one controlled retest.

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

| Case | Historical 8C | Proposed target (not yet observed) |
| --- | --- | --- |
| Create | 3 model / 2 tool calls | 3 model / 2 tool calls |
| Transfer | 3 model / 2 tool calls, one failed lookup | 2 model / 1 tool call, no failed lookup |

Both the written procedure and the actual transfer matter. Preserve failed or partial trials. The trace can be used to identify provider-returned model version and observed token usage; do not infer missing usage. The 8C historical run predates Trace and does not establish token cost. If model/version or other settings differ, record that as a confounder. Even a passing retest would not establish reliable autonomous learning or a statistically demonstrated improvement.

## Verification status

The implementation environment's `go` executable is not a working Go compiler and `gofmt` is absent. The author ran the two live trials below; final local Go checks are not yet confirmed. No provider request was made by the implementation environment.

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
