# Part 6 — Session & State Management

[简体中文](../zh-CN/research/06-session-state-management.md)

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
The second run adds a user and assistant message (8). Counts were originally
observed in logs and later corroborated by the author's [saved demo-6a
Session](examples/part-6/sessions/demo-6a.json).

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

## Phase 6C: experiment plan and subsequent evidence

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
services. The author later confirmed the full Go checks on the 6D branch.
The two incomplete checkpoints are evidenced by the successful 6D recovery
experiments below. The author later supplied a [completed normal-run
checkpoint](examples/part-6/checkpoints/5MKCHZMEFAQJ37GKG747EVMHMU.json)
and matching [Session](examples/part-6/sessions/checkpoint-ok.json) (3/8
model calls). The original incomplete checkpoints and full checkpoint-order
traces are not available; disabled-control and race checks are not recorded.

## Phase 6D: execution recovery (validated)

Source: author-provided terminal output and regression confirmation,
2026-12-18 (Singapore time), on `part-6-session-state-management` following
implementation commit `8c3dcf2`. The archived checkpoints are completed
end-state snapshots, not the original incomplete snapshots, so the initial
conditions are taken from the author's earlier experiment descriptions and
the observed resume traces. Both invocations
used the synthetic demo data. Model name and token usage were not supplied.

### Experiment 1 — Extend the original task budget

The budget-failure checkpoint had a pending read_metric proposal after
two model calls. The original maximum budget was 2; the session
`checkpoint-budget` had not been committed.

```bash
go run ./cmd/tiny-agent -resume YKACZUR3KPUM7QI7XEZUKFZUJB -extra-steps 2 -debug
```

Observed terminal output:

```text
session: id="checkpoint-budget" restored_messages=0
resume: run="YKACZUR3KPUM7QI7XEZUKFZUJB" task=1 model_calls=2 max_model_calls=4 pending_tools=1
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=tool_executing task=1 step=2 model_calls=2 model_kind="" tool_call_id="call_lOdBL1jpbmsPnpFumnvnBW3V"
tool: read_metric
  call_id="call_lOdBL1jpbmsPnpFumnvnBW3V" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_lOdBL1jpbmsPnpFumnvnBW3V]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=tool_returned task=1 step=2 model_calls=2 model_kind="" tool_call_id="call_lOdBL1jpbmsPnpFumnvnBW3V"
step 3: model
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=model_calling task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
step 3: tool calls=0
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=completed phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
session: id="checkpoint-budget" saved_messages=6
The incident "demo-42" involves failing checkout requests for some users, with 120 failed checkout requests recorded in the last 5 minutes. The affected user count is currently unknown.
```

Result: PASS. The resume trace shows the same Run ID, Task 1 and Step 2.
The restored consumed budget is 2 and the explicitly extended maximum is 4.
The missing metric observation is appended without a new main model call
or a repeated read_incident dispatch; the next model call is at Step 3.
The task finishes with ModelCalls=3, remaining budget=1, and the session
commits six history messages. The initially empty session does not mean
the recovered Run history is empty: it comes from the checkpoint.

### Experiment 2 — Resume an interrupted read-only tool

The author located the unfinished checkpoint with:

```bash
jq -r 'select(.Phase == "tool_executing") |
  [.ID, .Status, .Phase, .ToolCallID] | @tsv' \
  .tiny-agent/checkpoints/*.json
```

Observed:

```text
E7YVBKJ6WHBT45KRZGKCE3SUEQ      running tool_executing  call_0pLGOIiqAdzTBzXs5TdDPn4R
```

With the original process stopped, the author resumed without adding budget:

```bash
go run ./cmd/tiny-agent -resume E7YVBKJ6WHBT45KRZGKCE3SUEQ -debug
```

Observed terminal output:

```text
resume: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" task=1 model_calls=2 max_model_calls=8 pending_tools=1
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=tool_executing task=1 step=2 model_calls=2 model_kind="" tool_call_id="call_0pLGOIiqAdzTBzXs5TdDPn4R"
tool: read_metric
  call_id="call_0pLGOIiqAdzTBzXs5TdDPn4R" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_0pLGOIiqAdzTBzXs5TdDPn4R]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=tool_returned task=1 step=2 model_calls=2 model_kind="" tool_call_id="call_0pLGOIiqAdzTBzXs5TdDPn4R"
step 3: model
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=model_calling task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
step 3: tool calls=0
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=completed phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
The incident **demo-42** indicates that checkout requests are failing for some users, with an affected user count that is unknown. The related metric shows that there have been **120 failed checkout requests** in the last **5 minutes**. Please note that this is a count of requests, not unique users.
```

