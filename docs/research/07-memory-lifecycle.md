# Memory Lifecycle — 讨论笔记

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

Validation status: the implementation workspace does not have the Go toolchain (the executable named go is not the Go compiler; gofmt is absent). The requested go fmt, go test, race tests and go vet checks could not execute. Author/CI validation and live experiments remain pending.

### Open questions

Origin is model-declared rather than verified provenance. A memory may be erroneous, stale or contain adversarial text; labeling it reference data in a System Message is guidance, not an isolation guarantee. User instructions or tool arguments can still contain a memory's content in ordinary History. Full-memory injection has a bounded-context cost, and a successful write is independent of later run success. Do not assume autonomous writing quality, deduplication, conflict handling, deletion from past histories, concurrent consistency or a general retrieval strategy.
