# Part 6 — Session & State Management

## Phase 6A: Conversation continuity

Source: author-provided terminal output, 2026-12-17 (Singapore time), on branch
`part-6-session-state-management`, implementation commit `7537a26`. The model
name and token usage were not supplied. These are live API observations, not
deterministic test-suite or CI results.

All questions use the synthetic incident demo-42. The first run obtained the
metric using tools; the follow-up and controls explicitly requested no tools.

| Experiment | Restored messages | Model calls | Tool calls executed | Saved messages | Actual result |
| --- | ---: | ---: | ---: | ---: | --- |
| 1a: demo-6a, initial | 0 | 3 | 2 | 6 | 120 failed checkout requests in the last 5 minutes |
| 1b: demo-6a, next process | 6 | 1 | 0 | 8 | Same count and time window |
| 2: fresh-6a | 0 | 1 | 0 | 2 | Unable to determine without data |
| 3: no session | — | 1 | 0 | — | Unable to determine without data |
| 4: failure-6a, steps=2 | 0 | 2 | 1 | No file | Model call budget exhausted |

### Experiment 1 — Same session

Commands:

```bash
go run ./cmd/tiny-agent -session demo-6a -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
go run ./cmd/tiny-agent -session demo-6a -debug \
  "How many requests failed? Answer without calling tools."
```

Observed logs (call IDs retained for correlation):

```text
session: id="demo-6a" restored_messages=0
step 1: model
step 1: tool calls=1
tool: read_incident
  call_id="call_AHHQROo3a80fcQFoAgSBsJn8" arguments="{\"id\":\"demo-42\"}"
  observation[call_AHHQROo3a80fcQFoAgSBsJn8]="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: model
step 2: tool calls=1
tool: read_metric
  call_id="call_84ulHlhcIkm5ymjaMHJMWs6m" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_84ulHlhcIkm5ymjaMHJMWs6m]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
step 3: model
step 3: tool calls=0
session: id="demo-6a" saved_messages=6
The incident "demo-42" reports that checkout requests are failing for some users, although the exact affected user count is unknown. The related metric, "checkout_errors," indicates that there were 120 failed checkout requests in the last 5 minutes.

session: id="demo-6a" restored_messages=6
step 1: model
step 1: tool calls=0
session: id="demo-6a" saved_messages=8
There were 120 failed checkout requests in the last 5 minutes.
```

The saved history excludes the system prompt. The first run contains one user
message, two assistant/tool pairs, and a final assistant answer (6 messages).
The second run adds a user and assistant message (8). The actual raw JSON
content was not supplied; counts were observed in logs.

### Experiments 2 and 3 — Isolation and default behavior

```bash
go run ./cmd/tiny-agent -session fresh-6a -debug \
  "How many requests failed? Answer without calling tools."
go run ./cmd/tiny-agent -debug \
  "How many requests failed? Answer without calling tools."
```

```text
session: id="fresh-6a" restored_messages=0
step 1: model
step 1: tool calls=0
session: id="fresh-6a" saved_messages=2
I'm unable to provide information about the number of failed requests without accessing the relevant data through tools. If you have a specific incident or metric in mind, please provide more details so I can assist you better.

step 1: model
step 1: tool calls=0
I'm unable to provide the number of failed requests without accessing specific data or metrics through the available tools. If you have a specific incident or metric in mind, please provide additional details, and I can retrieve the information for you.
```

Both controls lacked the evidence available in the original session. The
responses support continuity and isolation under the tested conditions; they
do not guarantee model behavior on every invocation.

### Experiment 4 — A failed run has no committed session

```bash
go run ./cmd/tiny-agent -session failure-6a -steps 2 -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
ls -la .tiny-agent/sessions/
cat .tiny-agent/sessions/failure-6a.json
```

```text
session: id="failure-6a" restored_messages=0
step 1: model
step 1: tool calls=1
tool: read_incident
  call_id="call_YLeWTACoAwHOW2m46xQa5FQi" arguments="{\"id\":\"demo-42\"}"
  observation[call_YLeWTACoAwHOW2m46xQa5FQi]="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: model
step 2: tool calls=1
model call budget exhausted
exit status 1

total 16
drwx------@ 4 armstrong  staff   128 Dec 17 15:26 .
drwx------@ 3 armstrong  staff    96 Dec 17 15:25 ..
-rw-------@ 1 armstrong  staff  1786 Dec 17 15:25 demo-6a.json
-rw-------@ 1 armstrong  staff   439 Dec 17 15:26 fresh-6a.json
cat: .tiny-agent/sessions/failure-6a.json: No such file or directory
```

