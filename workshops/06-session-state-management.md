# Workshop 06 — Session & State Management

Companion to [Part 6](../articles/06-session-state-management.md). Start with session continuity and budget recovery, then optionally reproduce an interrupted read and the two external side-effect windows. All data and tool effects are synthetic.

## 1. Setup

Go 1.26.1 or newer, a macOS/Linux shell, and `jq` for inspecting JSON. Save any local changes before switching versions.

```bash
git fetch origin
git switch --detach origin/part-6-session-state-management
go test ./...
go vet ./...
```

This workshop currently uses the Part 6 development branch; the v0.6.0 tag is not published yet. For a fresh clone and API configuration, see [Workshop 01](01-agent-loop.md). Set OPENAI_API_KEY and OPENAI_MODEL in your environment. Live requests may incur charges.

Build once, then run the executable in a new scratch directory:

```bash
LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-06.XXXXXX")
go build -o "$LAB/tiny-agent" ./cmd/tiny-agent
cd "$LAB"
pwd
```

All commands in sections 2–5 run from this same directory. The CLI creates its own `.tiny-agent/` under the current working directory; it does not use the existing files in your repository. Do not change directories, delete or edit the saved state during recovery. Do not run another process against the same Run, Session or ticket store concurrently. The files and debug logs contain plaintext messages, arguments and observations; use only trusted synthetic data.

The live model may propose a different call sequence or answer differently. Check the actual trace and checkpoint before attempting a resume. The deterministic tests in section 6 do not require an API key.

## 2. Continue a conversation in a second process

```bash
./tiny-agent -session workshop-06 -tool-calls single -debug \
  "Investigate demo-42. First read the incident, then read its related metric. Report how many requests failed."

./tiny-agent -session workshop-06 -debug \
  "How many requests failed? Answer using only the earlier conversation, without calling tools."

jq '{id, message_count: (.history | length)}' \
  .tiny-agent/sessions/workshop-06.json
```

In the recorded experiment, the first process saved six messages after two tool calls and three model calls. The second restored six messages, answered that 120 checkout requests failed in the last five minutes, and saved eight messages without dispatching a tool. The metric counts requests, not unique users.

As a control, use a different Session ID (or omit the session flag):

```bash
./tiny-agent -session workshop-fresh -debug \
  "How many requests failed? Answer using only the earlier conversation, without calling tools."
```

Look for `restored_messages=0`. The control should not have evidence about the metric in its history. An LLM can still guess, so a correct-looking answer alone is not evidence of restored state.

## 3. Recover from budget exhaustion

Start a new session with only two allowed model calls:

```bash
./tiny-agent -checkpoint -session workshop-budget -steps 2 -tool-calls single -debug \
  "Read incident demo-42 first. Then read the metric named in the incident in a separate tool call. Report both results."
```

For the intended sequence (first `read_incident`, then a proposed `read_metric`), the second model call exhausts the budget and the CLI exits with an error. The agent has not dispatched the metric call.

Copy the actual Run ID printed in the checkpoint trace. Replace the placeholder below; do not reuse a Run ID from the article or an earlier experiment.

```bash
BUDGET_RUN='REPLACE_WITH_RUN_ID'
BUDGET_CP=".tiny-agent/checkpoints/$BUDGET_RUN.json"
jq '{ID, Status, Phase, ModelKind, CurrentTask, last_message: .History[-1]}' "$BUDGET_CP"
test ! -e .tiny-agent/sessions/workshop-budget.json && echo "Session not committed"
```

Proceed only if the checkpoint is `failed`, at main `model_returned` with a pending metric call, and the task has consumed 2 of 2 model calls. Inspect History to verify the previous incident observation and the unobserved metric call. If the model completed early or produced a different tool sequence, the run is not the intended experiment; start with a fresh Session ID and use its corresponding file in the checks.

Explicitly extend the saved task budget:

```bash
./tiny-agent -resume "$BUDGET_RUN" -extra-steps 2 -tool-calls single -debug
jq '{ID, Status, Phase, CurrentTask}' "$BUDGET_CP"
jq '{id, message_count: (.history | length)}' \
  .tiny-agent/sessions/workshop-budget.json
```

