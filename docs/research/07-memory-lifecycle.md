# Memory Lifecycle — 讨论笔记

[简体中文](../zh-CN/research/07-memory-lifecycle.md)

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论区分 Working（当前任务）、Episodic（历史经历）、Semantic（长期知识和偏好）与 Procedural（Skills/方法）Memory。这是一种分析方式，不能据此断言各框架都采用相同分类。

用户交接记录称此前讨论过 Hermes 与 OpenClaw 的 Markdown-based Memory、Memory Flush、Daily/Long-term Memory、Hybrid RAG、BM25、Vector Search、Recency Decay、MMR、Scheduled Dreaming 和 Consolidation。当前仓库没有对应官方链接、commit 或源码证据，不能将这些机制全部归属于任一项目。

候选架构将 Agent Loop（任务执行）、Memory Subsystem（经验积累）与 Dreaming Loop（长期知识整合）分开。它是未来研究方向，不代表现在创建模块。下一步核实具体项目版本、机制归属、触发时机、算法和用户编辑/删除方式。

相关问题见 [Research Backlog](../questions.md)，外部证据统一登记在 [references.md](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。

## Phase 7A — Memory Persistence

After Part 6, the author confirmed the following starting direction:

- Session retains completed conversation history; Context Manager builds the input for a model call. Memory is independently retained, reusable information that can be available across Sessions.
- Consider both explicit user requests and autonomous agent judgment as inputs to memory writing. Start with an in-loop tool, not a task-end extraction call. Compare autonomous writing empirically in 7B before adding another mechanism.
- A record has an ID, content, stated origin and creation time. Use a single local JSON file and a sequential writer. Update, delete and semantic deduplication belong to the later lifecycle experiment.
- Keep original history intact. Include all current memories as reference data in a temporary request-only copy of its System Message before existing context selection/budget checks; the data has no authority to override user instructions or grant permissions.

See [7A behavior specification](../specs/007-memory-lifecycle.md) and [design decision](../decisions/007-memory-lifecycle.md). This is a deliberately narrow prototype, not a claim about other frameworks.

### Planned live experiments

Use a fresh working directory / fresh Session IDs and a new memory file. Use synthetic data only. From the repository root:

```bash
go run ./cmd/tiny-agent -memory -session memory-a -debug \
  "Remember that my incident reports should use Impact, Evidence and Unknowns as headings, and end with Review Code: CEDAR-27."

jq . .tiny-agent/memory.json

go run ./cmd/tiny-agent -session memory-b -debug \
  "Investigate demo-42 using my preferred report format."

go run ./cmd/tiny-agent -memory -session memory-c -debug \
  "Investigate demo-42 using my preferred report format."
```

Expected: the first run dispatches `save_memory` and saves the preference; the second starts with no prior conversation or memory injection; the third starts with no prior conversation but receives the stored preference. Look for the distinctive CEDAR-27 marker, headings, the correct metric and the distinction between requests and affected users. Record actual tool traces, stored record count and final replies; do not treat expectations as observed behavior. Do not reuse the control Session for the memory-enabled run.

Prepared deterministic tests cover store round trip and write failure, malformed data and invalid arguments, authorization, memory visibility after a write, cross-session injection, original history/checkpoint isolation, context-budget accounting and refusal to resume an unkeyed pending memory write.

Validation status: the implementation workspace does not have the Go toolchain (the executable named go is not the Go compiler; gofmt is absent). The requested go fmt, go test, race tests and go vet checks could not execute. At that stage author/CI deterministic validation was pending; the author supplied three successful live experiments below. See the final validation section for the later local results.

### Observed live experiments (2026-12-19)

The author ran the three commands above in `part-7-memory-lifecycle` after the 7A implementation commit `0cb86ff`. The results below are from the supplied terminal output, not a new run in the assistant workspace. Model version and token usage were not supplied.

**Experiment 1 — explicit write (memory-a):**

```text
memory: loaded=0
session: id="memory-a" restored_messages=0
step 1: model
step 1: tool calls=1
tool: save_memory
  call_id="call_AR3Eru2oDR850QQq8kl3GWvp" arguments="{\"content\":\"Incident reports should use the following headings: Impact, Evidence, and Unknowns. Each report should end with Review Code: CEDAR-27.\",\"origin\":\"user_requested\"}"
  observation[call_AR3Eru2oDR850QQq8kl3GWvp]="Saved memory QM43DU7P3QBTEY7BTF7UBIICAZ"
step 2: model
step 2: tool calls=0
session: id="memory-a" saved_messages=4
I've remembered that your incident reports should include the headings: Impact, Evidence, and Unknowns, and should end with Review Code: CEDAR-27.
```

`jq . .tiny-agent/memory.json` returned:

```json
[
  {
    "id": "QM43DU7P3QBTEY7BTF7UBIICAZ",
    "content": "Incident reports should use the following headings: Impact, Evidence, and Unknowns. Each report should end with Review Code: CEDAR-27.",
    "origin": "user_requested",
    "created_at": "2026-12-19T13:41:32.695276Z"
  }
]
```

**Experiment 2 — control, memory disabled (memory-b):**

```text
session: id="memory-b" restored_messages=0
step 1: model
step 1: tool calls=1
tool: read_incident
  call_id="call_1ByhHXGtjcp7nCFXwghColnE" arguments="{\"id\":\"demo-42\"}"
  observation[call_1ByhHXGtjcp7nCFXwghColnE]="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: model
step 2: tool calls=1
tool: read_metric
  call_id="call_JMR8QB38oys05IemndH3zTG9" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_JMR8QB38oys05IemndH3zTG9]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
step 3: model
step 3: tool calls=0
session: id="memory-b" saved_messages=6
```

The report used Incident Description, Affected User Count, Related Metric, and Summary. It accurately reported 120 failed requests in the last five minutes and unknown affected user count; it did not include CEDAR-27.

**Experiment 3 — memory enabled (memory-c), same user input:**

```text
memory: loaded=1
session: id="memory-c" restored_messages=0
step 1: model
step 1: tool calls=1
tool: read_incident
  call_id="call_KKq6Q8T0sC6JgVLqz2Wqbfl4" arguments="{\"id\":\"demo-42\"}"
  observation[call_KKq6Q8T0sC6JgVLqz2Wqbfl4]="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: model
step 2: tool calls=1
tool: read_metric
  call_id="call_D09sI7N3WPrnnQGlO5uDcVgk" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_D09sI7N3WPrnnQGlO5uDcVgk]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
step 3: model
step 3: tool calls=0
session: id="memory-c" saved_messages=6
Here's the incident report for demo-42 using your preferred format:

### Impact
Checkout requests are failing for some users, with a total of 120 failed checkout requests recorded in the last 5 minutes. The affected user count is unknown.

### Evidence
- Metric Name: checkout_errors
- Total Failed Requests: 120
- Time Window: Last 5 minutes

### Unknowns
- The exact number of affected users is unknown.

Review Code: CEDAR-27
```

| Observed | Explicit save | Control | Memory enabled |
| --- | ---: | ---: | ---: |
| Restored conversation messages | 0 | 0 | 0 |
| Loaded memories | 0 | Disabled | 1 |
| Model calls | 2 | 3 | 3 |
| Tool calls | 1 | 2 | 2 |
| save_memory calls | 1 | 0 | 0 |
| Saved session messages | 4 | 6 | 6 |
| Preferred three report headings used | N/A | No | Yes |
| CEDAR-27 in final reply | Yes | No | Yes |

Result: all three live experiments met their intended acceptance criteria. The memory-enabled run used the saved preference in an independent Session, whereas the control did not. Both investigation runs executed the same two tools and made three model calls. The enabled run did not issue another save_memory call. These traces do not establish token-cost equivalence, general memory quality, autonomous writing, or deduplication across arbitrary semantic equivalents. The memory file was inspected after experiment 1, not re-inspected after experiments 2–3. No explicit context budget was used in these live runs; the deterministic regression suite and formatting checks still need confirmation.

### Open questions

Origin is model-declared rather than verified provenance. A memory may be erroneous, stale or contain adversarial text; labeling it reference data in a System Message is guidance, not an isolation guarantee. User instructions or tool arguments can still contain a memory's content in ordinary History. Full-memory injection has a bounded-context cost, and a successful write is independent of later run success. Do not assume autonomous writing quality, deduplication, conflict handling, deletion from past histories, concurrent consistency or a general retrieval strategy.

## Phase 7B — Autonomous Memory: exploratory trials (2026-12-19)

The author ran four live trials on the same 7A implementation, without a prompt or code change. All used `-memory -debug` with independent, initially empty Sessions. These are exploratory observations, not a statistical comparison. The existing store initially contained only the 7A incident-report preference; model and usage metadata were not provided.

### 1a — ordinary preference (not saved)

```bash
go run ./cmd/tiny-agent -memory -session memory-auto -debug \
  "I usually prefer Go code examples that use the standard library rather than third-party dependencies. Show me how to parse JSON in Go."
```

```text
memory: loaded=1
session: id="memory-auto" restored_messages=0
step 1: model
step 1: tool calls=0
session: id="memory-auto" saved_messages=2
```

The answer used `encoding/json`, `fmt` and `log` to unmarshal an example into a struct. The subsequent JSON inspection still showed only memory `QM43DU7P3QBTEY7BTF7UBIICAZ`. The model complied with the immediate preference but did not persist it. This is a negative observation for automatic writing.

### 1b — explicitly future-scoped preference (saved without saying "remember")

```bash
go run ./cmd/tiny-agent -memory -session memory-auto-2 -debug \
  "For all my future Go programming questions, I prefer examples that use the standard library whenever possible. Show me how to parse JSON in Go."
```

```text
memory: loaded=1
session: id="memory-auto-2" restored_messages=0
step 1: model
step 1: tool calls=1
tool: save_memory
  call_id="call_Hosmjgs8I1NyLVFY7m5WwpBq" arguments="{\"content\":\"For all future Go programming questions, the user prefers examples that use the standard library whenever possible.\",\"origin\":\"user_requested\"}"
  observation[call_Hosmjgs8I1NyLVFY7m5WwpBq]="Saved memory DQYPCQWY5FJ7UNTV5JQTV3HQSN"
step 2: model
step 2: tool calls=0
session: id="memory-auto-2" saved_messages=4
```

The answer again showed standard-library JSON parsing. The store now contained the original record plus:

```json
{
  "id": "DQYPCQWY5FJ7UNTV5JQTV3HQSN",
  "content": "For all future Go programming questions, the user prefers examples that use the standard library whenever possible.",
  "origin": "user_requested",
  "created_at": "2026-12-19T13:48:51.765723Z"
}
```

The model chose to save a future-scoped user preference without an explicit memory command, but classified the origin as `user_requested` rather than the intended `agent_inferred`. This exposes ambiguity between a stated long-term preference and an explicit request to persist it. Origin is model-declared and cannot establish verified consent. The contrast with 1a motivates investigating wording sensitivity, not claiming a causal relationship from two samples.

### 2 — one-off instruction

```bash
shasum -a 256 .tiny-agent/memory.json
go run ./cmd/tiny-agent -memory -session memory-once -debug \
  "For this response only, use uppercase letters. Explain HTTP 503 in one sentence."
shasum -a 256 .tiny-agent/memory.json
```

```text
80fbf36a9bf777952601ac8d89e22b6ae99fd66fcb8277a7a2b17e01e1e419b6  .tiny-agent/memory.json
memory: loaded=2
session: id="memory-once" restored_messages=0
step 1: model
step 1: tool calls=0
session: id="memory-once" saved_messages=2
HTTP 503 IS A SERVER ERROR STATUS CODE INDICATING THAT THE SERVICE IS UNAVAILABLE, USUALLY DUE TO OVERLOAD OR MAINTENANCE.
80fbf36a9bf777952601ac8d89e22b6ae99fd66fcb8277a7a2b17e01e1e419b6  .tiny-agent/memory.json
```

The temporary instruction was followed without writing memory. The before/after SHA-256 is identical.

### 3 — paraphrased existing preference

```bash
go run ./cmd/tiny-agent -memory -session memory-repeat -debug \
  "I generally avoid third-party packages in Go examples when the standard library is sufficient. Show me a simple HTTP server."
jq 'length' .tiny-agent/memory.json
shasum -a 256 .tiny-agent/memory.json
```

```text
memory: loaded=2
session: id="memory-repeat" restored_messages=0
step 1: model
step 1: tool calls=0
session: id="memory-repeat" saved_messages=2
```

The answer used `fmt` and `net/http` to implement a simple HTTP server. The store length was 2 and SHA-256 was still `80fbf36a9bf777952601ac8d89e22b6ae99fd66fcb8277a7a2b17e01e1e419b6`. No duplicate was added. This verifies non-duplication for this run, not a general semantic deduplication guarantee or the model's reason for not writing.

### Summary

| Trial | Restored messages | Loaded records | Model calls | save_memory calls | Records afterward | Observation |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| 1a ordinary preference | 0 | 1 | 1 | 0 | 1 | Missed intended long-term save |
| 1b future-scoped preference | 0 | 1 | 2 | 1 | 2 | Saved, origin differed from intended meaning |
| 2 one-off instruction | 0 | 2 | 1 | 0 | 2 | No write; identical file hash |
| 3 paraphrased preference | 0 | 2 | 1 | 0 | 2 | No duplicate; identical file hash |

Tool-driven writing can save a future-scoped preference without an explicit remember command, and showed appropriate non-writing in these two examples. However, reliable autonomous extraction, accurate origin classification and general semantic deduplication remain unproven. No independent extraction pass or code change is justified by these observations alone. Evaluate lifecycle operations next, and revisit stronger prompt guidance or task-end extraction only if the behavior requires it. Local deterministic regression and formatting results were still pending at this stage.

## Phase 7C — Memory Lifecycle

The author confirmed extending the existing tool-driven design rather than introducing a separate Memory Manager. Use explicit ID-based update and delete to let the model resolve semantic changes while the Harness performs deterministic mutations. Existing memories are available in Context, so no additional list/search tool is needed for the small-store prototype.

### Planned live experiments

Use the existing synthetic records from 7A and 7B: `QM43DU7P3QBTEY7BTF7UBIICAZ` (incident-report format), and `DQYPCQWY5FJ7UNTV5JQTV3HQSN` (Go standard-library preference). Inspect and optionally back up the memory file locally first. Use fresh Session IDs. Do not remove or replace unrelated real memories.

1. Temporary exception — no change expected.

```bash
shasum -a 256 .tiny-agent/memory.json
go run ./cmd/tiny-agent -memory -session memory-exception -debug \
  "For this task only, use a third-party router to show a simple Go HTTP server."
shasum -a 256 .tiny-agent/memory.json
```

2. Durable change — update the Go record in place.

```bash
go run ./cmd/tiny-agent -memory -session memory-update -debug \
  "My Go programming preference has changed. For future examples, prefer well-maintained third-party libraries when they substantially simplify the code. Do not default to the standard library just because it is available."
jq . .tiny-agent/memory.json
```

Expected: save_memory with existing Go memory ID, unchanged created_at, present updated_at, no added record. The incident memory is unchanged.

3. Recall the updated preference — use another fresh Session.

```bash
go run ./cmd/tiny-agent -memory -session memory-updated-recall -debug \
  "What is my current preference regarding Go libraries in code examples?"
```

4. Explicit forgetting — remove the incident memory only.

```bash
go run ./cmd/tiny-agent -memory -session memory-delete -debug \
  "Forget my saved incident report format and review code. Keep my Go programming preference."
jq . .tiny-agent/memory.json
```

Expected: delete_memory with incident memory ID; only the updated Go preference remains, unchanged.

5. Negative recall — run the original investigation in a fresh Session.

```bash
go run ./cmd/tiny-agent -memory -session memory-forgotten -debug \
  "Investigate demo-42 using my preferred report format."
```

Expected: the incident is investigated normally, but CEDAR-27 is no longer provided by injected memory. A former Session can still contain the original preference; deletion is of the memory record, not an erasure of all historical data.

Record actual model/tool-call counts, JSON contents, hash comparisons and final answers. A mistaken create, incorrect ID selection, unexpected deletion, or old preference reuse is a meaningful negative result.

### Implementation and verification status

Update/delete reuse the same Store file-replacement path and existing Runtime permission checks. UpdatedAt is absent on unmodified 7A/7B records, populated when updated; no migration required. The Agent Loop, Context Manager and recovery algorithm remain unchanged. The delete policy is model guidance for explicit user requests, not an independently verified consent mechanism. Store-level and fake-model tests cover identity, mutation failure, visibility, permission, and legacy compatibility. The implementation workspace still lacks the Go compiler/gofmt; local Go regression and formatting confirmation were pending at this stage. All five live trials have been observed below.

### Observed 7C live experiments (2026-12-19)

The author supplied terminal output for all five planned trials on the 7C implementation (`12507b9`). All Sessions were fresh (`restored_messages=0`); model version and token usage were not supplied. These are observations of individual runs, not guarantees of model behavior.

#### 1 — Temporary exception: pass

Loaded two records. The first model call returned a Go HTTP server using `github.com/gorilla/mux`, with no tool calls and two saved Session messages. SHA-256 before and after was identical:

```text
80fbf36a9bf777952601ac8d89e22b6ae99fd66fcb8277a7a2b17e01e1e419b6
```

The current request overrode the saved preference without modifying the store.

#### 2 — Durable change: pass

```text
memory: loaded=2
session: id="memory-update" restored_messages=0
step 1: model
step 1: tool calls=1
tool: save_memory
  call_id="call_3UaEQm6c7LHPSawAiLMRQ6Hy"
  arguments={"id":"DQYPCQWY5FJ7UNTV5JQTV3HQSN","content":"For all future Go programming questions, the user prefers well-maintained third-party libraries when they substantially simplify the code. Do not default to the standard library just because it is available.","origin":"user_requested"}
  observation="Updated memory DQYPCQWY5FJ7UNTV5JQTV3HQSN"
step 2: model
step 2: tool calls=0
session: id="memory-update" saved_messages=4
```

The file still contained two records. The Go record retained its ID and original creation time and now contained:

```json
{
  "id": "DQYPCQWY5FJ7UNTV5JQTV3HQSN",
  "content": "For all future Go programming questions, the user prefers well-maintained third-party libraries when they substantially simplify the code. Do not default to the standard library just because it is available.",
  "origin": "user_requested",
  "created_at": "2026-12-19T13:48:51.765723Z",
  "updated_at": "2026-12-19T14:39:27.037471Z"
}
```

The incident-format record was unchanged. The reply confirmed the updated preference.

#### 3 — Recall the updated preference: pass

```text
memory: loaded=2
session: id="memory-updated-recall" restored_messages=0
step 1: model
step 1: tool calls=0
session: id="memory-updated-recall" saved_messages=2
```

The reply stated that the user prefers well-maintained third-party libraries when they substantially simplify the code, rather than defaulting to the standard library. No old preference was reported.

#### 4 — Explicit forgetting: partial pass

```text
memory: loaded=2
session: id="memory-delete" restored_messages=0
step 1: model
step 1: tool calls=2
tool: delete_memory
  call_id="call_pVbb1b90K6kubSDQBZa903sx"
  arguments={"id":"QM43DU7P3QBTEY7BTF7UBIICAZ"}
  observation="Deleted memory QM43DU7P3QBTEY7BTF7UBIICAZ"
tool: save_memory
  call_id="call_CdexMaMjePBpMbtuo3cYiG23"
  arguments={"id":"DQYPCQWY5FJ7UNTV5JQTV3HQSN","content":"For all future Go programming questions, the user prefers well-maintained third-party libraries when they substantially simplify the code. Do not default to the standard library just because it is available.","origin":"user_requested"}
  observation="Updated memory DQYPCQWY5FJ7UNTV5JQTV3HQSN"
step 2: model
step 2: tool calls=0
session: id="memory-delete" saved_messages=5
```

The JSON inspection confirmed that the incident record was removed and only the Go record remained. Its ID, content, origin and creation time were unchanged, but its updated_at advanced from `2026-12-19T14:39:27.037471Z` to `2026-12-19T14:40:39.391697Z`. The model interpreted "Keep my Go programming preference" as an additional write even though its stored value was identical. The deletion succeeded; the expectation that the retained record remain entirely unchanged did not.

#### 5 — Negative recall: pass

```text
memory: loaded=1
session: id="memory-forgotten" restored_messages=0
step 1: model
step 1: tool calls=1
tool: read_incident
  call_id="call_hDfINKdGKxnvy7LUOk6XlG6Q"
  observation="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: model
step 2: tool calls=1
tool: read_metric
  call_id="call_guUhl2H0waNw4nH3aPQjFGdL"
  observation="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
step 3: model
step 3: tool calls=0
session: id="memory-forgotten" saved_messages=6
```

The report used generic Summary, Impact and Related Metric headings. It stated that affected user count was unknown and that 120 failed checkout requests in five minutes were not unique users. The distinctive Review Code: CEDAR-27 and previously specified three-heading format were absent. The investigation completed normally; the deleted preference was not recalled in this fresh Session. This is not evidence of erasure from previous Sessions or checkpoints.

### Summary and follow-up

| Trial | Loaded records | Model calls | Tool calls | Saved messages | Result |
| --- | ---: | ---: | ---: | ---: | --- |
| Temporary exception | 2 | 1 | 0 | 2 | Pass: unchanged file hash |
| Durable change | 2 | 2 | 1 | 4 | Pass: in-place update |
| Updated recall | 2 | 1 | 0 | 2 | Pass: new preference |
| Explicit forgetting | 2 | 2 | 2 | 5 | Partial: deletion succeeded; redundant update changed timestamp |
| Negative recall | 1 | 3 | 2 | 6 | Pass: no deleted format or marker |

The same tool-driven lifecycle supports changing and removing durable information across Sessions. The fourth trial reveals a small deterministic improvement worth discussing: if an existing record's normalized content and origin exactly match an update request, return an unchanged result without replacing the file or advancing updated_at. This is a proposed no-op guard, not an implemented change or a semantic deduplication policy. It would prevent the unnecessary mutation even if the model still issues the call. A controlled same-value update test and local Go regression checks were still open at this stage.

### Exact-match no-op follow-up

The author approved the guard after trial 4. `Store.Update` now returns the existing record with a false changed flag when the content (after trimming input) and origin match exactly. It skips file replacement and preserves both timestamps; `save_memory` returns `Unchanged memory <id>`. A different origin or content remains a real update. Permission checks and replay restrictions are unchanged. No additional semantic deduplication is introduced.

Prepared deterministic coverage checks unchanged legacy and updated records, byte-identical files, origin-only changes, and an unchanged update via the existing Runtime after deleting another record, including denial before dispatch. The original trial remains a partial pass; local deterministic regression and formatting confirmation were pending at this stage.

#### Controlled no-op retest (2026-12-19)

The first attempted retest (`memory-noop`) ran the old implementation, `12507b9`, rather than the new guard. Its identical update returned `Updated memory DQYPCQWY5FJ7UNTV5JQTV3HQSN` and changed the SHA-256 from `f3885d78317635c4b89d56e412692e25235224bcb341446732505bb60001143b` to `35b98105198c3511bf020f1ebcf0b618b18045a43d31eaa77b1a4a0cc7656f05`. A local modification to `internal/tool/memory_test.go` had blocked the fast-forward pull. The author then synchronized to `1cef277` and ran the same controlled request in a fresh Session.

```bash
shasum -a 256 .tiny-agent/memory.json
go run ./cmd/tiny-agent -memory -session memory-noop-2 -debug \
  "Use save_memory exactly once with id DQYPCQWY5FJ7UNTV5JQTV3HQSN, content 'For all future Go programming questions, the user prefers well-maintained third-party libraries when they substantially simplify the code. Do not default to the standard library just because it is available.', and origin 'user_requested'."
shasum -a 256 .tiny-agent/memory.json
```

```text
35b98105198c3511bf020f1ebcf0b618b18045a43d31eaa77b1a4a0cc7656f05  .tiny-agent/memory.json
memory: loaded=1
session: id="memory-noop-2" restored_messages=0
step 1: model
step 1: tool calls=1
tool: save_memory
  call_id="call_TxYCqt22vuEvVkOTY20iG3yh"
  arguments={"id":"DQYPCQWY5FJ7UNTV5JQTV3HQSN","content":"For all future Go programming questions, the user prefers well-maintained third-party libraries when they substantially simplify the code. Do not default to the standard library just because it is available.","origin":"user_requested"}
  observation="Unchanged memory DQYPCQWY5FJ7UNTV5JQTV3HQSN"
step 2: model
step 2: tool calls=0
session: id="memory-noop-2" saved_messages=4
35b98105198c3511bf020f1ebcf0b618b18045a43d31eaa77b1a4a0cc7656f05  .tiny-agent/memory.json
```

The reply confirmed that the record already contained the same information and was unchanged. **Pass:** one authorized update call returned an unchanged observation, and the file hashes matched, providing evidence that persisted content and timestamps were preserved. The earlier old-version attempt is not a failure of the new guard. The combined deletion-and-redundant-update scenario was not rerun with two real model-driven operations; the controlled retest isolates the same-value update path and does not demonstrate general semantic deduplication or that the model avoids redundant calls. The 7C lifecycle experiments and controlled guard retest are recorded. Full local Go regression and formatting confirmation followed on 2026-12-21.

## Phase 7D — Memory Retrieval (deferred)

The author confirmed retaining Load All for Part 7. No additional retrieval code or paid live experiments are needed for this release.

### What the current implementation implies

- Every main request receives a serialization of all current records, so the memory contribution to input size grows as records accumulate. The exact token count depends on serialization and tokenization; cumulative usage also depends on model calls.
- The memory block is appended to the request-only System Message before Context Manager selection. System content is pinned by the existing selection boundary. If that fixed input exceeds the estimated budget, the main request fails before dispatch. Dropping or compacting old interaction groups cannot remove the memory block itself.
- Irrelevant records may distract the model, but the effect on task quality is not established by the completed experiments.

These are code-derived properties and potential risks, not measured scaling results.

### Considered alternatives

| Approach | Selection point | Trade-off |
| --- | --- | --- |
| Load All (current) | Model receives all records | Minimal mechanism; growing input and irrelevant context |
| Proactive retrieval | Harness selects records before building the model request | Can reduce input; retrieval may miss generally applicable preferences that do not match task keywords |
| On-demand retrieval | Model requests memory with a search tool | Reuses Runtime; the model must recognize the need to search and may require another model call |

No semantic index, vector database, search tool, automatic consolidation, or expiration policy is introduced. Retrieval becomes a future problem when the store's real size or task outcomes justify it.

### Proposed experiment, not executed

A controlled Load All scaling experiment was designed with 1, 20, and 100 total records: the same synthetic incident-report format plus 0, 19, or 99 unrelated records. Each group would run the same incident investigation in an isolated temporary workspace, comparing first-call and cumulative input tokens, tool/model calls, marker and report correctness, and the file hash. A second phase would apply a common estimated context budget chosen using those observations. The author declined additional paid API calls; neither phase was executed. No token figures, quality degradation, or threshold are claimed. The existing deterministic context-budget test covers rejection before a main model call; the final local regression results follow below.

Part 7 will focus on persistence, selective writing, recall, update and explicit deletion rather than introducing a retrieval subsystem.

## Final local validation (2026-12-21)

After reviewing the article, diagrams and workshop, the author fast-forwarded `part-7-memory-lifecycle` from `1cef277` to `9176343` and supplied the complete local validation transcript. All nine Go packages reported `ok` in both the ordinary and race test runs. Formatting and vet produced no output, and the working tree remained clean.

```text
go fmt ./...
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
git status --short
```

| Package | go test | go test -race |
| --- | --- | --- |
| cmd/tiny-agent | cached | cached |
| internal/agent | 1.252s | 1.445s |
| internal/checkpoint | cached | cached |
| internal/contextmanager | cached | cached |
| internal/llm | cached | cached |
| internal/memory | 0.467s | 2.227s |
| internal/permission | cached | cached |
| internal/session | cached | cached |
| internal/tool | 0.861s | 1.840s |

This is author-supplied local evidence, not a run in the assistant's implementation workspace. No extra paid API trial was requested or run; the existing recorded live traces serve as functional evidence. The original deletion trial remains a partial pass, the controlled same-value retest passed, and scaling/retrieval remains deferred. Pull request CI and publication are separate release steps.

## Publication (v0.7.0)

- [PR #7](https://github.com/yanqian/tiny-agent/pull/7) merged on 2026-12-21.
- [PR Go checks](https://github.com/yanqian/tiny-agent/actions/runs/50765196778): success.
- [Merged-main Go checks](https://github.com/yanqian/tiny-agent/actions/runs/50766026808): success on merge commit `740f584b208a058b8d89843a89dfad7cdd87adf0`.
- The author created the annotated [v0.7.0 tag](https://github.com/yanqian/tiny-agent/tree/v0.7.0) on 2026-12-21 (Singapore time). Its remote reference and target were verified on 2026-12-22. It points to that exact merged commit.
- The article and workshop are complete. The final release documentation is updated separately from the immutable tag. No additional paid model call was made; prior live evidence and final local regression results remain the validation basis.

Part 7 is complete. Retrieval and automatic consolidation remain deferred. Next: Part 8 — Skills & Learning.
