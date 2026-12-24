# 010 — Reliability & Observability

[简体中文](../zh-CN/specs/010-reliability-observability.md)

## 10A: Structured execution trace

- The CLI accepts optional `-trace PATH`. The parent directory must exist, and the file must not exist. Open with exclusive creation and mode 0600; startup failure stops execution before any model call. Without the flag, retain the existing behavior.
- Each line is one JSON object with an event name, timestamp, Run ID, current Task ID/Step (if started), and current task model-call counters. Operations have a unique invocation ID, shared by their start and finish events. Finish events carry elapsed milliseconds and outcome.
- Record `run_started` / `run_finished` (including accepted resume attempts), `model_started` / `model_finished` (main and compaction), and `tool_started` / `tool_finished` at actual model and Runtime invocation boundaries. Record `tool_skipped` for existing steering skips. Configuration/preflight rejections outside the run are not traced.
- Model usage is provider-observed, omitted if unavailable; cached tokens are omitted when not reported. Model finish describes the provider invocation, not subsequent harness validation.
- Runtime returns typed failure metadata independently of the observation format. An ordinary error observation is a tool failure, even if the run ultimately succeeds. Permission/approval rejection is distinguished from execution failure. A fatal keyed handler error may leave the external outcome unknown. A successful batch observation may include a failed child; inspect the child run events.
- Child runs have their own IDs and include the parent Run ID, delegation Tool Call ID and operation ID. The one trace writer serializes concurrent writes. Count model invocation events across runs, not the sum of task counters (parent counters already include settled child costs).
- Trace does not store raw prompts, history, tool arguments, observations, API keys, idempotency keys or raw error messages. Identifiers and tool/model names are still metadata and may be sensitive; treat the file accordingly.
- The run finish reflects Agent.RunWithState/Resume completion including final checkpoint and in-memory Session update, not the CLI's later Session-file save. Trace writes are independent, best effort, and not fsynced or used for recovery. On normal CLI return, report trace write/close failures without changing the run result. An abrupt exit may leave an unmatched start or incomplete final line.

No automatic retries, new recovery phases, metrics service, monetary cost estimation, replay engine, or new dependencies.

## 10B: Deterministic integration tests

- Exercise the actual checkpoint store, keyed ticket handler, Agent/Resume and trace writer together using temporary directories and a fake model. Inject a failed checkpoint callback before dispatch and after successful tool execution, respectively.
- Before dispatch failure: stop with the checkpoint error; preserve the preceding loadable snapshot, do not dispatch the tool or call the model again, and emit a failed Run without a tool-start event.
- After tool success but before observation persistence: preserve the last in-flight snapshot and its key. Load from disk into a new Agent with fresh registration and trace writer. Resume the pending call, reuse the original result without modifying the ticket file, preserve Run/Task IDs and consumed budget, complete the Run and save its terminal state. The two invocations share a logical tool-call ID but have different operation IDs.
- These are tests of existing execution contracts, not a change in production recovery semantics. No provider calls or new fault-injection framework. They do not simulate an OS/process crash or prove crash durability.

## 10C: Offline evaluation

- Reuse recorded 8C, 9A (original and same-prompt retest), and 10A tasks; do not call the provider again.
- Assess semantic correctness and instruction following manually from the task, output and recorded evidence. Use trace/log counts for efficiency; do not infer unreported token usage or latency. Keep failures and deviations, including partial successes.
- Record the criteria, case judgments and limits in the research notes. A successful Run or tool call is not a sufficient condition for a successful task; one observed before/after comparison is not evidence of a general improvement.
- No production code, judge model, automatic scoring service or evaluation framework.