Verify:

- The original Run ID and Task ID are unchanged.
- The first resumed operation is the pending `read_metric`, not another model call or a repeated `read_incident`. Its Tool Call ID matches the saved proposal.
- Budget extends from 2 to 4 while the consumed count remains 2 at resume. In the recorded run it finishes at 3/4, with one additional model call.
- The final status is `completed` and the Session file is now committed.

Without additional budget, this checkpoint cannot resume. Resume takes no new user input and cannot be combined with `-session`, `-steps` or `-interactive`.

## 4. Optional: recover an interrupted read-only tool

Use a new Run, with no Session. The artificial delay creates time to interrupt the tool after its execution checkpoint has been written.

```bash
./tiny-agent -checkpoint -tool-delay 15s -timeout 180s -tool-calls single -debug \
  "Read incident demo-42 first. Then read the metric named in the incident in a separate tool call. Report both results."
```

Let the incident tool finish. When the trace shows `phase=tool_executing` followed by `tool: read_metric`, press Ctrl-C during the metric delay, before its observation. Wait for the process to exit completely. This is a cooperative interruption of the demo, unlike the abrupt exits in section 5.

Use the interrupted Run's actual ID:

```bash
READ_RUN='REPLACE_WITH_RUN_ID'
READ_CP=".tiny-agent/checkpoints/$READ_RUN.json"
jq '{ID, Status, Phase, ToolCallID, CurrentTask, last_message: .History[-1]}' "$READ_CP"
```

Check that the phase is `tool_executing`, the first unobserved call is the metric tool, and the original model budget has room for a subsequent inference. A successful cancellation normally records `cancelled`; a process that stops before its terminal save may leave `running`. A saved running status is not evidence that a process is alive. If the delay has already elapsed or the checkpoint is at a different phase, repeat with a new Run instead of attempting an unsupported resume.

```bash
./tiny-agent -resume "$READ_RUN" -tool-calls single -debug
jq '{ID, Status, CurrentTask}' "$READ_CP"
```

The original metric call should be dispatched through the existing Runtime, with its permission checked again. In the recorded recovery, only that tool call and one main model call were needed (2/8 → 3/8). The earlier incident observation was reused. A later read could return different data in a real system.

Try resuming the completed Run once more:

```bash
./tiny-agent -resume "$READ_RUN" -debug
```

Expect refusal, without a tool dispatch.

## 5. Optional: recover a side effect with an idempotency key

The opt-in `create_ticket` tool writes to `.tiny-agent/tickets.json`, separate from the agent's checkpoint. It is a synthetic idempotent service with one writer, not an integration with an external ticket system. Keep the same directory and intact ticket file until both exercises are complete.

### A. Exit before writing the ticket

```bash
./tiny-agent -checkpoint -ticket-demo -ticket-crash before-write -debug \
  "Use create_ticket exactly once with title 'Phase 6E before-write'."
echo "exit status: $?"
```

Expect status 2 and the message `ticket demo: abrupt exit before ticket write`. The latest checkpoint should be `running / tool_executing`, with a Tool Call ID and a nonempty idempotency key.

```bash
BEFORE_RUN='REPLACE_WITH_RUN_ID'
BEFORE_CP=".tiny-agent/checkpoints/$BEFORE_RUN.json"
jq '{ID, Status, Phase, ToolCallID, IdempotencyKey, CurrentTask}' "$BEFORE_CP"
BEFORE_KEY=$(jq -er '.IdempotencyKey | select(type == "string" and length > 0)' "$BEFORE_CP")

if [ -f .tiny-agent/tickets.json ]; then
  jq --arg key "$BEFORE_KEY" '.[$key]' .tiny-agent/tickets.json
else
  echo "Ticket store does not exist"
fi
```

The store should not exist in a fresh lab, or the operation's key should not have a record in it. Resume the original invocation, without the fault injection flag:

