# 动手实验 10 · 可靠性与可观测性

[原文](../10-reliability-observability.md) · [第 10 章](../../articles/zh-CN/10-reliability-observability.md) · [研究笔记](../../docs/zh-CN/research/10-reliability-observability.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 10 章](../../articles/zh-CN/10-reliability-observability.md)。先读一份真实的执行记录，再测试两种保存失败的情形，最后判断任务完成得怎么样。主实验全程离线，不需要 API 密钥或付费模型调用。

## 1. 准备环境

需要 Go 1.26.1 或更高版本，以及离线查看跟踪记录的 `jq`。检查并保存本地改动后，切到已发布的 `v0.10.0`。

```bash
git fetch origin --tags
git switch --detach v0.10.0
```

第一次下载仓库，或想为选做实验配置 API，可以参考[动手实验 01](01-agent-loop.md)。

## 2. 离线读一份真实的执行跟踪记录

使用[归档的 JSONL 文件](../../docs/research/examples/part-10/delegation-10a.jsonl)。文件保留了作者在 10A 实验中记录的事件和数值，原始关联 ID 换成了简写，同一个 ID 始终用同一个简写。

```bash
TRACE=docs/research/examples/part-10/delegation-10a.jsonl

jq -r '[.event, .run_id, (.parent_run_id // "-"), (.tool // .model_kind // "-"), (.outcome // "-"), (.duration_ms // "-")] | @tsv' "$TRACE"
```

先统计实际调用模型的次数，两个子 Agent 的调用也要算。

```bash
jq -s '[.[] | select(.event == "model_finished")] |
  group_by(.run_id) |
  map({run_id: .[0].run_id, calls: length})' "$TRACE"
```

预期 3 个 Run ID 各有 2 次模型调用，共 6 次。父任务的预算计数已经包含子任务的消耗，不能再把它们加一遍。

接着查看模型服务上报的用量，以及父任务从开始到结束的耗时。

```bash
jq -s '[.[] | select(.event == "model_finished" and .usage != null)] |
  {reported_calls: length,
   input_tokens: (map(.usage.input_tokens) | add),
   output_tokens: (map(.usage.output_tokens) | add)}' "$TRACE"

jq -s '[.[] | select(.event == "run_finished" and .parent_run_id == null)] |
  .[0].duration_ms' "$TRACE"
```

预期 6 次调用都上报了用量，合计输入 2,235 个 token、输出 297 个 token。父任务耗时 10,440 毫秒。其他记录如果缺少 `Usage`，不能把缺失的用量记成零。

最后检查执行了哪些工具，有没有失败。

```bash
jq -r 'select(.event == "tool_finished") |
  [.tool, .outcome, .operation_id] | @tsv' "$TRACE"
```

预期 `delegate_tasks`、`read_incident`、`read_metric` 各执行一次，全部成功。用每条结束事件的操作 ID 找对应的开始事件。两个子任务都指向父 Agent 发起委派时的那个操作 ID。

## 3. 在两个时点让检查点保存失败

```bash
go test ./internal/checkpoint -run '^TestReliability' -v
```

这两个集成测试使用预设的模型回复，在临时目录里真实读写 JSON 文件。程序执行到指定位置时，我们让保存检查点的回调返回错误。

| 测试 | 应该看到什么 |
| --- | --- |
| `TestReliabilityCheckpointFailureBeforeDispatch` | 工单处理函数还没启动，运行就失败了。上次保存的快照仍能加载，跟踪记录里没有工具开始事件。 |
| `TestReliabilityResumeCommittedTicketFromDisk` | 工单已经写入，保存工具结果时却失败了。新 Agent 加载“工具执行中”的检查点，复用原来的幂等键完成任务，没有再建一张工单。 |

作者在本地跑过这两个测试，都通过了。尤其留意第二个测试。第一份记录里，工具执行成功，整次运行却失败了。恢复时，同一个工具调用 ID 对应了新的操作 ID，这一次运行成功完成。

这里模拟的是两个指定位置的回调失败。测试并未让进程真的崩溃、让机器断电或让多个进程同时恢复。

想做完整的本地回归检查，执行以下命令。

```bash
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
```

最后一条命令应该没有输出。以上测试都不用真实模型。

## 4. 离线评估一次任务

打开 [9A 首次实验和复测记录](../../docs/zh-CN/research/09-subagents-delegation.md#真实模型实验结果2026-12-22)，尝试回答三个问题。

- 报告保留了故障事实吗？有没有明确说受影响的用户数未知？
- 父 Agent 用上了子 Agent 查到的结果吗？
- 有没有多余的查询或失败的查询？总共调用了几次模型？

首次实验的报告基本正确，但多了一次失败的查询，共调用 6 次模型。复测时子 Agent 返回了结构化证据，父 Agent 省掉了那次查询，共调用 5 次模型。

对照 [10C 评估报告](../../docs/zh-CN/research/10-reliability-observability.md#10c--怎样判断用户交代的任务有没有做好)看看你的判断。这些具体案例还不足以证明整体表现有统计意义上的提升。

## 选做：记录一次自己的真实运行

到这里主实验已经完成。如果想看一次新运行中的事件，才需要执行下面的命令。这一步可能产生 API 费用。按第 1 章实验设置 `OPENAI_API_KEY` 和 `OPENAI_MODEL`，只用模拟数据，每次指定新的输出文件名。

```bash
mkdir -p .tiny-agent/traces

go run ./cmd/tiny-agent \
  -delegate -tool-calls single -steps 8 \
  -trace .tiny-agent/traces/my-delegation.jsonl \
  "Use delegate_tasks exactly once for two independent tasks:
  (1) Read incident demo-42 using read_incident and summarize only the incident record.
  (2) Read checkout_errors using read_metric and explain what it measures.
  Combine their findings into one report without repeating successful lookups."
```

设好 `TRACE=.tiny-agent/traces/my-delegation.jsonl`，再用第 2 节的命令查看。CLI 会拒绝覆盖已有文件。如果模型的行为和归档记录不同，记下差异即可，不必反复付费重跑。

实验证据和局限见[研究笔记](../../docs/zh-CN/research/10-reliability-observability.md)与[行为规格](../../docs/zh-CN/specs/010-reliability-observability.md)。
