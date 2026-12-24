# 动手实验 04 · 运行中如何引导和中断 Agent

[原文](../04-steering-interruptions.md) · [第 4 章](../../articles/zh-CN/04-steering-interruptions.md) · [研究笔记](../../docs/zh-CN/research/04-steering-interruptions.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 4 章](../../articles/zh-CN/04-steering-interruptions.md)。这里用模拟工具做实验，不会改动真实的外部系统。

## 1. 准备环境

使用 Go 1.26.1 或更高版本。切换版本前先保存本地改动。

```bash
git fetch origin --tags
git switch --detach v0.4.0
go mod download
go test ./...
go test -race ./...
go vet ./...
```

第 4 章的实现保存在 `v0.4.0` 标签中。要调用真实模型，请按[动手实验 01](01-agent-loop.md) 配置 `OPENAI_API_KEY` 和 `OPENAI_MODEL`。调用可能产生费用，调试日志会打印模拟工具的原始返回结果。

只有运行期间，交互式命令行才接收指令。输入结束（EOF）后，正在做的任务还会继续。任务完成且队列为空时，进程就会退出。下面给工具人为加了 10 秒的延迟，方便你赶在下一个安全点前输入指令。这段等待也可以取消。

## 2. 用插队指令改变当前任务

```bash
go run ./cmd/tiny-agent -interactive -tool-delay 10s -debug \
  "Read incident demo-42 and metric checkout_errors using both tools in one batch. Report the findings."
```

如果模型一次请求了两个工具，且 `read_incident` 排在前面，请在它等待时输入下面这条指令。

```text
/steer Do not read the metric. Report only the incident information.
```

依次找出 `steering: queued`、故障记录、`tool skipped: read_metric`、`steering: applied` 和下一次模型调用。确认查询指标的处理函数确实没有执行。模型可能一次请求了别的工具组合，也可能又读了一次故障记录。把这些行为记下来，不要据此判定程序测试失败。如果它只请求了一个工具，这次就看不到同批工具执行到一半被跳过的现象。

## 3. 把后续任务排进队列

```bash
go run ./cmd/tiny-agent -interactive -tool-delay 10s -debug \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

在第一个工具等待期间，输入下面的指令。

```text
/follow Summarize the findings in Chinese.
```

检查第一份答案是否出现在 `follow-up: starting next task` 之前，第二个任务是否从第 1 步重新计数。第二份回答应保留故障影响、受影响人数未知，以及 5 分钟内有 120 次请求失败这几个事实，不能把次数当成人数。原实验中第二个任务没再调用工具，你的结果可能不同。

## 4. 取消运行

再运行一次第 2 节的启动命令。在第一个工具等待期间输入下面的指令。

```text
/cancel
```

预期看到 `context canceled`。正在等待的调用没有完成，也就没有对应的完成结果，后续工具不会执行。`go run` 会显示 `exit status 1`。这里只验证模拟工具能配合取消，不能说明外部写入可以回滚。

## 5. 用确定性测试核对行为

```bash
go test -v ./cmd/tiny-agent
go test -v ./internal/agent -run 'TestSteering|TestFollowUp|TestCancellation|TestTaskCompletion|TestConcurrentAdmission'
go test -v ./internal/contextmanager
go test -v ./internal/llm -run TestOpenAICancellationInFlight
go test -race ./internal/agent -run TestConcurrentAdmissionAtRunExit -count=100
```

对照 [steering.go](../../internal/agent/steering.go)、[followup.go](../../internal/agent/followup.go)、[agent.go](../../internal/agent/agent.go) 和 [interactive.go](../../cmd/tiny-agent/interactive.go)，检查跳过的工具结果怎样关联到原调用、用户指令怎样保留、任务预算何时重置、回调按什么顺序执行，以及程序何时停止接收新指令。实测记录和局限见[研究笔记](../../docs/zh-CN/research/04-steering-interruptions.md)。

## 选做：开启压缩后再发插队指令

运行下面的命令两次，第一次把预算设为 450，第二次改成 355。

```bash
go run ./cmd/tiny-agent -interactive -context-budget 355 -compact \
  -tool-delay 10s -trace-usage -trace-estimate -timeout 180s -debug \
  "Investigate demo-42. Read the incident and then its related metric in separate tool calls. Report all findings."
```

在读取故障记录的工具等待期间，输入下面的指令。

```text
/steer Continue the investigation, but report the final findings in Chinese. Clearly distinguish failed requests from affected users.
```

原实验中，预算为 450 个 token 时没有压缩。预算降到 355 时触发了压缩，用户指令保留下来，回答却漏掉了部分故障细节。模型回复和摘要长度会变，不能只看阈值。请核对压缩日志，以及去掉关联 ID 后的估算值。

还可以试一次和时机有关的预算冲突。使用[压缩期间收到插队指令](../../docs/zh-CN/research/04-steering-interruptions.md#压缩过程中收到插队指令)里的命令和指令，等生成摘要的辅助调用开始后、返回前再提交指令。原实验里，新指令使程序在下一次主调用前报了预算错误。你也可能遇到重建后仍能放下，或错过输入时机的情况。工具延迟不会延长辅助模型调用。详细用量和局限见[两种预算的对比](../../docs/zh-CN/research/04-steering-interruptions.md#指令引导与摘要压缩同时开启)。
