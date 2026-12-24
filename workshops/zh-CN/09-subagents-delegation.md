# 动手实验 09 · 子 Agent 与任务委派

[原文](../09-subagents-delegation.md) · [第 9 章](../../articles/zh-CN/09-subagents-delegation.md) · [研究笔记](../../docs/zh-CN/research/09-subagents-delegation.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 9 章](../../articles/zh-CN/09-subagents-delegation.md)。先把一项只读调查交给子 Agent，再让两个互相独立的任务并行执行。只使用模拟数据。

## 1. 准备环境

需要 Go 1.26.1 或更高版本。检查并保存本地改动后，切到已发布的 `v0.9.0`。

```bash
git fetch origin --tags
git switch --detach v0.9.0
go test ./...
go test -race ./...
go vet ./...
```

首次获取仓库和配置 API 的步骤见[动手实验 01](01-agent-loop.md)。

按[动手实验 01](01-agent-loop.md) 设置 `OPENAI_API_KEY` 和 `OPENAI_MODEL`。两次真实实验可能产生费用。第 4 节的测试无需 API 密钥。这里仅开启委派功能，不创建会话或检查点文件。

## 2. 委派一次调查

```bash
go run ./cmd/tiny-agent \
  -delegate -tool-calls single -steps 8 -debug \
  "Delegate the investigation of demo-42 to a subagent. Use its findings to produce the final incident report."
```

按顺序核对日志和报告。

- 父 Agent 调用一次 `delegate_task`，随后出现以 `subagent:` 开头的子任务日志。
- 子 Agent 先后读取 `demo-42` 和 `checkout_errors`，然后返回答案。
- 父 Agent 收到一条工具结果，里面有 `answer` 和 `evidence`，能看到原始的工具参数和返回结果。
- 最终报告写明 5 分钟有 120 次请求失败，没有据此推断受影响的用户数。

原来的复测中，子 Agent 调用了 3 次模型，父 Agent 调用了 2 次。子任务返回时，共享预算已用 4 次、剩 4 次。父 Agent 最后又调用了一次模型，还剩 3 次。父 Agent 没有重复查询。

在引入结构化证据之前，第一次实验里父 Agent 多查了一次 `Checkout errors`，而且没查到。本节用改进后的版本复测即可，不必专门复现之前那次失败。

## 3. 并行执行两个独立任务

```bash
go run ./cmd/tiny-agent \
  -delegate -tool-calls single -steps 8 -debug \
  "Use delegate_tasks exactly once for two independent tasks:
  (1) Read incident demo-42 using read_incident and
  summarize only the incident record.
  (2) Read checkout_errors using read_metric and
  explain what it measures.
  Combine their findings into one report without
  repeating successful lookups."
```

提示词里直接给出指标名，第二个任务就不必等第一个返回。查看两个带编号的子任务日志，以及整批任务共同返回的那条工具结果。结果按输入顺序排列，谁先做完都一样。

下面节选了原实验的几行日志。

```text
delegate batch: start children=2 parent_model_calls=1 child_max_model_calls=3
subagent[2]: start
subagent[1]: start
subagent[2]: step 1: model
subagent[1]: step 1: model
...
delegate batch: finish parent_model_calls=5 remaining=3
step 2: model
step 2: tool calls=0
```

每个子 Agent 最多可以调用 3 次模型，实际各用了 2 次。算上父 Agent 最后一次调用，总共用了 6 次，剩 2 次。每项结果都有各自的 `task`、`model_calls`，以及包含 `answer` 和 `evidence` 的结果对象。最终报告保留了准确的指标名，并说明受影响的用户数未知。

日志能看出两个子任务有一段时间同时在执行，这里没有比较耗时。两次成功实验共调用了 11 次模型。实际表现可能不同，记录偏差就好，不必为了复现理想顺序反复付费。如果只想看并发，可以只跑第 3 节。

## 4. 确定性测试（无需调用 API）

在仓库根目录执行以下命令。

```bash
go test -v ./internal/tool -run 'TestDelegateTask'
go test -v ./internal/agent -run 'TestDelegate'
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
```

这里使用按脚本回复的模型。测试并发时，规定一个子 Agent 必须等另一个完成，才能拿到自己的第一次模型回复。这样就能验证两个任务确实同时在跑，无须靠 `sleep` 猜时机。

其他测试检查了证据能否原样返回、消息历史是否独立、是否重新检查当前权限、预算耗尽的行为，以及一个子任务失败时另一个能否成功。还检查输出顺序、取消和恢复时拒绝未完成的委派。无需另外调用真实模型来模拟失败或测量时序。

设计约束和实测结果见[研究笔记](../../docs/zh-CN/research/09-subagents-delegation.md)与[行为规格](../../docs/zh-CN/specs/009-subagents-delegation.md)。
