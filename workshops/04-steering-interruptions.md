# Workshop 04 — Steering & Interruptions

Companion to [Part 4](../articles/04-steering-interruptions.md). Use the synthetic demo tools; no real external changes are involved.

## 1. Setup

Go 1.26.1 or newer. Save local changes before switching.

```bash
git fetch origin
git switch main
git pull --ff-only
go mod download
go test ./...
go test -race ./...
go vet ./...
```

For pre-merge review, use `part-04-steering-interruptions` instead. Once v0.4.0 is published, use `git switch --detach v0.4.0` for the frozen implementation. For live calls, configure OPENAI_API_KEY and OPENAI_MODEL as in [Workshop 01](01-agent-loop.md). Live calls can incur charges. Debug logs contain raw synthetic observations.

The interactive CLI accepts commands only while the run is active. EOF ends input, not the run. When the queues are empty at completion, the process exits. The 10-second tool delay below is artificial and cancellable; it makes it easier to type commands before the next safe point.

## 2. Steering

```bash
go run ./cmd/tiny-agent -interactive -tool-delay 10s -debug \
  "Read incident demo-42 and metric checkout_errors using both tools in one batch. Report the findings."
```

If the model requests both tools with read_incident first, type the following during its delay:

```text
/steer Do not read the metric. Report only the incident information.
```

Look for steering: queued, the incident observation, tool skipped: read_metric, steering: applied, and a subsequent inference. Verify that the metric handler was not dispatched. A model may request a different batch or repeat the incident read; these are meaningful outcomes, not deterministic test failures. If the model returns only one call, that run does not demonstrate mid-batch skipping.

## 3. Follow-up

```bash
go run ./cmd/tiny-agent -interactive -tool-delay 10s -debug \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

During the first tool delay, type:

```text
/follow Summarize the findings in Chinese.
```

Check that the first answer appears before follow-up: starting next task, that the step counter restarts, and that the second answer preserves the impact, unknown affected-user count and 120 failed requests in five minutes (not unique users). In the recorded trace the second task needed no additional tool calls. That is not guaranteed.

## 4. Cancellation

Start the command from section 2 again. During the first tool delay, type:

```text
/cancel
```

Expect context canceled, no completed observation for the delayed call, and no later tool dispatch. go run reports exit status 1. This is a cooperative synthetic delay, not an external side-effect rollback test.

## 5. Deterministic checks

```bash
go test -v ./cmd/tiny-agent
go test -v ./internal/agent -run 'TestSteering|TestFollowUp|TestCancellation|TestTaskCompletion|TestConcurrentAdmission'
go test -v ./internal/contextmanager
go test -v ./internal/llm -run TestOpenAICancellationInFlight
go test -race ./internal/agent -run TestConcurrentAdmissionAtRunExit -count=100
```

Inspect [steering.go](../internal/agent/steering.go), [followup.go](../internal/agent/followup.go), [agent.go](../internal/agent/agent.go) and [interactive.go](../cmd/tiny-agent/interactive.go). Check skipped-result correlation, pinned instructions, task budget reset, callback ordering and admission closure. See [research notes](../docs/research/04-steering-interruptions.md) for the observed traces and limitations.

## Optional: steering with compaction

Use the following command twice, first with budget 450, then with budget 355:

```bash
go run ./cmd/tiny-agent -interactive -context-budget 355 -compact \
  -tool-delay 10s -trace-usage -trace-estimate -timeout 180s -debug \
  "Investigate demo-42. Read the incident and then its related metric in separate tool calls. Report all findings."
```

During the incident tool delay, type:

```text
/steer Continue the investigation, but report the final findings in Chinese. Clearly distinguish failed requests from affected users.
```

The recorded 450-token run did not compact; the 355-token run did, retained the instruction, and omitted some incident detail. Check actual compaction logs and the no-ID estimate rather than assuming a threshold always triggers compaction. Model and summary behavior vary.

For the timing-dependent budget-conflict exercise, use the command and instruction in [Steering arriving during compaction](../docs/research/04-steering-interruptions.md#steering-arriving-during-compaction). Submit steering only after the auxiliary call begins and before it returns. In the recorded trace the new instruction caused a budget error before the next main request. A fitting rebuild or a missed timing window is also possible. The tool delay does not delay auxiliary inference. See [the two-budget comparison](../docs/research/04-steering-interruptions.md#steering-with-compaction) for detailed usage and limitations.