The second model response proposed read_metric, but its handler was not
executed because the call budget was exhausted. Earlier evidence and the
unexecuted proposal existed in memory, but no session was committed. This is
an intentional 6A boundary, not a crash-recovery test. A failed run against an
existing session was not tested live.

## Phase 6B: Explicit execution state

The author agreed to the full-snapshot approach: a run starts with a copy of
session history, executes against its own history, and commits to the session
only when the entire run succeeds. This keeps the existing behavior. The
next change captures the previously implicit state in memory, without
checkpointing, resume, or a new CLI flag.

Open questions for subsequent phases: durable checkpoint boundaries, pending
tool calls, interrupted side effects, grant recovery, and explicit additional
budget on resumption. No resume behavior is established by these experiments.

Author-provided terminal output on 2026-12-17 after fast-forward to
`6135ad9`: `go fmt ./...` produced no file names, `go test ./...` reported
all seven packages OK (cmd/tiny-agent, agent, contextmanager, llm, permission,
session, tool), and `go vet ./...` produced no diagnostics. No race check or
CI result was provided. Phase 6B regression is confirmed by author output.

## Phase 6C: planned experiments (not yet run)

The author agreed to operation-level checkpoints, opting in through
`-checkpoint`, keeping only the latest JSON snapshot per run. Persist before
and after each main/compaction model and tool call; record terminal status
separately from operation phase. No resume or replay.

### Success

```bash
go run ./cmd/tiny-agent -checkpoint -session checkpoint-ok -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
```

Expect one checkpoint file for the run ID logged on stderr, terminal
Status=completed, Phase=model_returned, and all tool observations.
Inspect via `cat .tiny-agent/checkpoints/<RunID>.json`.

### Budget failure

```bash
go run ./cmd/tiny-agent -checkpoint -session checkpoint-budget -steps 2 -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
```

If the model follows the 6A sequence, expect Status=failed,
Phase=model_returned, two model calls and the unexecuted second tool proposal
in History. Unlike 6A the run snapshot survives, but no new completed session
is committed. Reuse neither session ID for a clean experiment.

### Cancellation during tool dispatch

```bash
go run ./cmd/tiny-agent -checkpoint -tool-delay 15s -debug \
  "Read incident demo-42 using the read_incident tool."
```

After the tool_executing checkpoint is logged, press Ctrl-C during the
artificial delay. Expect cancelled status with tool_executing phase and no
observation if the tool is cancelled before returning. This tests cooperative
cancellation, not a hard process crash or external side effect.

### Checkpoint disabled

Repeat without `-checkpoint`. Expect no new checkpoint file or checkpoint
trace. The user-facing answer remains the normal CLI output.

Unit tests inject checkpoint write failure without touching real external
services. Live results, formatting, tests, vet and race checks are pending.

## Phase 6D: execution recovery (design confirmed; implementation draft)

The author identified two previous failure scenarios as the recovery inputs:
a main model return with exhausted budget (the proposed read_metric has no
observation), and an interrupted tool_executing checkpoint. The latter may
have an unknown outcome; only declared read-only pending tools may be
dispatched. The raw 6C checkpoint files and full terminal traces were not
available in this workspace, so the 6C results are not independently verified.

### Experiment 1 — Extend the original task budget

The author supplied the following run ID for the budget failure. After the
code is installed on the original machine, with the old process stopped:

```bash
go run ./cmd/tiny-agent -resume YKACZUR3KPUM7QI7XEZUKFZUJB -extra-steps 2 -debug
```

If the checkpoint is present with MaxModelCalls=2 and ModelCalls=2 and has
a pending read_metric, expect MaxModelCalls=4, unchanged consumed calls at
tool dispatch, and one new main model call (ModelCalls=3) if the model
finishes immediately. Check original run/task IDs, a new metric observation,
and absence of repeated read_incident dispatch. Do not assume the model
will finish in exactly one call.

### Experiment 2 — Resume an interrupted read-only tool

Use the existing tool_executing checkpoint's ID; confirm the original
process has stopped and the associated session file, if any, is absent.

```bash
go run ./cmd/tiny-agent -resume <RunID> -debug
```

Add explicit extra steps only if remaining model budget is insufficient.
Expect the unobserved read-only call to be executed through the current
runtime; earlier observations must remain intact. Inspect the final
checkpoint and compare the tool and model traces. Cooperative cancellation
is not evidence that a hard crash or external side effect is recoverable.

No actual live recovery results are claimed yet. The implementation patch
was prepared against the matching 6C source files; this workspace lacks a
Go compiler/gofmt and a full checkout. The deterministic tests have been
written but not run, and Go formatting and vet are unverified.