Result: PASS. The running snapshot was accepted at tool_executing.
The same pending call ID was dispatched, its read-only observation was saved,
and there was one new main model call at Step 3. No repeated read_incident
dispatch appears in the recovery trace. The maximum budget remained 8 and
the consumed budget increased from 2 to 3 (remaining: 5). The final
checkpoint trace reports completed. No session is associated with this run.

### Comparison and conclusion

| Evidence | Experiment 1 | Experiment 2 |
| --- | --- | --- |
| Recovery boundary | model_returned (author-described budget failure) | tool_executing (observed running checkpoint) |
| Pending tool before resume | Not dispatched | Outcome unknown |
| Additional maximum model calls | 2 | 0 |
| MaxModelCalls before / after | 2 / 4 | 8 / 8 |
| ModelCalls before / after | 2 / 3 | 2 / 3 |
| Remaining calls after completion | 1 | 5 |
| Task ID / Step before / after | 1 / 2 → 3 | 1 / 2 → 3 |
| New tool calls / main model calls | 1 / 1 | 1 / 1 |
| Previous read_incident dispatched again | No | No |
| Final status | completed | completed |
| Session | Six messages saved | None |

Both experiments support the same continuation path: restore the pending
tool batch from History, dispatch only the missing read-only call through
the existing runtime, and continue the original model loop with its preserved
counters. Recovery decisions do not require another model invocation.
A saved Run can outlive its process. A running checkpoint is not evidence
that the original process is still running or has stopped; the caller must
ensure it has stopped.

The second experiment proves recovery from an interrupted tool boundary,
not whether the original tool handler executed or whether it committed an
external effect. A missing observation cannot distinguish those outcomes.
Read-only replay is allowed by trusted configuration, not by the model;
read-only tools may return newer data at another time. There is no
exactly-once guarantee, automatic failure detection, concurrent-resume
protection, session version/CAS or recovery at unsupported phases.

### Regression verification

On 2026-12-18 the author confirmed that `go fmt ./...`,
`go test ./...` and `go vet ./...` passed locally on the implementation
branch. This is author confirmation rather than independently captured
command output; the local working tree showed a modification marker in
the experiment prompt, so byte-for-byte equivalence to the remote commit
after formatting is not established. No gofmt -l, race or CI output
was supplied. The deterministic suite covers identity and budget, partial
batches, permission rechecking, unsafe calls, malformed or unsupported
checkpoints and load behavior. Two representative live 6D experiments
passed. External side-effect recovery remains open for the next study.

## Phase 6E: side effect recovery

### Question and design alternatives

A tool_executing checkpoint is an intention, not evidence that an external
effect has committed. Crashing before ticket creation and crashing after
creation but before persisting the tool Observation can leave the same
Agent snapshot.

| Approach | Requirement | Limitation |
| --- | --- | --- |
| Refuse and inspect manually | No service capability | User intervention |
| Query operation status | Authoritative external result/status | Missing or delayed status may still be ambiguous |
| Retry with original idempotency key | Service couples key to the effect and result | Same request and service scope required |

The author agreed to keyed retry, with refusal as the fallback and real
status queries deferred. Replay safety depends on the invocation, not just
the tool's name: upgrading a previously unkeyed mutation to a keyed handler
cannot retroactively make it safe. The Harness supplies the key on the
first dispatch and persists it in the checkpoint before dispatch; the
existing Runtime enforces permission and passes the key separately from
model arguments. A random key generated once per invocation avoids relying
on model-generated call IDs being unique across steps.