```bash
./tiny-agent -resume "$BEFORE_RUN" -ticket-demo -debug
jq --arg key "$BEFORE_KEY" '.[$key]' .tiny-agent/tickets.json
jq '{ID, Status, CurrentTask}' "$BEFORE_CP"
```

Verify the resume trace uses the same Tool Call ID and the same key, creates the missing ticket, and completes the original Run. The returned ticket ID matches the persisted record. The recorded run went from 1/8 to 2/8 model calls.

### B. Exit after writing the ticket, before recording the observation

```bash
./tiny-agent -checkpoint -ticket-demo -ticket-crash after-write -debug \
  "Use create_ticket exactly once with title 'Phase 6E after-write'."
echo "exit status: $?"
```

Expect status 2 and `ticket demo: abrupt exit after ticket write, before observation`. It stops at the same `tool_executing` phase, but this time the ticket is already committed.

```bash
AFTER_RUN='REPLACE_WITH_RUN_ID'
AFTER_CP=".tiny-agent/checkpoints/$AFTER_RUN.json"
jq '{ID, Status, Phase, ToolCallID, IdempotencyKey, CurrentTask}' "$AFTER_CP"
AFTER_KEY=$(jq -er '.IdempotencyKey | select(type == "string" and length > 0)' "$AFTER_CP")
jq --arg key "$AFTER_KEY" '.[$key]' .tiny-agent/tickets.json
jq 'length' .tiny-agent/tickets.json
cp .tiny-agent/tickets.json tickets-before-resume.json
```

Confirm the record exists with the expected title before continuing. Note the original ticket ID and keep the snapshot.

```bash
./tiny-agent -resume "$AFTER_RUN" -ticket-demo -debug
jq --arg key "$AFTER_KEY" '.[$key]' .tiny-agent/tickets.json
jq 'length' .tiny-agent/tickets.json
cmp -s tickets-before-resume.json .tiny-agent/tickets.json \
  && echo "Ticket store unchanged" \
  || echo "Ticket store differs; inspect the trace"
jq '{ID, Status, CurrentTask}' "$AFTER_CP"
```

Expected: the original key and ticket ID are reused, the ticket count and file bytes remain unchanged, and the task completes after one new model call. In a fresh lab following these two successful exercises, there are two ticket records, not three. Compare file bytes with `cmp`; on macOS, `shasum -a 256` can also reproduce the recorded hash comparison.

Both exits leave no saved observation for the ticket call. The harness does not decide whether the write occurred; it retries with the original key, and the service determines whether to create or return an existing effect.

A new tool call proposed by the model is a different invocation and gets a different key. If the file differs, inspect the trace for an extra logical call before drawing conclusions. Idempotency is not intent deduplication or exactly-once execution. Recovery assumes the original key, parameters and service scope are preserved.

## 6. Deterministic checks

Return to the repository root in a terminal, not the scratch directory. These tests use scripted models or synthetic storage; they do not need API credentials.

```bash
go test -v ./internal/session ./internal/checkpoint
go test -v ./internal/agent -run 'TestSession|TestCheckpoint|TestResume|TestValidateRecovery'
go test -v ./internal/tool -run 'TestTicketDemoIdempotency|TestKeyedRuntimeRechecksPermission|TestRuntimeRejectsKeyForOrdinaryTool'
go test ./...
go test -race ./...
go vet ./...
```

The tests cover snapshot round trips and isolation, checkpoint ordering and save failures, preserved budgets and partial batches, current permission, invalid or unsupported recovery, keyed recovery before/after a write, a missing original key, and conflicting ticket parameters.

For the final release check, also run `go fmt ./...` before testing and verify `git ls-files '*.go' -z | xargs -0 gofmt -l` prints no filenames. Review any formatting changes with `git diff`. This workshop's commands do not themselves establish that the full suite passed on a specific commit.

See the [research notes](../docs/research/06-session-state-management.md) for the observed live experiments, exact evidence and pending validation; the [specification](../docs/specs/006-session-state-management.md) describes supported recovery phases and limitations.
