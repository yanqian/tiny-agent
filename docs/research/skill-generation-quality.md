# Experiment: Improve generated skill quality

Status: exploratory follow-up after v0.10.0; implementation changes guidance only, human review and live comparison pending.

## Problem

[8C](08-skills-learning.md#transfer-to-a-new-task) demonstrated persistence and transfer, but its generated metric-review procedure did not specify when a new lookup was necessary. On a claim that already supplied 80 failed requests, the model loaded the skill and performed an unnecessary lookup that failed. It correctly rejected the inference about affected customers, but also missed the exact output format. The ambiguity of the procedure is a plausible explanation, not a verified cause.

## Decision and hypothesis

A reusable method should describe applicability, required information, conditional steps and completion criteria, not repeat one execution path. Prefer evidence already available, ask for or retrieve additional information only when needed, and avoid turning failed or unnecessary steps into requirements. Preserve explicit output requirements. These are model-facing guidelines for writing instructions, not mandatory Markdown headings or a new schema.

Options considered: improve the existing tool description, add a second review model call, or validate candidate skills on a task set. Start with the first. Only the `save_skill` description changes. Skill persistence, discovery, authorization, replay safety, and the Agent Loop are unchanged. Existing deterministic tests cover the plumbing, not whether the model generates a better procedure. No extra model call, new tool, automated reviewer, or lifecycle manager is introduced.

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

The implementation environment's `go` executable is not a working Go compiler and `gofmt` is absent. Local Go checks and live trials are pending author verification. No provider request was made in preparing this experiment.
