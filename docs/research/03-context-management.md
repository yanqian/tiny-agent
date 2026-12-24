# Context Management — 讨论笔记

[简体中文](../zh-CN/research/03-context-management.md)

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：Part 3 设计讨论已开始；以下历史讨论与新确认的最小范围分别记录。

讨论认为完整历史不断追加会扩大每次请求。若第 k 次请求输入为 b + kd 个 Token（b 为固定基础输入，d 为每轮固定增量），n 次累计输入为 nb + dn(n+1)/2。在线性增长且不截断的假设下，单次为 O(n)，累计为 O(n²)。这是条件性推导，不是实测成本；缓存、不同价格、可变工具输出与压缩会影响实际费用。

讨论主张将持久化历史 Memory 与当前推理的有界 Context Working Set 分离。这里的 Memory 定义用于该讨论，不应直接与所有框架的术语等同。

候选职责：Token Counter、Context Builder、Truncation Policy、Compactor、Memory Retriever。计数、截断与预算可以用确定性代码；需要语义总结时再考虑辅助 LLM。组件是否独立、何时压缩以及如何保留工具调用关系均待设计。

相关问题见 [Research Backlog](../questions.md)，外部证据统一登记在 [references.md](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。

## 2026-12-03 — confirmed initial scope

- Keep the original in-memory message history separate from selected model input.
- Pin system and original user messages; select the newest contiguous sequence of complete assistant tool-call/result groups.
- Reject incomplete groups and budgets that cannot fit fixed inputs or the latest group. Do not silently discard the latest result.
- Include tool definitions in estimated input budget. Estimation is not provider accounting or an exact context-window guarantee.
- No compaction, memory retrieval or persistent history in the initial implementation.

### Phase 3A: measurement first

The model interface returns Response containing the assistant Message, provider model identifier and optional Usage. Map Chat Completions prompt_tokens and completion_tokens to input/output counts. Preserve missing usage and missing cached_tokens as unknown, rather than inventing zeros. Cached tokens are part of input tokens, not an additional chargeable token count.

An opt-in trace reports usage per model invocation and message count; the selection policy remains unchanged. Compare a local tokenizer estimate against reported usage in the next substep. The candidate library is tiktoken-go/tokenizer with model-appropriate encoding, pinned version and reproducible go.sum. The current execution environment could not resolve proxy.golang.org; no dependency was added or tokenizer accuracy claimed.

Validation pending: repository Go toolchain CI and live usage trace. No API experiment results yet.

### Phase 3A baseline (author-supplied live trace)

Model: gpt-4o-mini-2024-07-18. Default Part 2 incident investigation, full history, no trimming. Exact local commit not supplied.

| Call | Messages | Input | Output | Cached |
| --- | ---: | ---: | ---: | ---: |
| 1 | 2 | 223 | 17 | 0 |
| 2 | 4 | 270 | 15 | 0 |
| 3 | 6 | 316 | 78 | 0 |
| Total | | 809 | 110 | 0 |

Task completed correctly. The input grew by 47 then 46 tokens. This is one observed trace, not a general growth rate.

### Phase 3A.2: local estimate

The author added tokenizer v0.8.1 and go.sum. The library's tokenizer.go at v0.8.1 exposes Codec.Count and ForModel; gpt-4o-mini resolves via the gpt-4o- prefix to o200k_base. Unknown models fail explicitly when estimation is enabled. Count the JSON representation of messages and tool definitions together as a simple reproducible proxy. This includes call IDs, arguments, schema and role strings but does not reconstruct provider serialization; it can overestimate or underestimate. No claim of a hard provider token bound. Keep the estimate opt-in via -trace-estimate and retain full history. Compare with -trace-usage in the same run. CI and live estimate comparison pending.

### Phase 3A.2: observed JSON estimate (author-supplied trace)

Same incident investigation, model gpt-4o-mini-2024-07-18, full history. Exact local SHA not supplied; JSON estimator implementation on branch at 7adadeb3a0ebf6017c042ed2d9baab6f1043eaa9.

| Call | Messages | JSON estimate | Actual input | Output | Cached | Estimate minus actual |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 2 | 273 | 223 | 17 | 0 | 50 |
| 2 | 4 | 379 | 270 | 15 | 0 | 109 |
| 3 | 6 | 477 | 316 | 91 | 0 | 161 |
| Total | | 1129 | 809 | 123 | 0 | 320 |

The task completed correctly. JSON overestimated by 22.4%, 40.4%, and 50.9% respectively; cumulative overestimate 39.6%. Incremental estimates were +106 and +98 versus actual +47 and +46. JSON field names, escaping and framing are plausible contributors, not separately measured causes. This trace does not establish a universal overestimation bound.

### Phase 3A.3: field-based comparison

Retain the JSON estimator unchanged. Count role, content, tool call IDs, call type, function names and arguments, tool result correlation IDs, tool type, names, descriptions and compact parameter schema separately. Add heuristic framing allowances: 3 tokens per request, 3 per message, 4 per tool call, 7 per tool definition. These are initial experimental constants, not a documented provider serialization algorithm or fitted coefficients. Count IDs conservatively; actual provider handling is unknown. Both estimates are computed from the same messages and definitions before each model call; the provider usage is recorded afterward. No change to requests or history selection. Compare absolute and relative errors; avoid claiming accuracy from a single short trace. CI and live comparison pending.

### Phase 3A.3: observed field comparison (author-supplied trace)

Model gpt-4o-mini-2024-07-18, same incident investigation, full history. Exact local SHA not supplied; comparison implementation on branch at f6013d6f73d03d7301b79debd1edacd8a1631482.

| Call | Messages | JSON estimate | Field estimate | Actual input | Output | Cached |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 2 | 273 | 251 | 223 | 17 | 0 |
| 2 | 4 | 377 | 329 | 270 | 15 | 0 |
| 3 | 6 | 481 | 407 | 316 | 82 | 0 |
| Total | | 1131 | 987 | 809 | 114 | 0 |

Task completed correctly. Cumulative absolute error decreased from 322 to 178 tokens (44.7% reduction). JSON overestimated by 39.8% and field counting by 22.0%. Field-based fixed-input error was +28; incremental errors were +31 and +32 for the two interaction groups. Random correlation IDs counted twice per completed tool call may explain part of the discrepancy; provider handling remains unverified.

### Phase 3A.4: isolate correlation ID contribution

Add a field_without_ids estimate using the same field counting implementation and unchanged framing constants. Exclude only assistant Call.ID and tool Message.ToolCallID from local estimation; retain IDs in the actual model request, original history and tool arguments. Compare all three estimates and provider usage within one run. Unit tests check identical fixed-input estimates, an exact difference equal to the sum of the omitted ID token counts (including repeated occurrences across a multi-call group), and unchanged serialized messages. Closer agreement would support the usefulness of this proxy on this trace, not prove that the provider excludes IDs. No context trimming yet. Live comparison and automated validation pending.

### Phase 3A.4: observed ID comparison (author-supplied trace)

Model gpt-4o-mini-2024-07-18; full history; branch implementation b0ea13fa1ddb18162360b8a7edeb271d4013f82e (local SHA not supplied).

| Call | JSON | Field | Without IDs | Actual input | Output | Cached |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 273 | 251 | 251 | 223 | 17 | 0 |
| 2 | 377 | 329 | 295 | 270 | 15 | 0 |
| 3 | 483 | 409 | 339 | 316 | 86 | 0 |
| Total | 1133 | 989 | 885 | 809 | 118 | 0 |

All three estimates exceeded actual input on this trace. Absolute errors for the no-ID variant were 28, 25 and 23; aggregate error 76 (9.4%) versus JSON error 324 (40.0%). The no-ID estimate increased by 44 per group versus observed increases of 47 and 46. This does not prove provider ID omission or a universal upper bound.

Usage-based calibration was considered: predict the next input as previous actual input plus the difference between successive local estimates. Retrospective predictions for calls 2 and 3 were 267 and 314 versus actual 270 and 316. The author decided not to implement calibration because it introduces state and invalidation complexity; the configurable local budget is sufficient for the learning project. Keep actual usage as observation only. Adopt field-based without IDs for budget selection, retaining the three trace variants for reproducibility. No separate safety-margin parameter.

### Phase 3B: deterministic context selection

Implemented group validation and a stateless manager in internal/contextmanager. The prefix is pinned, complete tool-call batches are indivisible, and selection keeps a contiguous recent suffix. Budget accounting includes tool definitions. No history mutation or compaction. A fixed prefix or newest group exceeding the estimated budget returns an error. Candidate requests are re-estimated to avoid assuming arbitrary estimators are additive; this simple implementation may repeat counting and is not optimized for long histories. Integration into Agent.Run and the CLI is deferred to Phase 3C. Tests added; execution pending.

### Phase 3B validation (author-supplied local output)

After fast-forward to 4c4067d8e8189ed2125c492662a31386c1d80817, the author ran go fmt ./..., go test -v ./internal/contextmanager, go test ./..., and go vet ./.... The supplied output shows all six top-level contextmanager tests and their subtests passing, and all project packages passing or having no tests. No vet diagnostics shown. Local working tree was marked dirty; exact post-format diff was not supplied.

### Phase 3C integration

The Agent retains full history but calls Manager.Build before Generate when configured. Selection is opt-in via -context-budget (0 disables, negative rejected); the budget uses the no-ID field estimate. Estimate and actual usage traces refer to selected input, while context traces report original/selected/dropped message counts. Scripted tests compare repeated interactions with and without a budget, verify protocol validity and latest-result retention, and check that an oversized prefix or latest group prevents another model call. Current integration validation pending. For a live demonstration, compare the same incident prompt at budget 0 and 310 with the recorded model snapshot; earlier traces estimated 251, 295, 339, so 310 is an experimental threshold, not a guaranteed fit. Dropping the incident observation may remove impact details even if the metric is retained. Record semantic completion separately from budget compliance.

### Phase 3C observed bounded/unbounded pair

Author-supplied trace, gpt-4o-mini-2024-07-18, branch implementation 3ba47308f1d9b7d9815ef2a9629a5a4ba9fec511 (exact local SHA not supplied). PR CI run 47080089250 passed on that revision.

| Metric | Unbounded | Sliding window 310 |
| --- | ---: | ---: |
| Main model calls | 3 | 8 |
| Executed tools | 2 | 7 |
| Input tokens | 809 | 2110 |
| Output tokens | 111 | 128 |
| Max observed input | 316 | 270 |
| Completed | yes | no |

The bounded run selected 2,4,4,4,4,4,4,4 messages from history lengths 2,4,6,8,10,12,14,16. Local no-ID estimates were 251 then 295 for every subsequent call. Actual inputs were 223,270,269,270,269,270,269,270. Every cache count was zero. Incident and metric requests alternated because only the latest interaction fit; the eighth model response requested a tool but execution was prevented by MaxSteps. The evidence supports protocol-preserving selection and budget compliance on this pair, not semantic completeness. Lower per-request input did not imply lower total usage. This is one pair, not a general success-rate estimate.

### Phase 3D — optional rolling compaction

Author approved adding minimal LLM compaction after the observed semantic loss. Keep the baseline and sliding window unchanged. On overflow, compact older groups (all uncompacted groups except the newest) once into a short rolling summary, using the original goal and previous summary. Keep the newest complete group unchanged. State is local to Run; advance the exclusive original-history offset only after the summary fits. Represent summary as an assistant message, not a system instruction; original system and user messages remain unchanged. Auxiliary request has no tools and consumes the same MaxSteps budget, with one call reserved for the next main inference. Usage traces include auxiliary calls. The main estimated budget applies to the selected main request, not the auxiliary request; the latter may exceed 310 and its actual usage must be counted. If even the minimum context or compacted result does not fit, fail explicitly; no repeated compression attempt. No guarantee of summary fidelity or fit. Validation pending.

### Phase 3D observations (author-supplied traces)

Model gpt-4o-mini-2024-07-18, same synthetic investigation, default 8 total model calls. Branch implementation ea6de8c69b1e99f3ef5ea72916ae43e2dbecf879; exact local SHA not supplied. All cached-token counts zero.

| Run | Budget | Main / aux calls | Tools executed | Input | Output | Total | Outcome |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| Full history (3C baseline) | 0 | 3 / 0 | 2 | 809 | 111 | 920 | Complete |
| Sliding window (3C) | 310 | 8 / 0 | 7 | 2110 | 128 | 2238 | MaxSteps exhausted |
| Compaction | 310 | 2 / 1 | 2 | 708 | 47 | 755 | Compacted estimate 319 > 310 |
| Sliding window | 325 | 8 / 0 | 7 | 2110 | 128 | 2238 | MaxSteps exhausted |
| Compaction | 325 | 5 / 3 | 4 | 2049 | 192 | 2241 | Final answer, partial semantic loss |

The 310 compaction run consumed main input/output pairs 223/17 and 270/15, then auxiliary 215/15. The proposed context was rejected before a third main inference. The summary text was not logged on failure. Relative to the earlier full-context estimate of 339, the estimated size was 20 tokens smaller but exceeded the configured budget by nine.

The 325 sliding run repeated the same selected-message counts, no-ID estimates, actual input/output sequence and tool alternation as the 310 sliding run. The final requested tool was not executed. The author then explicitly enabled compaction. Budget 325 was selected after the 310 failure, not preregistered.

| Call | Type | Main estimate | Actual input | Actual output | History / selected messages | Through |
| --- | --- | ---: | ---: | ---: | --- | ---: |
| 1 | Main | 251 | 223 | 17 | 2 / 2 | — |
| 2 | Main | 295 | 270 | 15 | 4 / 4 | — |
| 3 | Compact | — | 207 | 17 | — | 4 |
| 4 | Main | 321 | 295 | 17 | 6 / 5 | 4 |
| 5 | Compact | — | 230 | 19 | — | 6 |
| 6 | Main | 324 | 299 | 15 | 8 / 5 | 6 |
| 7 | Compact | — | 230 | 16 | — | 8 |
| 8 | Main | 321 | 295 | 76 | 10 / 5 | 8 |

Main totals 1382 input / 140 output; auxiliary totals 667 input / 52 output. Main peak actual input 299. The compacted requests fit the estimated main budget. Original history lengths grew and the exclusive offset advanced 4, 6, 8. Main tool sequence: incident, metric, incident, metric, final answer.

Observed rolling summaries:
1. Checkout requests failing for some users; affected count unknown. Related metric: checkout_errors.
2. 120 failed checkout requests in 5 minutes; user count unknown. Related metric: checkout_errors.
3. 120 failed checkout requests; affected user count unknown. Related metric: checkout_errors.

The final report recovered the five-minute metric window from the newest raw observation and correctly distinguished requests from users. Its impact field was the failed-request count rather than the original description of checkout failures for some users. Therefore classify as a final answer with partial semantic loss, not a fully completed task. The first summary contained the original impact; later summaries lost it. Repeated tool calls despite the first summary are observed; their internal model cause is not known.

### Cost interpretation

The fixed system/user/tool input is repeated in all main-loop strategies. Using the first request's 223 tokens as an illustrative fixed-input baseline, full history spends 669 on fixed inputs and 140 on incremental history; sliding spends 1784 and 326 respectively. The repeated fixed-input component explains 1115 of the 1301 additional input tokens, but the root cause is the extra invocations, not the presence of fixed inputs. Auxiliary requests have a different prompt and no tool definitions; their 667 input tokens must be counted separately. Token totals are not monetary cost; input/output prices may differ. No wall-clock comparison measured.

With fixed initial input b and constant per-call addition d, N equal-count full-history requests sum to Nb + dN(N-1)/2. A fixed bounded input per request gives linear cumulative input in N, ignoring auxiliary work. The live experiment did not hold N constant and cannot establish general savings or reliability. The user approved ending experiments here; no usage calibration, additional prompt tuning, or new memory mechanism.

### Validation

[PR Go checks run 47081456951](https://github.com/yanqian/tiny-agent/actions/runs/47081456951) succeeded for the compaction implementation ea6de8c69b1e99f3ef5ea72916ae43e2dbecf879. The author supplied the live traces above. The earlier 3A/3B/3C pending statements describe historical checkpoints, superseded by subsequent evidence. Documentation-only follow-up CI and author article review are separate release gates.

## Compaction fidelity and continuation — follow-up analysis (2026-12-03)

The 325-token trace exposes two distinct failures, even in a two-tool, single-task agent. Do not conflate them.

### 1. Evidence retained, but execution did not resume correctly

Immediately after the first successful compaction (main step 3), the selected request contained:
- The original system prompt and goal naming incident demo-42.
- An assistant data message prefixed with "Earlier observations (summary): " containing the actual summary: "Checkout requests failing for some users; affected count unknown. Related metric: checkout_errors."
- The complete latest read_metric(checkout_errors) call and its raw observation: "120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
- The original tool definitions.

The main input estimate was 321 (budget 325); actual input was 295. The key incident and metric facts were substantially present, but the next model decision was read_incident(demo-42) again, rather than a final report. The compacted representation did not explicitly record that read_incident(demo-42) had already completed, or bind the summarized facts to that call's identity. This is an observed continuation failure, not evidence that the initial summary lost the original impact. The internal reason for the model's decision is unknown.

Possible explanations to test independently: loss of tool execution provenance; unclear completed/pending task state; the change from a correlated tool observation to an assistant summary; prompt/role interpretation; or model variability. These are hypotheses, not confirmed causal mechanisms.

### 2. Rolling summary degradation

| Information | Original incident | Summary 1 | Summary 2 | Summary 3 |
| --- | --- | --- | --- | --- |
| Checkout failures for some users | Present | Present | Absent | Absent |
| Affected-user count unknown | Present | Present | Present | Present |
| Related metric checkout_errors | Present | Present | Present | Present |
| 120 failed requests | Not in incident | Not present | Present | Present |
| Five-minute window | Not in incident | Not present | Present | Absent |

The exact three summary strings are recorded above. The second summary displaced the original impact description; the third also omitted the metric time window. The latest raw metric result restored the window and request-versus-user distinction in the final answer, but the original qualitative impact was not restored. A successful exit therefore does not imply faithful continuation or a complete answer. Reusing a rolling summary avoids repeatedly sending the same raw history but does not prevent repeated summarization of its meaning.

### 3. Why the small task is a demanding test

The configured 325-token limit leaves only about 30 estimated tokens after the fixed input (251) and newest complete group (44). This remainder must include the summary message framing as well as its content. The actual compaction prompt requests very short text, ideally under 20 tokens; this is a soft instruction, not an enforced output cap. At budget 310, the analogous room is only 15 tokens and the compacted estimate of 319 was rejected. These budgets are intentionally severe and were chosen from observed estimates; they are not recommended production context sizes. A small number of tools does not imply an easy compression problem under such a tight relative budget.

### 4. What "precise compaction" could mean

- Budget compliance: deterministic re-estimation can enforce the local estimated-input limit, not the exact provider token window.
- Fact fidelity: preserve exact task-relevant entities, quantities, units, time windows, unknowns and relationships. A natural-language summary cannot generally guarantee this.
- Continuation fidelity: preserve enough evidence and execution progress for the model to resume appropriately. Even a factually adequate summary does not guarantee the same next action as full history.
- Auditability: the original in-memory history is retained, so the system has not destroyed the raw evidence. That does not make the selected model input lossless.

### 5. Candidate improvements, deliberately not implemented

A task-state summary could retain goal/entity, completed calls, facts and unresolved work instead of summarizing facts alone. For example, a candidate representation after the incident call would explicitly associate read_incident(demo-42) with the observed impact, unknown user count and metric name. A pending-metric marker would need to be reconciled with the newer raw metric result; otherwise the summary itself could introduce stale state.

A stronger candidate is to separate deterministic execution records (tool name, arguments, outcome and raw-result reference) from semantic summaries. The harness can track which calls completed, but cannot in general infer that a completed call satisfies the user's goal, that a result remains fresh, or which facts are important. Structured domain facts may be preserved deterministically when the tool exposes a suitable schema; arbitrary text still requires interpretation. Do not automatically suppress repeated calls solely because their name and arguments match: a repeat may be necessary.

Potential future validation: compare fact-only and task-state summaries using the same original observations, budget and model; measure exact fact retention, next action, repeat calls, completion quality and total usage separately. Distinguish summary generation failures from failures to use an adequate summary. This is an open research direction, not a result or a committed architecture. Revisit in Session & State Management and Reliability & Observability; no additional Part 3 implementation or live experiments planned.

**Conclusion:** useful compaction must preserve actionable task state as well as factual content. Exact semantic or behavioral equivalence is not guaranteed by a smaller, protocol-valid request.

## Final default smoke test

Author-supplied trace: default full-history mode, three main model calls, two successful tool executions (read_incident demo-42, then read_metric checkout_errors). Final report accurately preserved checkout failures for some users, unknown affected-user count, and 120 failed requests over five minutes, explicitly not a unique-user count. Exact local SHA, model and usage were not included; no token counts inferred. This is a separate regression smoke test, not an additional controlled comparison. The author approved the revised architecture layout. [PR CI](https://github.com/yanqian/tiny-agent/actions/runs/47133764350) passed on a01d0a9; final documentation changes do not modify Go code.