See [references](../references.md#part-6--side-effect-recovery) for the
external design context. Neither this fixture nor its local atomic rename
is a production distributed transaction. The mock ticket store is an
independent local file containing both the operation key and ticket result;
it is not a new Agent state store.

### Experiment 1 — Exit before ticket creation

Use the same repository and intact ticket store for both invocations.
Do not delete existing records; inspect the new operation's own key.
Run with a tool-capable model and the existing API environment.

```bash
go run ./cmd/tiny-agent -checkpoint -ticket-demo -ticket-crash before-write -debug \
  "Use create_ticket exactly once with title 'Phase 6E before-write'."
```

Expect abrupt exit after tool_executing with one persisted nonempty
IdempotencyKey. The ticket for this key must not exist in the store.
Use the Run ID printed in the log (without restarting the original run):

```bash
RUN_ID=<run-id>
KEY=$(jq -r '.IdempotencyKey' ".tiny-agent/checkpoints/${RUN_ID}.json")
test ! -e .tiny-agent/tickets.json || jq --arg key "$KEY" '.[$key]' .tiny-agent/tickets.json
go run ./cmd/tiny-agent -resume "$RUN_ID" -ticket-demo -debug
jq --arg key "$KEY" '.[$key]' .tiny-agent/tickets.json
```

Expected: one new record for the original key; same Run/Task IDs, original
model budget and a new Observation followed by the continuing model loop.
If the remaining model budget is exhausted, explicitly add extra steps.

### Experiment 2 — Exit after ticket creation, before Observation

```bash
go run ./cmd/tiny-agent -checkpoint -ticket-demo -ticket-crash after-write -debug \
  "Use create_ticket exactly once with title 'Phase 6E after-write'."
```

Expect the same tool_executing phase (with no Observation) but now the
separate ticket store already contains the committed ticket for the key.

```bash
RUN_ID=<new-run-id>
KEY=$(jq -r '.IdempotencyKey' ".tiny-agent/checkpoints/${RUN_ID}.json")
jq --arg key "$KEY" '.[$key]' .tiny-agent/tickets.json
shasum -a 256 .tiny-agent/tickets.json
go run ./cmd/tiny-agent -resume "$RUN_ID" -ticket-demo -debug
jq --arg key "$KEY" '.[$key]' .tiny-agent/tickets.json
shasum -a 256 .tiny-agent/tickets.json
```

Expected: the returned ticket ID and title match the existing record; the
file hash is unchanged by the replay if the model does not issue another
logical ticket creation. The tool observation is now saved and the original
task can finish. Compare the trace rather than assuming the model always
terminates immediately.

The explicit crash flag exits the process without running ordinary cleanup;
it is a deterministic demonstration of these windows, not a power-loss,
network or concurrency test. The synthetic key map has no expiry. A new
model-proposed call is a different logical operation and may create a new
ticket; the mechanism does not deduplicate semantic intent.

### Verification status

Deterministic tests were added for both windows using cooperative cancellation
and fresh tool instances; a keyed checkpoint round trip, newly generated key
on a not-yet-dispatched call, keyless in-flight refusal, removal of current
keyed capability, permission recheck, and same-key payload conflict.
The two live CLI experiments passed on 2026-12-18 (Singapore time), as
reported by the author. Final Go formatting, tests, race tests and vet were
later confirmed locally by the author on 2026-12-19; see the release-candidate
validation below. The successful CLI runs alone are not a substitute for
those checks.

### Observed experiment results (2026-12-18)

Source: author-provided live CLI output on branch
`part-6-session-state-management`, Phase 6E implementation commit
`62c7aee`. The following are selected trace lines; the commands and
expected behaviors above are retained for reproduction. Model name and
token usage were not provided.

| Observation | Experiment 1: before-write | Experiment 2: after-write |
| --- | --- | --- |
| Run ID | `3YBIQILNSUI2RBVOUIHTJ2THET` | `R3P46GHGRN23VO6QD23LDVPYZB` |
| Task ID | 1 | 1 |
| Tool call ID | `call_C0jukkDwNHp3FCm903nRZCQh` | `call_V5v7SqptFmGDdJJJqKrSn40x` |
| Idempotency key | `6MTW5YFGOBA6VD4EQGI6J6MK23` | `QHTKF6VKYW3PEFFUCYTX5JYHTE` |
| Ticket at exit | Store did not exist | Already committed |
| Ticket ID after recovery | `4A3JIB4MKKTEA23H756SETGFH6` | `34LEFEEFCWBQAB22C6MDEUPV3T` (unchanged) |
| Model budget used / maximum | 1/8 → 2/8 | 1/8 → 2/8 |
| Final checkpoint | completed | completed |
| Result | PASS: missing effect created | PASS: original effect/result reused |

**Experiment 1 — before-write**

The process exited at the persisted tool_executing boundary:

```text
checkpoint: run="3YBIQILNSUI2RBVOUIHTJ2THET" status=running phase=tool_executing task=1 step=1 model_calls=1 model_kind="" tool_call_id="call_C0jukkDwNHp3FCm903nRZCQh"
  idempotency_key="6MTW5YFGOBA6VD4EQGI6J6MK23"
ticket demo: abrupt exit before ticket write
exit status 2
Ticket store does not exist
```

Resumption with `-resume 3YBIQILNSUI2RBVOUIHTJ2THET -ticket-demo -debug`
reused the original call and key before invoking the model:

```text
resume: run="3YBIQILNSUI2RBVOUIHTJ2THET" task=1 model_calls=1 max_model_calls=8 pending_tools=1
checkpoint: run="3YBIQILNSUI2RBVOUIHTJ2THET" status=running phase=tool_executing task=1 step=1 model_calls=1 model_kind="" tool_call_id="call_C0jukkDwNHp3FCm903nRZCQh"
  idempotency_key="6MTW5YFGOBA6VD4EQGI6J6MK23"
tool: create_ticket
  observation[call_C0jukkDwNHp3FCm903nRZCQh]="Created ticket 4A3JIB4MKKTEA23H756SETGFH6: Phase 6E before-write"
step 2: model
checkpoint: run="3YBIQILNSUI2RBVOUIHTJ2THET" status=completed phase=model_returned task=1 step=2 model_calls=2 model_kind="main" tool_call_id=""
```

Store lookup after resume:

```json
{
  "id": "4A3JIB4MKKTEA23H756SETGFH6",
  "title": "Phase 6E before-write"
}
```

**Experiment 2 — after-write**

The checkpoint was again tool_executing, but the store already contained
the result before resumption:

```text
checkpoint: run="R3P46GHGRN23VO6QD23LDVPYZB" status=running phase=tool_executing task=1 step=1 model_calls=1 model_kind="" tool_call_id="call_V5v7SqptFmGDdJJJqKrSn40x"
  idempotency_key="QHTKF6VKYW3PEFFUCYTX5JYHTE"
ticket demo: abrupt exit after ticket write, before observation
exit status 2
```

```json
{
  "6MTW5YFGOBA6VD4EQGI6J6MK23": {
    "id": "4A3JIB4MKKTEA23H756SETGFH6",
    "title": "Phase 6E before-write"
  },
  "QHTKF6VKYW3PEFFUCYTX5JYHTE": {
    "id": "34LEFEEFCWBQAB22C6MDEUPV3T",
    "title": "Phase 6E after-write"
  }
}
```

Resumption with `-resume R3P46GHGRN23VO6QD23LDVPYZB -ticket-demo -debug`:

```text
resume: run="R3P46GHGRN23VO6QD23LDVPYZB" task=1 model_calls=1 max_model_calls=8 pending_tools=1
checkpoint: run="R3P46GHGRN23VO6QD23LDVPYZB" status=running phase=tool_executing task=1 step=1 model_calls=1 model_kind="" tool_call_id="call_V5v7SqptFmGDdJJJqKrSn40x"
  idempotency_key="QHTKF6VKYW3PEFFUCYTX5JYHTE"
tool: create_ticket
  observation[call_V5v7SqptFmGDdJJJqKrSn40x]="Created ticket 34LEFEEFCWBQAB22C6MDEUPV3T: Phase 6E after-write"
step 2: model
checkpoint: run="R3P46GHGRN23VO6QD23LDVPYZB" status=completed phase=model_returned task=1 step=2 model_calls=2 model_kind="main" tool_call_id=""
```

The ticket count after resume was 2 (the two experiments' records).
SHA-256 before and after resume was identical:

```text
5ea66b9c49ad5e8f878786776e97ab28e214c9bd307d63f20749fa6cacaff5e1  .tiny-agent/tickets.json
```

**Conclusion:** Both crash windows leave an unobserved tool invocation.
The Harness need not determine whether the first dispatch committed.
It retains the original operation identity and the service either
creates the missing result or returns the existing result. The same
Run ID, Task ID and model budget were retained in both runs; only one
new model call followed the recovered tool Observation. In experiment 2
the tool is dispatched again, but the persisted business effect is not
duplicated. This is invocation-level idempotency in a sequential fixture,
not a guarantee of exactly-once execution, power-loss durability,
concurrent recovery or arbitrary external side-effect recovery.

## Archived execution records (2026-12-18)

The author supplied [ten actual JSON records](examples/part-6/README.md):
four completed Session files, five completed Run checkpoints and the two-ticket
synthetic store. All were reviewed before publication and preserved byte-for-byte.
Checks confirmed complete tool-call/result correlation, matching Session and
Run histories (excluding the system prompt), the final budgets, the ticket IDs,
and the previously observed ticket-store SHA-256. These files provide final-state
evidence alongside the original debug logs, not new live experiments or CI results.

## Final release-candidate validation (2026-12-19)

Source: author's local terminal output, Singapore time, on
`part-6-session-state-management`. All eight packages reported cached
success for both ordinary and race-enabled tests:

```bash
go fmt ./...
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
git status --short
```

Formatting, vet and gofmt-list checks produced no diagnostics. The working
tree initially contained two Go formatting-only modifications. The author
committed them, rebased onto documentation/sample-record commit
`505836f`, and pushed `b1908b7`. The remote diff confirms only alignment
in resume tests and removal of an extra blank line in the CLI. The local
test results were cached; these are author-provided results, not new
independently executed tests in the assistant workspace.

### Default-mode live smoke test

The author ran the original noninteractive flow without session,
checkpoint, ticket or permission overrides:

```bash
go run ./cmd/tiny-agent -debug \
  "Investigate demo-42 and look up its related metric."
```

Observed trace:

```text
step 1: model
step 1: tool calls=1
tool: read_incident
  call_id="call_OwJ689AYtzwasVSxpZ8CDkuu" arguments="{\"id\":\"demo-42\"}"
  observation[call_OwJ689AYtzwasVSxpZ8CDkuu]="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: model
step 2: tool calls=1
tool: read_metric
  call_id="call_VcGqhSvYYL1JTcIeZnKIkOmd" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_VcGqhSvYYL1JTcIeZnKIkOmd]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
step 3: model
step 3: tool calls=0
The investigation of incident **demo-42** reveals that there are failures in checkout requests affecting an unknown number of users. The related metric indicates that there have been **120 failed checkout requests** in the last **5 minutes**. Please note that this request count does not represent unique users.
```

Result: PASS. The default trace retains the three-model/two-tool sequence
and terminates normally. No session or checkpoint messages were emitted;
this is not an independent before/after file-directory inspection. The
answer preserves the observed metric and distinguishes failed requests from
affected users. Model name and provider usage were not supplied.

The author reviewed the article and diagrams. The archived JSON records
and earlier recovery observations remain the evidence for recovery behavior;
this is an additional regression smoke test. No further feature expansion
was planned for Part 6. See the publication record below for the subsequent CI and tag verification.

A limited pre-release scan of 52 changed files (including the release
candidate documentation) found no matches for common OpenAI API key, GitHub
token, AWS access-key or private-key patterns. The reviewed JSON samples
contain only synthetic data. Relative links in the updated documentation
resolved to repository files. This is not a comprehensive security or Git
history audit.

### Publication — v0.6.0

The final release-preparation commit `63960d6` passed [PR CI 50434343804](https://github.com/yanqian/tiny-agent/actions/runs/50434343804). [PR #6](https://github.com/yanqian/tiny-agent/pull/6) was merged into main on 2026-12-19. [Main CI 50434454774](https://github.com/yanqian/tiny-agent/actions/runs/50434454774) passed on the merge commit. The author pushed the annotated [v0.6.0](https://github.com/yanqian/tiny-agent/tree/v0.6.0) tag; the remote tag was checked and resolves to the exact merge commit `175ac809e7ef9405c2d406935914859b92d0cc8f`. Final release documentation is maintained on main without moving the published tag. Part 6 is complete; Memory Lifecycle is the next planned stage. Concurrent recovery, Session versioning and reconciliation of uncertain non-idempotent effects remain deferred.
