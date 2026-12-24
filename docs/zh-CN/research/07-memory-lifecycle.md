# 记忆的生命周期 — 讨论笔记

[原文](../../research/07-memory-lifecycle.md) · [第 7 章](../../../articles/zh-CN/07-memory-lifecycle.md) · [动手实验](../../../workshops/zh-CN/07-memory-lifecycle.md) · [配套资料](../README.md)

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论区分 Working（当前任务）、Episodic（历史经历）、Semantic（长期知识和偏好）与 Procedural（Skills/方法）Memory。这是一种分析方式，不能据此断言各框架都采用相同分类。

用户交接记录称此前讨论过 Hermes 与 OpenClaw 的 Markdown-based Memory、Memory Flush、Daily/Long-term Memory、Hybrid RAG、BM25、Vector Search、Recency Decay、MMR、Scheduled Dreaming 和 Consolidation。当前仓库没有对应官方链接、commit 或源码证据，不能将这些机制全部归属于任一项目。

候选架构将 Agent Loop（任务执行）、Memory Subsystem（经验积累）与 Dreaming Loop（长期知识整合）分开。它是未来研究方向，不代表现在创建模块。下一步核实具体项目版本、机制归属、触发时机、算法和用户编辑/删除方式。

相关问题见 [待研究问题](../../questions.md)，外部证据统一登记在 [参考资料](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。

## 7A 阶段 · 持久化记忆

第 6 章结束后，作者确认从以下几个方向入手。

- 会话（Session）保留已经完成的对话历史。上下文管理器为一次模型调用组织输入。记忆（Memory）把可以复用的信息单独保存，供不同会话使用。
- 写入记忆既可以由用户明确要求，也可以由 Agent 自主判断。先在现有循环里提供一个工具，不在任务结束后另调一次模型提取记忆。7B 会先观察自主写入的实际表现，再决定是否需要增加机制。
- 每条记录都有 ID、内容、标注的来源和创建时间。用单个本地 JSON 文件保存，同一时刻只由一个写入者顺序操作。更新、删除和语义去重留到后续的生命周期实验中考虑。
- 保留原始历史。先为本次请求复制一份系统消息，把当前全部记忆作为参考资料加到副本里，再按已有规则做上下文筛选和预算检查。这些资料无权覆盖用户指令或授予权限。

详见[7A 行为规格](../specs/007-memory-lifecycle.md)和[设计决策](../decisions/007-memory-lifecycle.md)。我们有意把原型的范围限制在这里，并未据此推断其他框架的实现方式。

### 真实模型实验计划

使用干净的工作目录、全新的会话 ID 和记忆文件。只用模拟数据。在仓库根目录执行以下命令。

```bash
go run ./cmd/tiny-agent -memory -session memory-a -debug \
  "Remember that my incident reports should use Impact, Evidence and Unknowns as headings, and end with Review Code: CEDAR-27."

jq . .tiny-agent/memory.json

go run ./cmd/tiny-agent -session memory-b -debug \
  "Investigate demo-42 using my preferred report format."

go run ./cmd/tiny-agent -memory -session memory-c -debug \
  "Investigate demo-42 using my preferred report format."
```

预期第一次运行会调用 `save_memory`，保存偏好。第二次不加载旧对话，也不注入记忆。第三次同样没有旧对话，但能收到之前存下的偏好。检查特殊标记 `CEDAR-27`、报告标题、指标数值是否正确，以及报告是否区分请求次数和受影响的用户人数。记录实际工具调用过程、存储中的记录数和最终回答。预期和实测要分开。开启记忆的实验不要复用对照组的会话。

已准备的确定性测试覆盖存储写入和读回、写入失败、数据损坏与参数无效、授权、成功写入后记忆是否可见、跨会话注入、原始历史和检查点与注入内容的隔离、上下文预算计算，以及拒绝恢复没有幂等键的待处理记忆写入。

当时的实现工作区没有 Go 工具链。名为 `go` 的可执行文件并非 Go 编译器，也没有 `gofmt`。因此无法执行要求的 `go fmt`、`go test`、竞态检测和 `go vet`。这个阶段还在等待作者或 CI 确认确定性测试结果。作者提供了下文三次成功的真实实验，稍后的本地结果见最终验证一节。

### 真实模型实验结果（2026-12-19）

7A 的实现提交 `0cb86ff` 完成后，作者在 `part-7-memory-lifecycle` 分支运行了上面三条命令。以下结果来自作者提供的终端输出，助手没有在自己的工作区重新运行。未提供模型版本和 token 用量。

**实验 1 · 用户明确要求保存（`memory-a`）**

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

`jq . .tiny-agent/memory.json` 返回以下记录。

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

**实验 2 · 关闭记忆的对照组（`memory-b`）**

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

报告使用了 `Incident Description`、`Affected User Count`、`Related Metric` 和 `Summary` 几个标题。内容准确说明过去 5 分钟有 120 次请求失败、受影响用户数未知，没有出现 `CEDAR-27`。

**实验 3 · 开启记忆，用户输入与对照组相同（`memory-c`）**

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

| 观测项 | 显式保存 | 对照组 | 开启记忆 |
| --- | ---: | ---: | ---: |
| 恢复的对话消息数 | 0 | 0 | 0 |
| 加载的记忆数 | 0 | 已关闭 | 1 |
| 模型调用次数 | 2 | 3 | 3 |
| 工具调用次数 | 1 | 2 | 2 |
| `save_memory` 调用次数 | 1 | 0 | 0 |
| 保存的会话消息数 | 4 | 6 | 6 |
| 是否使用偏好中的 3 个报告标题 | 不适用 | 否 | 是 |
| 最终回答是否包含 `CEDAR-27` | 是 | 否 | 是 |

三次实际运行都满足各自的验收条件。开启记忆后，Agent 在独立的新会话中沿用了之前的偏好，对照组没有。两次故障排查都执行了相同的两个工具，分别调用 3 次模型。开启记忆的那次没有再调用 `save_memory`。

这些记录无法证明两种方案的 token 成本相同，也不足以判断记忆的整体质量、自主写入能力，或能否对任意语义相同的内容去重。我们只在实验 1 后检查了记忆文件，实验 2 和 3 之后没有复查。这几次没有显式设置上下文预算。当时的确定性回归测试和格式检查仍待确认。

### 还有哪些问题？

来源由模型标注，未经独立验证。记忆里的内容可能有误、已经过时，或带有恶意指令。把它标成系统消息中的参考资料只能提示模型如何使用，无法提供安全隔离。正常的消息历史里，用户指令或工具参数仍可能包含记忆的内容。

全量注入会占用有限的上下文。写入一旦成功，即使后来运行失败也会保留下来。目前还不能对自主写入质量、去重、冲突处理、清除旧历史中的数据、并发一致性或通用检索策略作出保证。

## 7B 阶段 · 探索自主写入记忆（2026-12-19）

作者沿用 7A 的实现，没有改动程序中的提示词或代码，做了 4 次真实模型实验。每次都启用 `-memory -debug`，使用彼此独立、初始为空的会话。起初，存储里只有 7A 保存的故障报告格式偏好。未提供模型和用量元数据。本组实验用来探索具体行为，样本量不足以做统计比较。

### 1a · 日常表达的偏好，未保存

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

回答用 `encoding/json`、`fmt` 和 `log` 演示了如何把示例 JSON 反序列化到结构体里。随后查看 JSON 文件，仍只有 `QM43DU7P3QBTEY7BTF7UBIICAZ` 这一条记忆。模型在本次回答中遵循了偏好，却没有把它持久化。这是自主写入没有达到预期的一次记录。

### 1b · 明确说今后也适用，没说“记住”也保存了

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

回答仍然用标准库演示 JSON 解析。原记录保留，存储里新增了下面一条。

```json
{
  "id": "DQYPCQWY5FJ7UNTV5JQTV3HQSN",
  "content": "For all future Go programming questions, the user prefers examples that use the standard library whenever possible.",
  "origin": "user_requested",
  "created_at": "2026-12-19T13:48:51.765723Z"
}
```

用户没有明确要求保存，模型却主动记住了这条面向未来的偏好。它把来源标成了 `user_requested`，与我们预期的 `agent_inferred` 不同。这里可以看出，用户说出一条长期偏好，与明确要求程序长期保存它，容易混淆。`origin` 由模型填写，无法证明用户同意保存。1a 和 1b 的差异值得继续研究措辞是否影响写入，但两个样本不足以说明因果关系。

### 2 · 仅本次有效的指令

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

模型按这次的临时要求作答，没有写入记忆。运行前后文件的 SHA-256 完全相同。

### 3 · 换个说法重复已有偏好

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

回答用 `fmt` 和 `net/http` 实现了简单的 HTTP 服务器。记忆记录数仍为 2，SHA-256 仍为 `80fbf36a9bf777952601ac8d89e22b6ae99fd66fcb8277a7a2b17e01e1e419b6`。这次没有新增重复记录，但仍然不清楚模型为什么没有写入，也不能推断它能对所有语义相同的记录去重。

### 实验小结

| 实验 | 恢复的消息数 | 加载的记录数 | 模型调用次数 | `save_memory` 调用次数 | 结束时的记录数 | 观察结果 |
| --- | ---: | ---: | ---: | ---: | ---: | --- |
| 1a 日常表达的偏好 | 0 | 1 | 1 | 0 | 1 | 没有按预期长期保存 |
| 1b 明确面向未来的偏好 | 0 | 1 | 2 | 1 | 2 | 已保存，但来源标注与预期不同 |
| 2 临时指令 | 0 | 2 | 1 | 0 | 2 | 未写入，文件哈希不变 |
| 3 换种说法重复偏好 | 0 | 2 | 1 | 0 | 2 | 无重复记录，文件哈希不变 |

通过工具写记忆时，即使用户没说“记住”，模型也有可能主动保存面向未来的偏好。最后两个例子里，模型也都恰当地选择了不写入。但能否稳定地自主提取记忆、准确标注来源，以及普遍做到语义去重，仍然没有得到验证。

单凭这些观察，还不足以支持增加独立的提取步骤或修改代码。先继续评估记忆的更新和删除。等实际表现说明有必要，再考虑加强提示词引导，或在任务结束时单独提取记忆。这个阶段本地确定性回归测试和格式检查结果仍待确认。

## 7C 阶段 · 记忆的生命周期

作者确认在原有工具方案上扩展，无需另外引入记忆管理器。更新和删除时都显式指定 ID。模型负责理解用户的意思是否发生变化，Harness 按确定的规则执行变更。已有记忆都在上下文中可见，这个小规模原型暂时用不上额外的列表或搜索工具。

### 真实模型实验计划

沿用 7A 和 7B 的两条模拟记录。`QM43DU7P3QBTEY7BTF7UBIICAZ` 保存故障报告格式，`DQYPCQWY5FJ7UNTV5JQTV3HQSN` 保存 Go 示例优先使用标准库的偏好。先在本地检查记忆文件，按需备份。使用新的会话 ID，不要删除或替换与实验无关的真实记忆。

1. **临时破例。** 预期记忆保持不变。

```bash
shasum -a 256 .tiny-agent/memory.json
go run ./cmd/tiny-agent -memory -session memory-exception -debug \
  "For this task only, use a third-party router to show a simple Go HTTP server."
shasum -a 256 .tiny-agent/memory.json
```

2. **改变长期偏好。** 更新原来的 Go 记录。

```bash
go run ./cmd/tiny-agent -memory -session memory-update -debug \
  "My Go programming preference has changed. For future examples, prefer well-maintained third-party libraries when they substantially simplify the code. Do not default to the standard library just because it is available."
jq . .tiny-agent/memory.json
```

预期调用 `save_memory` 时带上已有的 Go 记忆 ID，`created_at` 不变，新增 `updated_at`，记录总数不增加。故障报告偏好保持不变。

3. **回忆更新后的偏好。** 再开一个新会话。

```bash
go run ./cmd/tiny-agent -memory -session memory-updated-recall -debug \
  "What is my current preference regarding Go libraries in code examples?"
```

4. **明确要求遗忘。** 只移除故障报告偏好。

```bash
go run ./cmd/tiny-agent -memory -session memory-delete -debug \
  "Forget my saved incident report format and review code. Keep my Go programming preference."
jq . .tiny-agent/memory.json
```

预期调用 `delete_memory` 时传入故障报告偏好的 ID。存储中只剩更新过的 Go 偏好，这条记录本身应完全不变。

5. **检查是否还会想起已删除的偏好。** 在新会话里重做最初的故障排查。

```bash
go run ./cmd/tiny-agent -memory -session memory-forgotten -debug \
  "Investigate demo-42 using my preferred report format."
```

预期故障排查照常完成，但注入的记忆不再提供 `CEDAR-27`。旧会话仍可能包含原来的偏好。删除一条记忆记录，并不会清除所有历史数据。

记录实际模型调用和工具调用次数、JSON 内容、哈希对比及最终回答。误创建新记录、选错 ID、意外删除或再次采用旧偏好，都是值得记录的负面结果。

### 实现与验证进度

更新和删除共用已有的 `Store` 文件替换逻辑和工具运行时权限检查。未经修改的 7A、7B 记录没有 `UpdatedAt` 字段，更新后才填入，不需要迁移数据。Agent 循环、上下文管理器和恢复算法均未改变。

只有用户明确要求时才删除，这是给模型的指引，程序没有独立核实用户的同意。存储层测试和模拟模型测试覆盖记录标识、修改失败、变更可见性、权限和旧记录兼容性。此时实现工作区仍然缺少 Go 编译器与 `gofmt`，本地 Go 回归和格式检查待确认。以下 5 次真实运行均有记录。

### 7C 真实模型实验结果（2026-12-19）

作者在 7C 实现提交 `12507b9` 上完成了计划中的 5 次实验，提供了全部终端输出。每次都用新会话（`restored_messages=0`），未提供模型版本和 token 用量。以下记录只反映每一次具体运行的表现。

#### 1 · 临时破例，通过

加载了 2 条记录。模型第一次调用就返回了使用 `github.com/gorilla/mux` 的 Go HTTP 服务器示例。没有工具调用，会话保存了 2 条消息。运行前后的 SHA-256 完全相同。

```text
80fbf36a9bf777952601ac8d89e22b6ae99fd66fcb8277a7a2b17e01e1e419b6
```

本次请求优先于已保存的偏好，记忆存储没有发生变化。

#### 2 · 改变长期偏好，通过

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

文件里仍有 2 条记录。Go 偏好的 ID 和最初的创建时间都保留了下来，更新后的内容如下。

```json
{
  "id": "DQYPCQWY5FJ7UNTV5JQTV3HQSN",
  "content": "For all future Go programming questions, the user prefers well-maintained third-party libraries when they substantially simplify the code. Do not default to the standard library just because it is available.",
  "origin": "user_requested",
  "created_at": "2026-12-19T13:48:51.765723Z",
  "updated_at": "2026-12-19T14:39:27.037471Z"
}
```

故障报告格式记录未变。回答确认了更新后的偏好。

#### 3 · 回忆更新后的偏好，通过

```text
memory: loaded=2
session: id="memory-updated-recall" restored_messages=0
step 1: model
step 1: tool calls=0
session: id="memory-updated-recall" saved_messages=2
```

回答说明用户希望在维护良好的第三方库能显著简化代码时优先使用这些库，不再一律优先选择标准库。没有提及旧偏好。

#### 4 · 明确要求遗忘，部分通过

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

查看 JSON 确认故障报告偏好已经删除，只剩 Go 偏好。它的 ID、内容、来源和创建时间都没变，`updated_at` 却从 `2026-12-19T14:39:27.037471Z` 变成了 `2026-12-19T14:40:39.391697Z`。模型把“Keep my Go programming preference”理解成还要再写一次，尽管存储里已经有完全相同的值。删除成功了，但保留的记录没有像预期那样完全不变。

#### 5 · 检查是否还会想起已删除的偏好，通过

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

报告采用通用的 `Summary`、`Impact` 和 `Related Metric` 标题。它解释了受影响人数未知，过去 5 分钟的 120 次结账请求失败统计的是请求次数，无法据此确定去重后的用户人数。特殊标记 `Review Code: CEDAR-27` 和原先指定的三个标题组合都没出现。故障排查正常完成，新会话没有回忆起已删除的偏好。至于先前的会话或检查点里是否还留着相关内容，这次实验没有验证。

### 小结与后续问题

| 实验 | 加载的记录数 | 模型调用次数 | 工具调用次数 | 保存的消息数 | 结果 |
| --- | ---: | ---: | ---: | ---: | --- |
| 临时破例 | 2 | 1 | 0 | 2 | 通过，文件哈希未变 |
| 改变长期偏好 | 2 | 2 | 1 | 4 | 通过，更新了原记录 |
| 回忆更新后的偏好 | 2 | 1 | 0 | 2 | 通过，回答采用新偏好 |
| 明确要求遗忘 | 2 | 2 | 2 | 5 | 部分通过，删除成功，多余的更新改变了时间戳 |
| 检查是否还会想起已删除的偏好 | 1 | 3 | 2 | 6 | 通过，已删除的格式和标记均未出现 |

沿用这套记忆工具，就能跨会话修改和删除长期保存的信息。第 4 次实验暴露出一处值得改进的小问题，而且可以由程序确定地判断。如果将输入规范化之后，内容和来源与已有记录完全一致，就直接返回“未变化”，不替换文件，也不更新 `updated_at`。

当时这还只是一个跳过无效更新的建议，尚未实现，也不涉及语义去重。即使模型仍然发起调用，这个判断也能避免不必要的状态变更。当时还需要用相同值做一次受控更新测试，并在本地完成 Go 回归检查。

### 后续改动 · 精确匹配时跳过写入

第 4 次实验之后，作者同意加入上述判断。现在 `Store.Update` 会先去掉输入内容首尾的空白。若内容和来源均完全相同，就返回原记录，将表示有无变化的标志设为 `false`。程序跳过文件替换，两个时间戳都保留，`save_memory` 返回 `Unchanged memory <id>`。只要来源或内容有一个不同，仍然执行更新。权限检查和重放限制没有变化，也没有引入新的语义去重机制。

准备好的确定性测试覆盖数种情况。未更新过的旧记录和已经更新过的记录都能跳过同值写入，文件内容逐字节保持不变，只改变来源时仍会更新。删除另一条记录后，也会通过原有工具运行时提交同值更新，并测试调用在执行前被拒绝的路径。最初那次实验的评价仍为部分通过。当时的本地确定性回归和格式检查尚待确认。

#### 同值更新的受控复测（2026-12-19）

第一次尝试复测（`memory-noop`）时，本地运行的还是旧提交 `12507b9`，新判断并未生效。提交完全相同的值后，工具返回 `Updated memory DQYPCQWY5FJ7UNTV5JQTV3HQSN`，文件的 SHA-256 从 `f3885d78317635c4b89d56e412692e25235224bcb341446732505bb60001143b` 变成了 `35b98105198c3511bf020f1ebcf0b618b18045a43d31eaa77b1a4a0cc7656f05`。原因是 `internal/tool/memory_test.go` 的本地改动阻止了快进拉取。作者随后同步到 `1cef277`，在新会话里重新发起同一条受控请求。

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

回答确认记录里已经有了相同信息，内容没有变化。**复测通过。** 一次获准的更新调用返回了未变化的工具结果，文件哈希相同，表明持久化内容和时间戳都得到了保留。先前使用旧版本的尝试不计为新逻辑失败。

我们没有再让真实模型连续完成删除和多余更新这两个操作。本次复测单独验证了同值更新路径，无法证明程序可以做通用的语义去重，也无法说明模型会主动避免多余调用。7C 生命周期实验和受控复测都已记录。完整的本地 Go 回归和格式检查随后于 2026-12-21 得到确认。

## 7D 阶段 · 记忆检索（暂缓）

作者确认第 7 章继续全量加载（Load All）。本次发布无需增加检索代码或额外付费调用真实模型。

### 从当前实现可以看出什么？

- 每次主模型请求都带上当前所有记录序列化后的内容。记录越多，记忆占用的输入空间就越大。具体 token 数取决于序列化和分词方式，累计用量还与模型调用次数有关。
- 记忆块在上下文管理器筛选消息之前，就已追加到本次请求专用的系统消息中。已有的筛选逻辑会固定保留系统消息。如果这些固定输入本身就超出估算预算，主模型请求会在发出前失败。裁剪或压缩旧交互组也无法移除记忆块本身。
- 无关记录可能干扰模型，但已经完成的实验还无法说明对任务质量的实际影响。

以上是从代码推导的特性和潜在风险，没有做过规模实验。

### 考虑过的几种方案

| 方案 | 在哪一步选择记忆 | 取舍 |
| --- | --- | --- |
| 全量加载（当前方案） | 模型收到全部记录 | 实现简单，输入会持续增长，还可能夹杂无关内容 |
| 主动检索 | Harness 在构建模型请求之前选择记录 | 能减少输入，但有些普遍适用的偏好和任务关键词不匹配，容易漏掉 |
| 按需检索 | 模型调用搜索工具请求记忆 | 能复用工具运行时，但模型要先意识到需要搜索，还可能多调用一次模型 |

目前未加入语义索引、向量数据库、搜索工具、自动合并或过期策略。等实际记录数量或任务结果表明有必要，再研究检索。

### 设计过但没有执行的实验

我们设计了一组全量加载的规模对照实验，总记录数分别为 1、20 和 100。每组都保留同一条模拟故障报告格式偏好，另外加入 0、19 或 99 条无关记录。各组计划在彼此隔离的临时工作区里执行同一个故障排查任务，比较第一次调用和累计的输入 token 数、工具与模型调用次数、标记和报告是否正确，以及文件哈希。第二阶段再根据这些观察选择一个统一的估算上下文预算，应用于各组。

作者决定不再额外付费调用 API，两个阶段都没有执行。这里没有实测 token 数、质量下降结论或临界值。已有的确定性上下文预算测试覆盖了主模型调用发出前被拒绝的情况，最终本地回归结果见下文。

第 7 章聚焦持久化、选择性写入、回忆、更新和明确要求的删除。检索子系统暂缓。

## 最终本地验证（2026-12-21）

作者审阅文章、图示和动手实验后，将 `part-7-memory-lifecycle` 从 `1cef277` 快进到 `9176343`，提供了完整的本地验证记录。全部 9 个 Go 包在普通测试和竞态检测测试中都报告 `ok`。格式化和 `go vet` 没有输出，工作区保持干净。

```text
go fmt ./...
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
git status --short
```

| 包 | `go test` | `go test -race` |
| --- | --- | --- |
| cmd/tiny-agent | 缓存命中 | 缓存命中 |
| internal/agent | 1.252s | 1.445s |
| internal/checkpoint | 缓存命中 | 缓存命中 |
| internal/contextmanager | 缓存命中 | 缓存命中 |
| internal/llm | 缓存命中 | 缓存命中 |
| internal/memory | 0.467s | 2.227s |
| internal/permission | 缓存命中 | 缓存命中 |
| internal/session | 缓存命中 | 缓存命中 |
| internal/tool | 0.861s | 1.840s |

这部分证据来自作者本地，助手没有在实现工作区执行这些命令。我们没有要求或运行额外的付费 API 实验，功能证据沿用已经记录的真实运行日志。最初的删除实验仍是部分通过，受控的同值更新复测通过，规模与检索实验仍暂缓。PR 的 CI 和发布属于后续独立步骤。

## 发布 v0.7.0

- [PR #7](https://github.com/yanqian/tiny-agent/pull/7) 于 2026-12-21 合并。
- [PR 的 Go 检查](https://github.com/yanqian/tiny-agent/actions/runs/50765196778)通过。
- 合并提交 `740f584b208a058b8d89843a89dfad7cdd87adf0` 通过了[合并后 main 的 Go 检查](https://github.com/yanqian/tiny-agent/actions/runs/50766026808)。
- 作者于 2026-12-21（新加坡时间）创建带注释的 [v0.7.0 标签](https://github.com/yanqian/tiny-agent/tree/v0.7.0)。2026-12-22 核对了远端引用和目标，标签准确指向上述合并提交。
- 文章和动手实验已完成。最终发布文档单独更新，已发布的标签保持不动。没有增加付费的模型调用，验证仍以此前的真实运行证据和最终本地回归结果为准。

第 7 章结束。检索和自动合并记忆暂缓研究。下一阶段是第 8 章，技能与学习。
