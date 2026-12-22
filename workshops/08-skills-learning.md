# Workshop 08 — Skills & Learning

Companion to [Part 8](../articles/08-skills-learning.md). Learn a reusable method in one process and apply it to a different task in a fresh process. The two original discovery trials are optional. Use synthetic information only.

## 1. Setup

Go 1.26.1 or newer and a macOS/Linux shell. Part 8 is currently on the development branch; the v0.8.0 tag is not published yet. Review or save local changes before switching branches.

```bash
git fetch origin
git switch part-8-skills-learning
git pull --ff-only origin part-8-skills-learning
go test ./...
go vet ./...
```

For a fresh clone and API setup, see [Workshop 01](01-agent-loop.md). Set OPENAI_API_KEY and OPENAI_MODEL in your environment for the live exercises. Live model requests may incur charges; section 5 requires no API key.

From the repository root, build and prepare an isolated lab:

```bash
LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-08.XXXXXX")
go build -o "$LAB/tiny-agent" ./cmd/tiny-agent
cp -R skills "$LAB/skills"
mkdir "$LAB/learned-skills"
cd "$LAB"
pwd
```

Run the remaining live exercises in the same lab. It contains disposable copies of the predefined skills and an empty learned-skill directory. Do not use real credentials, production incident data or personal information in skill files or debug logs.

## 2. Learn a new skill

```bash
./tiny-agent -skills ./learned-skills -learn-skills \
  -tool-calls single -debug \
  "Read checkout_errors and explain what we can and cannot conclude. Save the reusable analysis method as a skill named metric-evidence-review. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'."

cat ./learned-skills/metric-evidence-review/SKILL.md
```

Look for:

- `skills: available=0`.
- The metric observation (120 failed requests in the last five minutes, not a unique-user count).
- A `save_skill` call followed by `Saved skill metric-evidence-review; available on next process startup`.
- A new file containing the name, description and reusable instructions. Check that it describes the analysis method without hard-coding the original count.

The recorded model used three calls, as planned. Its final output included the marker with a trailing period. Inspect your generated file; do not manually improve it just to make the next trial succeed. If it contains unexpected or sensitive data, stop and review rather than using it.

If the skill already exists, the tool refuses to overwrite it. Use a new isolated lab for a fresh experiment, not deletion of an existing workspace file.

## 3. Reuse the skill in a different task

```bash
./tiny-agent -skills ./learned-skills \
  -tool-calls single -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

Learning is not enabled, and no earlier Session is restored. Look for:

- `skills: available=1`.
- A `load_skill` call with the generated name.
- A final answer distinguishing failed requests from unique affected customers, ideally with the saved marker.

In the recorded run, the model also tried to look up `failed_payment_requests`. The demo returned `METRIC_NOT_FOUND`; the model acknowledged the failure and answered correctly using the claim. The run took three model calls rather than the anticipated two, and the marker was not an exact standalone line. Record such deviations; there is no need to repeat until the model follows an ideal sequence.

The two core runs used six model calls in total in the real experiment. They show user-directed extraction and transfer, not reliable autonomous learning or cost savings.

## 4. Optional: discover manually authored skills

These are the two original discovery exercises, using the predefined directory copied during setup:

```bash
./tiny-agent -skills ./skills -tool-calls single -debug \
  "Investigate incident demo-42."

./tiny-agent -skills ./skills -tool-calls single -debug \
  "What is HTTP 503? Answer in one sentence."
```

The recorded first task discovered two available skills, loaded `incident-investigation`, performed the incident and metric lookups, and returned a report ending in `Evidence Status: REQUESTS_ONLY`. It used four model calls. The unrelated task answered directly in one model call, without loading a skill.

These are exploratory observations, not guarantees of model routing.

## 5. Deterministic checks (no API calls)

Return to the repository root, then run:

```bash
go test -v ./internal/skill
go test -v ./internal/tool -run 'TestLoadSkill|TestSaveSkill'
go test -v ./internal/agent -run 'TestSkill|TestResumeRejectsPendingSkillWrite'
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
```

The tests exercise parsing, exact lookup, create-only persistence, permission and argument validation, request-only metadata, context budget accounting, ordinary observations, catalog snapshot isolation, disabled behavior, and refusal to resume a pending skill write. Scripted models check the plumbing; they cannot establish semantic extraction or selection quality.

For design limits and exact experimental evidence, see [research notes](../docs/research/08-skills-learning.md) and [specification](../docs/specs/008-skills-learning.md).
