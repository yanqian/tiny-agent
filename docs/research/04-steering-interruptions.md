# Steering & Interruptions — 讨论笔记

[简体中文](../zh-CN/research/04-steering-interruptions.md)

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论以消费时机区分 Steering Queue 与 Follow-up Queue：前者在当前任务 Safe Point 注入消息，后者在当前任务结束后消费。倾向通过 UI/API 明确指定投递语义，消息内容与路由分离。这是设计倾向，尚未采纳具体队列实现。

Steering 改变执行意图；Cancellation 尝试终止正在执行的工作，不能保证撤销外部副作用。待研究 Safe Point、并发控制、退出竞态、未执行 Tool Call 拦截、运行中取消和副作用补偿。

相关问题见 [Research Backlog](../questions.md)，外部证据统一登记在 [references.md](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。

## Phase 4A–4B — initial implementation

Author approved conservative interruption: at a safe point, skip every not-yet-started call in the current batch, generate explicit correlated skipped observations, then append new user instructions in FIFO order. Do not interpret the instruction in the harness. In-flight work may finish; cancellation is separate. A mutex-protected single-run queue provides Submit, drain, and atomic final-answer admission closure. A successful submission means queued, not guaranteed processed if the run fails or exhausts its budget. A tool dispatch is committed at its last queue check; input arriving after that check can only affect later calls. No rollback or permission enforcement. Initial integration supports full history only; bounded context plus steering is explicitly rejected until the Part 3 grammar and retention policy are extended. No CLI interactive input yet. Follow-up and lifecycle/error delivery remain future steps. Deterministic tests added; Go execution and CI pending.

## Context integration

The author reported all five initial steering tests and all package race-detector tests passing after checkout of 6c44d36; no vet diagnostic was supplied. The initial full-history restriction is now removed. The author approved pinning all user instructions verbatim, not summarizing or evicting them. Groups validates complete tool batches while allowing user messages and tool-free assistant replies between batches. Sliding window keeps all user messages in order, along with a recent contiguous suffix of complete tool batches. Compaction keeps pinned user messages on both sides of its original-history offset and supplies user instructions separately to the summarizer. User instructions remain authoritative as actual user messages, not summary text. A budget that cannot hold mandatory input fails explicitly. Recheck queued steering after context construction because compaction may have called the model. Pinning all user messages can grow fixed input; conflict resolution, instruction consolidation and permission enforcement remain out of scope. No provider live validation or Go tests for this revision yet.

## Phase 4C.2 — follow-up and task lifecycle

Author reported all contextmanager tests (including pinning/compaction/superseded reply), all five steering tests, and race-detector runs for every package passing on the context-integration checkout. Exact local tree and vet output not separately verified. Author approved inherited history, system prompt, tool runtime and compaction state; per-task model-call budget; shared run timeout; FIFO follow-up. Implemented nested loops and separate explicit FollowUpQueue. At final response, a combined lock decision prioritizes pending steering, then selects a single follow-up, otherwise closes both queues atomically. A message submitted after transition applies to the next task. Existing Run returns only the last answer; prior answers remain in history but may be omitted by bounded selection. Failed runs stop rather than executing queued follow-ups; acceptance is not a delivery guarantee. No idle waiting, queue capacity, total task cap, intermediate-answer callback or persistent session. Added deterministic tests for FIFO/budget reset, steering priority, shared cancellation and compaction continuity. Validation of this revision pending.

## Phase 4D — cancellation and lifecycle validation

Author reported all four Follow-up tests and race-detector tests for all packages passing on the beb5d80 checkout; local tree and vet output not independently verified. Existing context propagation remains the mechanism; no CancellationManager. Add cancellation checks immediately before main dispatch and final-answer admission, optional synchronous OnTaskComplete outside locks, and tests with real concurrent producers and channel barriers. Test cooperative cancellation during model inference and tool execution, a deliberately noncooperative tool that commits a simulated effect despite cancellation, HTTP client cancellation against a local test server, and accepted-or-rejected message accounting at successful exit. Test completion events for superseded replies, sequential tasks, and a later task failure. The completion decision precedes the callback, so the final callback cannot extend an already closed run. Callback may block if misused; caller must return promptly. Neither successful client cancellation nor a canceled Run proves external work was undone. New revision is not yet Go-validated; no live provider calls performed.

## Phase 4D validation and Phase 4E.1 CLI

Author supplied local output after fast-forward to af2dba4: all three in-flight cancellation subtests (including noncooperative tool), task completion ordering and later failure, concurrent exit admission, HTTP adapter cancellation, and all package race-detector tests passed; go fmt and go vet produced no diagnostics in the supplied log. Stress run: go test -race ./internal/agent -run TestConcurrentAdmissionAtRunExit -count=100 passed in 1.294s, 50 trials per invocation = 5,000 trials; no observed race or assertion failure, not exhaustive proof. Local tree not independently verified.

Author approved explicit -interactive command routing and optional synthetic tool delay. CLI reader uses a separate goroutine, no semantic routing or history writes. EOF does not cancel; /cancel cancels the shared context. Each committed task answer prints once via callback. Default mode is unchanged. Artificial delay is cancellable and precedes fixture execution; it creates an observation window, not real tool latency. Stdin may remain blocked until process exit, acceptable only for this one-run CLI. Added routing and cancellation tests; new revision tests and live API experiments pending.

## Phase 4E — live interactive traces

Author-supplied traces from the interactive CLI revision, using full history (no context-budget or compact flags), -tool-delay 10s, -debug and synthetic fixtures. Exact local SHA, model snapshot, usage and timestamps were not recorded. These are three individual demonstrations, not controlled comparisons or latency measurements. The delay precedes the actual fixture handler. [PR CI on 4b2f268](https://github.com/yanqian/tiny-agent/actions/runs/47262397130) passed; latest local CLI race test output has not been supplied.

### Steering

Prompt: Read incident demo-42 and metric checkout_errors using both tools in one batch. Report the findings.

Step 1 returned two calls. read_incident demo-42 dispatched. During its delay, user entered /steer Do not read the metric. Report only the incident information. Queue accepted. Observation: Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors. read_metric explicitly skipped; steering applied. Step 2 returned one call, read_incident demo-42 again, with the same observation. Step 3 returned no calls and the final answer: The incident "demo-42" reports that checkout requests are failing for some users. The affected user count is unknown, and the related metric for this incident is "checkout_errors."

Three model calls, two completed tool calls (same incident twice), one explicitly skipped call, one committed answer. The requested metric was not dispatched; correct qualitative impact and unknown user count were retained. Duplicate incident retrieval was unnecessary for the unchanged synthetic fixture. Full history was enabled, so context eviction and compaction cannot explain the repetition in this trace. Possible causes include model replanning or uncertainty about which prior results remain useful after skipped calls; internal cause is not established. This extends Part 3's question about fact retention versus continuation. Do not automatically deduplicate: reads may legitimately need refresh, and tool execution state is distinct from task completion.

### Cancellation

Same initial prompt. Step 1 returned two calls; read_incident dispatched into the artificial delay. User entered /cancel. Output: cancellation requested; context canceled; exit status 1. No observation, second dispatch or final answer followed. One model call, one dispatch attempt, zero completed tool observations, no explicitly generated skipped result. This demonstrates cooperative cancellation of the artificial delay; actual latency is unknown and remote effects or inference cancellation are not established.

### Follow-up

Prompt: Investigate demo-42. Report the impact and unknowns. Look up its related metric.

Step 1 read_incident demo-42. During delay, user entered /follow Summarize the findings in Chinese. Queue accepted; incident observation returned unchanged. Step 2 read_metric checkout_errors returned: 120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count. Step 3 returned no calls, an English answer identifying all three findings. Then follow-up: starting next task. New step 1 returned no calls and Chinese answer identifying the same qualitative impact, unknown user count and 120 failed requests in five minutes, explicitly not unique users. Both committed answers were printed. Four model calls total (3 + 1), two completed tools (2 + 0), two completed tasks. No evidence of tool repetition in this trace; history reuse is consistent with the result.

| Trace | Model calls | Completed tools | Explicit skips | Completed tasks |
| --- | ---: | ---: | ---: | ---: |
| Steering | 3 | 2 | 1 | 1 |
| Cancellation | 1 | 0 | 0 | 0 |
| Follow-up | 4 | 2 | 0 | 2 |

Author agreed to stop feature expansion and proceed to writing. Open issues: redundant reads even with full history, persistent lifecycle, instruction growth, noncooperative external operations, and permission enforcement. No new optimization or experiments planned for this part.

## Steering with compaction

Follow-up experiments requested by the author, using the same initial task and steering instruction in both runs. Model: gpt-4o-mini-2024-07-18. Exact local commit not supplied. Flags: -interactive -context-budget 450 (then 355) -compact -tool-delay 10s -trace-usage -trace-estimate -timeout 180s -debug. No steering arrived during the auxiliary call itself; that timing path remains to be validated separately. Both runs used sequential read_incident and read_metric calls; the steering was queued during the first tool delay and applied after its observation.

Initial task: Investigate demo-42. Read the incident and then its related metric in separate tool calls. Report all findings.

Steering: Continue the investigation, but report the final findings in Chinese. Clearly distinguish failed requests from affected users.

### Observed per-call trace

| Budget | Call | History messages | Selected/request messages | JSON estimate | Field estimate | No-ID estimate | Actual input | Output | Cached |
| ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 450 | Main 1 | 2 | 2 | 277 | 255 | 255 | 227 | 17 | 0 |
| 450 | Main 2 | 5 | 5 | 414 | 363 | 323 | 298 | 15 | 0 |
| 450 | Main 3 | 7 | 7 | 518 | 441 | 367 | 344 | 86 | 0 |
| 355 | Main 1 | 2 | 2 | 277 | 255 | 255 | 227 | 17 | 0 |
| 355 | Main 2 | 5 | 5 | 412 | 361 | 323 | 298 | 15 | 0 |
| 355 | Auxiliary | — | 2 | — | — | — | 254 | 15 | 0 |
| 355 | Main 3 | 7 | 6 | 443 | 389 | 347 | 321 | 84 | 0 |

Budget 450: compaction enabled but not triggered. Final answer described checkout failures affecting some users, unknown affected-user count, and 120 failed requests in five minutes (not unique users). It did not explicitly name checkout_errors.

Budget 355: auxiliary call ran before main step 3, compacted_through=5, compacted_messages=2. Exact summary: “Checkout requests are failing; affected user count unknown. Metric: checkout_errors.” Final answer in Chinese reported 120 failed requests in five minutes, not unique users, and unknown affected-user count. It omitted the qualitative checkout impact and metric name. Both runs completed with two tool executions and no repeated tool calls.

### Reconstructed context

From the trace and compact.go, not a captured provider request: original history [system, original user, incident assistant call, incident tool result, steering user, metric assistant call, metric tool result]. Through=5 is an exclusive original-history boundary, not a count of removed messages. Selected context: [system, original user, steering user, assistant summary prefixed Earlier observations (summary):, metric assistant call, metric tool result]. Only the two incident messages are removed; the user message survives verbatim. The six selected messages include one synthetic summary. The logged budget estimate 347 leaves eight tokens of headroom, not a guaranteed provider limit. The auxiliary request is outside the main-input budget and shares the task call budget.

| Metric | 450 | 355 |
| --- | ---: | ---: |
| Main model calls | 3 | 3 |
| Auxiliary calls | 0 | 1 |
| Completed tools | 2 | 2 |
| Main input tokens | 869 | 846 |
| Auxiliary input tokens | 0 | 254 |
| Total input tokens | 869 | 1100 |
| Total output tokens | 118 | 131 |
| Total tokens | 987 | 1231 |

Final main estimate decreased by 20 tokens (5.4%) across these two traces; actual final main input decreased by 23. Total tokens increased by 244 (24.7%). The 355 threshold was selected after seeing the 450 trace; these are exploratory runs rather than a statistical comparison or a measurement of billing. No pre-compaction estimate was logged for the 355 third main call, so 367 is the corresponding estimate from the 450 trace, not a directly measured before/after pair within the 355 run.

### Interpretation and scope

The steering instruction remained effective in both runs, supported by the code's explicit pinning policy and prior deterministic tests. The summary lost “for some users”; the final compacted answer also omitted qualitative checkout impact and the metric name. The latter was still available in the summary and metric call, and even the uncompressed answer omitted the name, so that omission alone is not attributable to compaction. This separates instruction preservation, factual preservation, and answer completeness. No causal claim about internal model reasoning. The author agreed to archive these results without changing the compactor. A deterministic test of input arriving during an auxiliary call remains an open validation item, not a prerequisite for the current documentation update.


## Steering arriving during compaction

Author-supplied live experiment, 2026-12-04. Model gpt-4o-mini-2024-07-18; exact local commit not supplied. Unlike the two preceding traces, the user submits a steering message after the auxiliary model call starts and before its result is logged. The initial prompt is the original Part 3 investigation, not the longer prompt used in the 450/355 comparison. This is a distinct timing and failure-path demonstration, not another controlled budget comparison.

### Reproduction

```bash
go run ./cmd/tiny-agent \
  -interactive \
  -context-budget 325 \
  -compact \
  -tool-delay 10s \
  -trace-usage \
  -trace-estimate \
  -timeout 180s \
  -debug \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

After the log line `step 3: compaction model call=3`, submit `/steer Report the findings in Chinese.`.

### Author-supplied trace

```text
Interactive: /steer MESSAGE, /follow MESSAGE, /cancel
step 1: context history_messages=2 selected_messages=2 dropped_messages=0 budget=325
step 1: model
step 1: json_estimate=273 field_estimate=251 field_without_ids=251
step 1: usage model="gpt-4o-mini-2024-07-18" messages=2 input_tokens=223 output_tokens=17 cached_tokens=0
step 1: tool calls=1
tool: read_incident
  call_id="call_YyyXMgCZfTFLmBcJbRHS2F2e" arguments="{\"id\":\"demo-42\"}"
  observation[call_YyyXMgCZfTFLmBcJbRHS2F2e]="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: context history_messages=4 selected_messages=4 dropped_messages=0 budget=325
step 2: model
step 2: json_estimate=381 field_estimate=333 field_without_ids=295
step 2: usage model="gpt-4o-mini-2024-07-18" messages=4 input_tokens=270 output_tokens=15 cached_tokens=0
step 2: tool calls=1
tool: read_metric
  call_id="call_w3xxYcqN4ztbKk48xwAcpJNX" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_w3xxYcqN4ztbKk48xwAcpJNX]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
step 3: compaction model call=3
/steer Report the findings in Chinese.
steering: queued
step 3: compaction result
step 3: usage model="gpt-4o-mini-2024-07-18" messages=2 input_tokens=230 output_tokens=18 cached_tokens=0
step 3: compacted_through=4
  summary="Checkout requests failing for some users; affected user count unknown. Related metric: checkout_errors."
step 3: context history_messages=6 selected_messages=5 compacted_messages=2 budget=325
step 3: model
step 3: json_estimate=411 field_estimate=360 field_without_ids=322
steering: applied
build context at step 4: estimated context budget exceeded: existing summary and latest group do not fit
exit status 1
```

| Actual call | Input tokens | Output tokens | Cached |
| --- | ---: | ---: | ---: |
| Main 1 | 223 | 17 | 0 |
| Main 2 | 270 | 15 | 0 |
| Auxiliary compaction | 230 | 18 | 0 |
| Total | 723 | 50 | 0 |

Three actual model calls (two main, one auxiliary), 773 total tokens, two completed tools, no completed task. The step-3 main context estimate of 322 was produced but that request was not dispatched. There is no observed provider usage for a third main call or step 4.

### Reconstructing the failure path

The compacted context is reconstructed from the trace and the implementation, not a captured HTTP request. At the successful auxiliary return, Through=4; original history contains system, original user, incident call/result and metric call/result. The selected context contains system, original user, summary, metric call/result. Its no-ID estimate is 322, leaving three tokens of estimated headroom under the 325 limit. The summary preserves the qualitative impact, unknown affected-user count and metric name in this trace.

The auxiliary call was already built before the steering message was queued. Agent.Run stores the successful CompactionState, then checks Steering again before incrementing modelCalls and invoking the main Generate. The queue is drained, the new user message is appended to original history, and continue advances to step 4. The selected context is rebuilt with the new instruction pinned. The prior summary is reused for the budget check; the existing summary and newest complete interaction together no longer fit.

The exact error branch in BuildCompact is latest <= state.Through, after the minimum candidate (without summary) has passed the budget check. Both latest and Through are 4: no older unprocessed tool group remains to compact. The implementation deliberately does not shorten or discard the existing summary, remove the newest interaction, or drop a user instruction. The exact rebuilt estimate and the incremental token cost of steering are not logged; only the fact that the current candidate exceeds 325 and that the minimum candidate fits can be inferred from this branch.

### Evaluation and open questions

Harness objectives met: accept input while auxiliary inference is in flight; consume it before the next main dispatch; rebuild instead of sending stale context; enforce the estimated input budget. User task objective not met: no final answer was emitted, and therefore no behavioral evidence of the Chinese-output instruction being followed in this run. The auxiliary call was not preempted or restarted.

A compaction result that fits at construction time can become invalid when new mandatory input arrives. This is a dynamic budget conflict, distinct from the semantic loss seen in the preceding 355 trace. Candidate future policies (not adopted): reserve estimated headroom for new instructions, explicitly recompact existing summaries, adjust the configured budget only under caller policy, or expose budget failure for caller-directed recovery. Each has trade-offs; further lossy compression can harm fact fidelity. No automatic budget expansion or recovery was added.

Observability issue: the existing step-N: model log precedes estimation and the last steering check. It indicates preparation, not actual dispatch; in this trace step 3: model is misleading. Provider usage and the code path establish the actual call count. Consider moving the dispatch log immediately before Generate or distinguishing preparation from dispatch in a future change. No logging change in this archive.

The previously open live timing validation is now demonstrated for the budget-failure path. A deterministic auxiliary-inference arrival test (both a fitting rebuilt context and an overflow case) remains unimplemented. No claim that all timing schedules or successful reuse paths were validated. The author requested archival without expanding implementation.

## Final regression and release preparation

Author-approved article and diagrams. Default CLI smoke test: three model calls, read_incident demo-42 then read_metric checkout_errors, no repeat, final answer accurately reported checkout failures affecting some users, unknown affected-user count and 120 failed requests in five minutes (not unique users). No model snapshot, exact SHA or usage supplied. This is a regression check, not a seventh interactive experiment. Author supplied `git pull --ff-only` (already up to date), `go test -race ./...` (all five packages passed using cached results), and empty `git status --short`. [PR CI 47298457360](https://github.com/yanqian/tiny-agent/actions/runs/47298457360) passed on 44dcd65. A limited pattern scan of 30 changed files at that revision found no recognizable OpenAI-like key, GitHub token, AWS key ID or private-key header; history and other secret types were not independently audited. Release candidate validation completed.

## Publication

On 2026-12-04, PR #4 merged into main at `736bb06fd2818a6281038491b565c097ebe673ed`. The author created v0.4.0 and its remote commit was verified. [Final PR CI](https://github.com/yanqian/tiny-agent/actions/runs/47301868544) and [main CI](https://github.com/yanqian/tiny-agent/actions/runs/47302116258) passed. Earlier tags remain unchanged. This concludes Part 4; open research items remain in the backlog.
