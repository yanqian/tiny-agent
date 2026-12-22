# Part 8 — Skills & Learning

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

Prepared deterministic tests for parsing and snapshot lookup, permission/argument validation, discovery/observation separation (including coexistence with Memory), Session/Checkpoint isolation of the catalog, disabled mode and input budget. The current workspace executable named `go` rejects fmt/test/vet and `gofmt` is missing. On 2026-12-22 actual attempts at all requested Go checks failed for that environment reason. No test pass or live model result is claimed; author/CI verification remains necessary. No paid API calls were made.
