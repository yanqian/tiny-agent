# Context Management — 讨论笔记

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
