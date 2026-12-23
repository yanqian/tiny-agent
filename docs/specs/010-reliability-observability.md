# 010 — Reliability & Observability

## 10A: Structured execution trace

- The CLI accepts optional `-trace PATH`. The parent directory must exist, and the file must not exist. Open with exclusive creation and mode 0600; startup failure stops execution before any model call. Without the flag, retain the existing behavior.
- Each line is one JSON object with an event name, timestamp, Run ID, current Task ID/Step (if started), and current task model-call counters. Operations have a unique invocation ID, shared by their start and finish events. Finish events carry elapsed milliseconds and outcome.
- Record `run_started` / `run_finished` (including accepted resume attempts), `model_started` / `model_finished` (main and compaction), and `tool_started` / `tool_finished` at actual model and Runtime invocation boundaries. Record `tool_skipped` for existing steering skips. Configuration/preflight rejections outside the run are not traced.
- Model usage is provider-observed, omitted if unavailable; cached tokens are omitted when not reported. Model finish describes the provider invocation, not subsequent harness validation.
- Runtime returns typed failure metadata independently of the observation format. An ordinary error observation is a tool failure, even if the run ultimately succeeds. Permission/approval rejection is distinguished from execution failure. A fatal keyed handler error may leave the external outcome unknown. A successful batch observation may include a failed child; inspect the child run events.
- Child runs have their own IDs and include the parent Run ID, delegation Tool Call ID and operation ID. The one trace writer serializes concurrent writes. Count model invocation events across runs, not the sum of task counters (parent counters already include settled child costs).
- Trace does not store raw prompts, history, tool arguments, observations, API keys, idempotency keys or raw error messages. Identifiers and tool/model names are still metadata and may be sensitive; treat the file accordingly.
- The run finish reflects Agent.RunWithState/Resume completion including final checkpoint and in-memory Session update, not the CLI's later Session-file save. Trace writes are independent, best effort, and not fsynced or used for recovery. On normal CLI return, report trace write/close failures without changing the run result. An abrupt exit may leave an unmatched start or incomplete final line.

10B reliability experiments and 10C evaluation remain separate. No automatic retries, new recovery phases, metrics service, monetary cost estimation, replay engine, or new dependencies.
