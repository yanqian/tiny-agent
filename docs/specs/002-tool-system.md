# Part 2 — Tool System

[简体中文](../zh-CN/specs/002-tool-system.md)

Status: Phase 2A–2E implemented; 32 exploratory live tasks recorded. Final combined-default smoke test passed (author-supplied trace), and target-toolchain CI passed on the code-identical PR revision recorded below. Version tag pending.

## Goal

Improve the existing incident investigation tools without transferring the execution plan to the user. Preserve the original v0.1.0 baseline.

## Phase 2A: contract-only comparison

- Keep the original fixture records, argument schemas, handlers, system message, agent loop and sequential execution unchanged.
- Provide two selectable sets of descriptions: baseline (the exact Part 1 wording) and documented (purpose, parameter meaning/source, preconditions and result semantics).
- Default to baseline during research so existing behavior is preserved.
- Add a CLI flag -tool-contract baseline|documented, before the user prompt.
- Reject invalid variants before contacting the model.
- Test that only tool descriptions change between variants, with identical names, schemas and fixture outcomes.
- Use the same natural user prompt for both variants, same model, same step limit and timeout. Record model calls, tool calls, errors and task outcome for multiple trials.
- A successful task retrieves the metric value, reports 120 failed requests in five minutes, and states that the number of affected users is unknown.

## Phase 2B: runtime extraction

- Introduce a concrete Runtime per run, with NewRuntime, Definitions and Execute.
- Preserve registration order, duplicate/invalid registration rejection, tool schemas, handler behavior and observation strings.
- Agent retains batch protocol validation, model-call budget, call order, logging and history correlation.
- Runtime dispatches a single call, returns recoverable tool errors as text observations, and propagates context cancellation.
- No automatic retries, concurrency, new dependency enforcement or result format changes.
- Test registration, success, unknown tool, invalid arguments, domain error and cancellation. Run the existing regression tests.

## Validation record

Revision 8bc6f215be297b0291bf2faae1562ade0caba8e8: all ten Go files matched the committed Git blob SHA values after formatting. go fmt ./..., gofmt -l ., go test -v ./..., go vet ./..., and CLI help succeeded in an isolated Go 1.23.2 environment. All twelve top-level tests passed. The temporary copy lowered the go.mod version requirement only; repository go.mod remains unchanged at Go 1.26.1. No new live API runs or target-toolchain CI results were obtained.

## Phase 2C: error observation comparison

- Add typed tool failures with stable codes and unchanged legacy error messages.
- Add `-tool-result text|structured` (default text); reject invalid CLI values before model invocation.
- Structured failures include status, tool, original arguments as a string, and error code/message. Successful outputs stay unchanged.
- Keep baseline contract, prompt, fixtures, execution order and budgets fixed for the comparison. No retries or forced recovery.
- Measure correct attribution and corrected lookup among failed-lookup runs; report runs without a failure separately. This tests the envelope and metadata together, not serialization alone.
- Cancellation remains a fatal Go error; call-ID correlation stays in the agent.
- Test legacy text, structured error codes, successful observation equivalence, invalid format, cancellation and agent message correlation. Final regression checks are covered by the PR CI recorded below. Observed live results: both formats recovered in 0/4 runs; correct attribution was 0/4 text versus 3/4 structured, including the pilot. See the research notes.

## Phase 2D: system recovery guidance comparison

- Add -recovery-policy baseline|guided, default baseline; reject invalid values before model invocation.
- Preserve the original system prompt exactly for baseline and zero-value Agent configuration. Guided appends generic recovery instructions.
- Keep baseline tool contract, structured result format, model, user input, fixtures and execution controls fixed.
- No automatic retry, tool-specific hints, dependency enforcement or forced completion. Guidance may affect the initial tool decisions too.
- Measure prevention, conditional recovery among failed-lookup runs, attribution, task completion and model/tool counts separately.
- Test prompt isolation, invalid policy rejection and unchanged termination semantics with scripted models. Live behavior cannot be established by scripted tests. Observed task completion: baseline 1/3, guided 0/3; conditional recovery: baseline 0/2, guided 0/3. See research notes.

## Phase 2E: call generation comparison

- Add -tool-calls multiple|single, default multiple; reject invalid CLI values.
- Multiple omits parallel_tool_calls as before. Single sends false when tools are available. Keep the Model interface and Agent Loop unchanged.
- Reject any single-mode response with more than one tool call before dispatch; never truncate the batch.
- Compare dependent and independent two-tool requests separately, with baseline contract, structured results, baseline recovery, same model and run limits.
- Record call counts, errors and task completion. Report recovery only when an error occurred. No actual concurrency, retries or completion gate added.
- HTTP mock tests cover request JSON and zero/one/multiple response cases. Live comparison recorded; final regression checks are covered by the PR CI recorded below.

## Later candidate phases

After evaluating the contract-only comparison, discuss additional changes:

1. System-level dependency guidance and task-specific completion checks remain open questions.
2. Compare recovery and cost against baseline.

No DAG scheduler, permission manager, external write tools or persistent sessions in this phase. No release tag until verification and approval.

See [research notes](../research/02-tool-system.md) and [workshop](../../workshops/02-tool-system.md).

See the [observed results](../research/02-tool-system.md#observed-results--contract-only-comparison) for limitations and next steps.

## Release candidate defaults

CLI: documented contract, structured error observations, baseline recovery, multiple call generation. Preserve explicit historical variants. Final target-toolchain CI and combined-default smoke test are release gates; both are recorded below. Publish the tag only against the intended merged revision.

## Final default-configuration verification (2026-12-03)

The project author supplied a successful local smoke-test trace using the final CLI defaults (documented / structured / baseline / multiple). Three model invocations, two tool calls, zero tool errors. The first call read incident demo-42, the second read checkout_errors, and the final answer reported 120 failed checkout requests in five minutes with affected-user count unknown. The trace did not include the exact local SHA or model identifier. The previous attempt failed before contacting the model because environment configuration was missing.

The PR head `8f2f52496d38b5507e88c53ecb1ec3025719ce2e` passed [Go checks](https://github.com/yanqian/tiny-agent/actions/runs/47060216504) (formatting, tests and vet using the repository toolchain). The follow-up documentation-only changes do not alter Go sources. This smoke test is separate from the 32 exploratory tasks; it does not establish a general success rate.
