# 第 6 章 · 会话与状态管理

[原文](../../research/06-session-state-management.md) · [第 6 章](../../../articles/zh-CN/06-session-state-management.md) · [动手实验](../../../workshops/zh-CN/06-session-state-management.md) · [配套资料](../README.md)

## 6A 阶段 · 让对话跨进程延续

资料来自作者于 2026-12-17（新加坡时间）提供的终端输出。分支为 `part-6-session-state-management`，实现提交为 `7537a26`。未提供模型名称和 token 用量。这里记录的是实际调用 API 时观察到的行为，确定性测试和 CI 结果另计。

所有问题都围绕模拟故障 `demo-42`。首次运行通过工具取得指标，后续追问和对照实验都明确要求模型不要调用工具。

| 实验 | 恢复的消息数 | 模型调用次数 | 实际执行工具次数 | 保存的消息数 | 实际结果 |
| --- | ---: | ---: | ---: | ---: | --- |
| 1a，`demo-6a` 首次运行 | 0 | 3 | 2 | 6 | 过去 5 分钟有 120 次结账请求失败 |
| 1b，新进程加载 `demo-6a` | 6 | 1 | 0 | 8 | 请求次数和时间窗口相同 |
| 2，新会话 `fresh-6a` | 0 | 1 | 0 | 2 | 缺少数据，无法判断 |
| 3，不使用会话 | — | 1 | 0 | — | 缺少数据，无法判断 |
| 4，`failure-6a`，`steps=2` | 0 | 2 | 1 | 无文件 | 模型调用预算耗尽 |

### 实验 1 · 沿用同一个会话

执行以下命令。

```bash
go run ./cmd/tiny-agent -session demo-6a -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
go run ./cmd/tiny-agent -session demo-6a -debug \
  "How many requests failed? Answer without calling tools."
```

实际日志保留了调用 ID，方便核对调用和结果的对应关系。

```text
session: id="demo-6a" restored_messages=0
step 1: model
step 1: tool calls=1
tool: read_incident
  call_id="call_AHHQROo3a80fcQFoAgSBsJn8" arguments="{\"id\":\"demo-42\"}"
  observation[call_AHHQROo3a80fcQFoAgSBsJn8]="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: model
step 2: tool calls=1
tool: read_metric
  call_id="call_84ulHlhcIkm5ymjaMHJMWs6m" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_84ulHlhcIkm5ymjaMHJMWs6m]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
step 3: model
step 3: tool calls=0
session: id="demo-6a" saved_messages=6
The incident "demo-42" reports that checkout requests are failing for some users, although the exact affected user count is unknown. The related metric, "checkout_errors," indicates that there were 120 failed checkout requests in the last 5 minutes.

session: id="demo-6a" restored_messages=6
step 1: model
step 1: tool calls=0
session: id="demo-6a" saved_messages=8
There were 120 failed checkout requests in the last 5 minutes.
```

保存的历史不包含系统提示词。第一次运行有 1 条用户消息、2 组助手调用和工具结果，以及助手的最终回答，共 6 条。第二次又加了 1 条用户消息和 1 条助手消息，共 8 条。最初的计数来自日志，后来作者提供的 [demo-6a 会话文件](../../research/examples/part-6/sessions/demo-6a.json)也印证了这些数字。

### 实验 2 和 3 · 会话隔离与默认行为

```bash
go run ./cmd/tiny-agent -session fresh-6a -debug \
  "How many requests failed? Answer without calling tools."
go run ./cmd/tiny-agent -debug \
  "How many requests failed? Answer without calling tools."
```

```text
session: id="fresh-6a" restored_messages=0
step 1: model
step 1: tool calls=0
session: id="fresh-6a" saved_messages=2
I'm unable to provide information about the number of failed requests without accessing the relevant data through tools. If you have a specific incident or metric in mind, please provide more details so I can assist you better.

step 1: model
step 1: tool calls=0
I'm unable to provide the number of failed requests without accessing specific data or metrics through the available tools. If you have a specific incident or metric in mind, please provide additional details, and I can retrieve the information for you.
```

两组对照都没有原会话里的证据。回答符合测试条件下对会话延续和隔离的预期，但不能保证每次调用模型都会有相同的表现。

### 实验 4 · 运行失败后不提交会话

```bash
go run ./cmd/tiny-agent -session failure-6a -steps 2 -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
ls -la .tiny-agent/sessions/
cat .tiny-agent/sessions/failure-6a.json
```

```text
session: id="failure-6a" restored_messages=0
step 1: model
step 1: tool calls=1
tool: read_incident
  call_id="call_YLeWTACoAwHOW2m46xQa5FQi" arguments="{\"id\":\"demo-42\"}"
  observation[call_YLeWTACoAwHOW2m46xQa5FQi]="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: model
step 2: tool calls=1
model call budget exhausted
exit status 1

total 16
drwx------@ 4 armstrong  staff   128 Dec 17 15:26 .
drwx------@ 3 armstrong  staff    96 Dec 17 15:25 ..
-rw-------@ 1 armstrong  staff  1786 Dec 17 15:25 demo-6a.json
-rw-------@ 1 armstrong  staff   439 Dec 17 15:26 fresh-6a.json
cat: .tiny-agent/sessions/failure-6a.json: No such file or directory
```

模型第二次回复时提出调用 `read_metric`，但调用预算已经耗尽，工具处理函数没有执行。先前取得的证据和还没执行的调用请求都在内存中，会话却没有提交。6A 有意把功能限定在这里。这个实验没有测试崩溃恢复，也没有在已有会话上实际测试运行失败的情形。

## 6B 阶段 · 显式记录执行状态

作者同意采用完整快照。一次运行从会话历史的副本开始，在自己的历史上工作，等整次运行成功后才提交给会话。对外行为保持不变。接下来的改动只把原先隐含的执行状态明确记录在内存中，不涉及检查点、恢复或新的命令行参数。

后续阶段还要讨论哪些位置值得写入持久化检查点，怎样处理待执行的工具调用、被打断的外部写入和授权恢复，以及恢复时怎样显式追加预算。目前的实验尚未验证任何恢复行为。

2026-12-17，作者快进到 `6135ad9` 后提供了终端输出。`go fmt ./...` 没有列出文件名，`go test ./...` 报告全部 7 个包通过（`cmd/tiny-agent`、`agent`、`contextmanager`、`llm`、`permission`、`session`、`tool`），`go vet ./...` 没有输出诊断信息。作者提供的结果确认了 6B 回归检查通过。未提供竞态检测或 CI 结果。

## 6C 阶段 · 实验计划与后续证据

作者同意按操作保存检查点，通过 `-checkpoint` 显式开启。每次运行只保留最新的 JSON 快照。主模型调用、压缩用的模型调用以及工具调用，都在操作前后各保存一次。运行的最终状态与操作所处阶段分开记录。此阶段不提供恢复或重放。

### 正常完成

```bash
go run ./cmd/tiny-agent -checkpoint -session checkpoint-ok -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
```

预期标准错误输出里会打印运行 ID。该 ID 对应一份检查点文件，结束时应有 `Status=completed`、`Phase=model_returned` 和全部工具结果。用 `cat .tiny-agent/checkpoints/<RunID>.json` 查看。

### 预算耗尽

```bash
go run ./cmd/tiny-agent -checkpoint -session checkpoint-budget -steps 2 -debug \
  "Investigate demo-42. Look up its related metric and report how many requests failed."
```

如果模型按 6A 的顺序执行，预期 `Status=failed`、`Phase=model_returned`，模型调用次数为 2，`History` 中还留着第二个未执行的工具调用请求。这次运行快照可以保留下来，6A 做不到这一点。不过失败后仍不会提交新的完整会话。为了避免旧数据干扰，以上两个实验的会话 ID 都不要复用。

### 工具调用期间取消

```bash
go run ./cmd/tiny-agent -checkpoint -tool-delay 15s -debug \
  "Read incident demo-42 using the read_incident tool."
```

等日志出现 `tool_executing` 检查点后，趁工具还在模拟延迟期间按 Ctrl-C。如果工具在返回前响应了取消，预期运行状态为 `cancelled`，阶段为 `tool_executing`，没有这次调用的返回结果。这里测试的是协作式取消，没涉及进程突然崩溃或真实的外部写入。

### 关闭检查点

去掉 `-checkpoint` 后重复运行。预期不会新增检查点文件，也不会输出检查点追踪信息。用户看到的仍然是正常的命令行回答。

单元测试通过注入检查点写入失败来验证错误处理，不接触真实的外部服务。作者随后在 6D 分支上确认了 Go 检查结果。下文两次成功的 6D 恢复实验提供了两个未完成检查点的证据。后来作者还提供了一份[正常运行完成后的检查点](../../research/examples/part-6/checkpoints/5MKCHZMEFAQJ37GKG747EVMHMU.json)和对应的[会话文件](../../research/examples/part-6/sessions/checkpoint-ok.json)，模型调用用量为 3/8。原始未完成的检查点和完整的检查点写入顺序日志都已无法取得。此处没有关闭检查点的对照记录或竞态检测记录。

## 6D 阶段 · 执行恢复（已验证）

资料来自作者于 2026-12-18（新加坡时间）提供的终端输出和回归确认。在 `part-6-session-state-management` 分支的实现提交 `8c3dcf2` 之后进行了这些实验。归档的检查点已经是任务完成后的最终快照，最初的未完成快照没有保留下来。因此，恢复前的状态依据作者较早的实验描述和实际恢复日志还原。两次调用都使用模拟数据。未提供模型名称和 token 用量。

### 实验 1 · 给原任务追加预算

预算耗尽时的检查点显示，模型已经调用两次，`read_metric` 还在等待执行。原预算上限为 2，会话 `checkpoint-budget` 尚未提交。

```bash
go run ./cmd/tiny-agent -resume YKACZUR3KPUM7QI7XEZUKFZUJB -extra-steps 2 -debug
```

实际终端输出如下。

```text
session: id="checkpoint-budget" restored_messages=0
resume: run="YKACZUR3KPUM7QI7XEZUKFZUJB" task=1 model_calls=2 max_model_calls=4 pending_tools=1
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=tool_executing task=1 step=2 model_calls=2 model_kind="" tool_call_id="call_lOdBL1jpbmsPnpFumnvnBW3V"
tool: read_metric
  call_id="call_lOdBL1jpbmsPnpFumnvnBW3V" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_lOdBL1jpbmsPnpFumnvnBW3V]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=tool_returned task=1 step=2 model_calls=2 model_kind="" tool_call_id="call_lOdBL1jpbmsPnpFumnvnBW3V"
step 3: model
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=model_calling task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
step 3: tool calls=0
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=running phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
checkpoint: run="YKACZUR3KPUM7QI7XEZUKFZUJB" status=completed phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
session: id="checkpoint-budget" saved_messages=6
The incident "demo-42" involves failing checkout requests for some users, with 120 failed checkout requests recorded in the last 5 minutes. The affected user count is currently unknown.
```

**结果通过。** 恢复日志保留了原来的运行 ID，任务仍为 1，循环仍在第 2 步。恢复后已用次数为 2，显式扩充后的上限为 4。Agent 没有先调用主模型，也没有重复执行 `read_incident`，就补齐了缺失的指标查询结果。下一次模型调用发生在第 3 步。任务完成时 `ModelCalls=3`，剩余额度为 1，会话提交了 6 条历史消息。最初加载的会话虽然为空，恢复的运行历史却有内容，它来自检查点。

### 实验 2 · 恢复中断的只读工具调用

作者用以下命令查找未完成的检查点。

```bash
jq -r 'select(.Phase == "tool_executing") |
  [.ID, .Status, .Phase, .ToolCallID] | @tsv' \
  .tiny-agent/checkpoints/*.json
```

查到的记录如下。

```text
E7YVBKJ6WHBT45KRZGKCE3SUEQ      running tool_executing  call_0pLGOIiqAdzTBzXs5TdDPn4R
```

确认原进程已停止后，作者直接恢复，没有追加预算。

```bash
go run ./cmd/tiny-agent -resume E7YVBKJ6WHBT45KRZGKCE3SUEQ -debug
```

实际终端输出如下。

```text
resume: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" task=1 model_calls=2 max_model_calls=8 pending_tools=1
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=tool_executing task=1 step=2 model_calls=2 model_kind="" tool_call_id="call_0pLGOIiqAdzTBzXs5TdDPn4R"
tool: read_metric
  call_id="call_0pLGOIiqAdzTBzXs5TdDPn4R" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_0pLGOIiqAdzTBzXs5TdDPn4R]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=tool_returned task=1 step=2 model_calls=2 model_kind="" tool_call_id="call_0pLGOIiqAdzTBzXs5TdDPn4R"
step 3: model
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=model_calling task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
step 3: tool calls=0
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=running phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
checkpoint: run="E7YVBKJ6WHBT45KRZGKCE3SUEQ" status=completed phase=model_returned task=1 step=3 model_calls=3 model_kind="main" tool_call_id=""
The incident **demo-42** indicates that checkout requests are failing for some users, with an affected user count that is unknown. The related metric shows that there have been **120 failed checkout requests** in the last **5 minutes**. Please note that this is a count of requests, not unique users.
```

**结果通过。** 程序接受了状态为 `running`、阶段为 `tool_executing` 的快照。它沿用待处理的调用 ID 重新发起请求，保存只读查询的结果，在第 3 步新增了 1 次主模型调用。恢复日志中没有再次执行 `read_incident`。预算上限仍为 8，已用次数从 2 增至 3，还剩 5 次。最后一条检查点日志显示状态为 `completed`。本次运行未关联会话。

### 对比与结论

| 对比项 | 实验 1 | 实验 2 |
| --- | --- | --- |
| 恢复时的操作阶段 | `model_returned`（作者描述的预算耗尽场景） | `tool_executing`（实际查到的 `running` 检查点） |
| 恢复前的待处理工具调用 | 尚未发出 | 执行结果未知 |
| 追加的模型调用次数上限 | 2 | 0 |
| 恢复前后的 `MaxModelCalls` | 2 / 4 | 8 / 8 |
| 恢复前后的 `ModelCalls` | 2 / 3 | 2 / 3 |
| 完成后剩余调用次数 | 1 | 5 |
| 任务 ID / 恢复前后的步数 | 1 / 2 → 3 | 1 / 2 → 3 |
| 新增工具调用 / 主模型调用 | 1 / 1 | 1 / 1 |
| 是否再次执行先前的 `read_incident` | 否 | 否 |
| 最终状态 | `completed` | `completed` |
| 会话 | 保存了 6 条消息 | 无 |

两次实验都走通了相同的恢复路径。从 `History` 找回待处理的一批工具调用，通过已有的工具运行时只执行缺少结果的那次只读调用，然后保留原计数，继续原来的模型循环。决定从哪里继续，不需要再问一次模型。

只要保存了状态，进程退出后一次运行仍然可以继续。检查点里的 `running` 既不能证明原进程还在运行，也不能证明它已经停止。调用方必须先确认原进程已停止。

第二个实验验证了工具调用中断后可以从这个位置恢复。至于原处理函数有没有执行，是否已经产生外部影响，缺失的工具结果无法给出答案。只读工具能否重试由可信配置决定，模型无权决定。换个时间重新读取，数据也可能已经更新。当前实现不保证恰好执行一次，不提供自动故障检测、并发恢复保护、会话版本控制或比较并交换（CAS），也不支持从规定范围以外的阶段恢复。

### 回归验证

2026-12-18，作者确认实现分支在本地通过了 `go fmt ./...`、`go test ./...` 和 `go vet ./...`。这项证据来自作者确认，没有独立采集命令输出。实验时终端提示符显示工作区有改动，格式化后的本地内容是否与远端提交逐字节相同也未确认。未提供 `gofmt -l`、竞态检测或 CI 输出。

确定性测试覆盖身份标识和预算、部分执行的工具调用批次、重新检查权限、不安全的调用、检查点格式错误或阶段不受支持，以及加载行为。两次有代表性的 6D 真实模型实验都通过了。外部副作用的恢复留待下一阶段研究。

## 6E 阶段 · 恢复有外部副作用的操作

### 问题与备选设计

`tool_executing` 检查点记录的是执行意图，不能证明外部操作已经生效。创建工单前崩溃，和创建后尚未把工具返回结果（Observation）写入检查点就崩溃，可能留下完全相同的 Agent 快照。

| 方案 | 要求 | 局限 |
| --- | --- | --- |
| 拒绝恢复，人工检查 | 无需外部服务提供额外能力 | 需要用户介入 |
| 查询操作状态 | 外部服务能给出权威结果或状态 | 状态缺失或有延迟时，结果仍可能不明确 |
| 用原幂等键重试 | 服务端将键、实际操作和结果绑定 | 请求内容和服务作用范围必须一致 |

作者同意以带键重试为主，无法确认安全性时拒绝恢复，暂缓接入真实的状态查询。能否安全重放要看当初那次调用。即使一个写入工具后来换成了支持幂等键的处理函数，以前没带键就发出的请求也不会因此变得可以安全重试。

负责控制 Agent 执行的程序（Harness）在首次分派前准备好键并写入检查点，原有工具运行时负责检查权限，将键与模型参数分开传给处理函数。每次逻辑调用只生成一次随机键，这样就不要求模型给出的调用 ID 在不同执行步骤之间也保持唯一。

外部设计背景见[参考资料](../references.md#第-6-章--外部写入的恢复)。本地模拟服务及其原子重命名操作并不具备生产级分布式事务的保证。模拟工单服务单独用一个本地文件保存操作键和工单结果。这个文件属于工单服务，Agent 本身没有多出一种状态存储。

### 实验 1 · 创建工单前退出

下面的初次运行和恢复要在同一仓库进行，并保留完整的工单存储。不要删除已有记录，只检查本次新操作对应的键。使用支持工具调用的模型和现有 API 环境。

```bash
go run ./cmd/tiny-agent -checkpoint -ticket-demo -ticket-crash before-write -debug \
  "Use create_ticket exactly once with title 'Phase 6E before-write'."
```

预期进程在保存 `tool_executing` 后突然退出，检查点中应有一个非空的 `IdempotencyKey`。工单存储里不应存在这个键对应的工单。取日志里的运行 ID 继续，不要从头重跑原任务。

```bash
RUN_ID=<run-id>
KEY=$(jq -r '.IdempotencyKey' ".tiny-agent/checkpoints/${RUN_ID}.json")
test ! -e .tiny-agent/tickets.json || jq --arg key "$KEY" '.[$key]' .tiny-agent/tickets.json
go run ./cmd/tiny-agent -resume "$RUN_ID" -ticket-demo -debug
jq --arg key "$KEY" '.[$key]' .tiny-agent/tickets.json
```

预期为原键新增一条记录，运行 ID、任务 ID 和原模型调用预算保持不变。新的工具结果写入后，Agent 继续执行原有模型循环。如果模型调用额度已用尽，需显式追加。

### 实验 2 · 工单已经创建、工具结果还未保存时退出

```bash
go run ./cmd/tiny-agent -checkpoint -ticket-demo -ticket-crash after-write -debug \
  "Use create_ticket exactly once with title 'Phase 6E after-write'."
```

预期检查点仍停在 `tool_executing`，没有工具结果，但独立的工单存储中已经有这个键对应的工单。

```bash
RUN_ID=<new-run-id>
KEY=$(jq -r '.IdempotencyKey' ".tiny-agent/checkpoints/${RUN_ID}.json")
jq --arg key "$KEY" '.[$key]' .tiny-agent/tickets.json
shasum -a 256 .tiny-agent/tickets.json
go run ./cmd/tiny-agent -resume "$RUN_ID" -ticket-demo -debug
jq --arg key "$KEY" '.[$key]' .tiny-agent/tickets.json
shasum -a 256 .tiny-agent/tickets.json
```

预期返回的工单 ID 和标题与已有记录一致。如果模型没有另行提出新的逻辑建单请求，重试前后文件哈希应该相同。工具结果现在可以保存，原任务也能继续到完成。具体是否立即结束要对照日志，不能预设模型每次都会马上给出最终答案。

显式的崩溃参数让进程直接退出，不执行常规清理逻辑，用来稳定复现两个中断时机。这里没有测试断电、网络异常或并发场景。模拟服务保存的键不过期。模型重新提出的一次调用属于另一次逻辑操作，可能创建新工单。这套机制不会判断两个请求的业务意图是否相同。

### 验证进度

我们用协作式取消和新建的工具实例为两个中断时机补了确定性测试。还测试了带键检查点的保存与重新加载、给尚未分派的调用生成新键、拒绝恢复执行中却没有键的调用、当前工具移除带键执行能力、重新检查权限，以及同一个键对应不同请求内容时的冲突。

据作者报告，两个命令行真实实验已于 2026-12-18（新加坡时间）通过。2026-12-19，作者又确认本地最终 Go 格式化、测试、竞态检测和 `go vet` 通过，详见下文候选版本验证。前两次命令行实验成功无法替代这些检查。

### 实测结果（2026-12-18）

资料来自作者在 `part-6-session-state-management` 分支上运行命令行的实际输出。6E 实现提交为 `62c7aee`。下文节选关键日志，复现所需的命令和预期行为见上文。未提供模型名称和 token 用量。

| 观测项 | 实验 1，`before-write` | 实验 2，`after-write` |
| --- | --- | --- |
| 运行 ID | `3YBIQILNSUI2RBVOUIHTJ2THET` | `R3P46GHGRN23VO6QD23LDVPYZB` |
| 任务 ID | 1 | 1 |
| 工具调用 ID | `call_C0jukkDwNHp3FCm903nRZCQh` | `call_V5v7SqptFmGDdJJJqKrSn40x` |
| 幂等键 | `6MTW5YFGOBA6VD4EQGI6J6MK23` | `QHTKF6VKYW3PEFFUCYTX5JYHTE` |
| 退出时的工单 | 工单文件还不存在 | 已写入 |
| 恢复后的工单 ID | `4A3JIB4MKKTEA23H756SETGFH6` | `34LEFEEFCWBQAB22C6MDEUPV3T`（未变） |
| 已用模型调用次数 / 上限 | 1/8 → 2/8 | 1/8 → 2/8 |
| 最终检查点 | `completed` | `completed` |
| 结果 | 通过，补建了缺失的工单 | 通过，复用已有工单和结果 |

**实验 1 · 写入前退出**

进程保存 `tool_executing` 检查点后退出。

```text
checkpoint: run="3YBIQILNSUI2RBVOUIHTJ2THET" status=running phase=tool_executing task=1 step=1 model_calls=1 model_kind="" tool_call_id="call_C0jukkDwNHp3FCm903nRZCQh"
  idempotency_key="6MTW5YFGOBA6VD4EQGI6J6MK23"
ticket demo: abrupt exit before ticket write
exit status 2
Ticket store does not exist
```

使用 `-resume 3YBIQILNSUI2RBVOUIHTJ2THET -ticket-demo -debug` 恢复。再次调用模型之前，程序沿用了原来的工具调用和幂等键。

```text
resume: run="3YBIQILNSUI2RBVOUIHTJ2THET" task=1 model_calls=1 max_model_calls=8 pending_tools=1
checkpoint: run="3YBIQILNSUI2RBVOUIHTJ2THET" status=running phase=tool_executing task=1 step=1 model_calls=1 model_kind="" tool_call_id="call_C0jukkDwNHp3FCm903nRZCQh"
  idempotency_key="6MTW5YFGOBA6VD4EQGI6J6MK23"
tool: create_ticket
  observation[call_C0jukkDwNHp3FCm903nRZCQh]="Created ticket 4A3JIB4MKKTEA23H756SETGFH6: Phase 6E before-write"
step 2: model
checkpoint: run="3YBIQILNSUI2RBVOUIHTJ2THET" status=completed phase=model_returned task=1 step=2 model_calls=2 model_kind="main" tool_call_id=""
```

恢复后查询工单存储，得到以下记录。

```json
{
  "id": "4A3JIB4MKKTEA23H756SETGFH6",
  "title": "Phase 6E before-write"
}
```

**实验 2 · 写入后退出**

检查点同样停留在 `tool_executing`，但恢复之前工单存储里已经有了结果。

```text
checkpoint: run="R3P46GHGRN23VO6QD23LDVPYZB" status=running phase=tool_executing task=1 step=1 model_calls=1 model_kind="" tool_call_id="call_V5v7SqptFmGDdJJJqKrSn40x"
  idempotency_key="QHTKF6VKYW3PEFFUCYTX5JYHTE"
ticket demo: abrupt exit after ticket write, before observation
exit status 2
```

```json
{
  "6MTW5YFGOBA6VD4EQGI6J6MK23": {
    "id": "4A3JIB4MKKTEA23H756SETGFH6",
    "title": "Phase 6E before-write"
  },
  "QHTKF6VKYW3PEFFUCYTX5JYHTE": {
    "id": "34LEFEEFCWBQAB22C6MDEUPV3T",
    "title": "Phase 6E after-write"
  }
}
```

用 `-resume R3P46GHGRN23VO6QD23LDVPYZB -ticket-demo -debug` 恢复。

```text
resume: run="R3P46GHGRN23VO6QD23LDVPYZB" task=1 model_calls=1 max_model_calls=8 pending_tools=1
checkpoint: run="R3P46GHGRN23VO6QD23LDVPYZB" status=running phase=tool_executing task=1 step=1 model_calls=1 model_kind="" tool_call_id="call_V5v7SqptFmGDdJJJqKrSn40x"
  idempotency_key="QHTKF6VKYW3PEFFUCYTX5JYHTE"
tool: create_ticket
  observation[call_V5v7SqptFmGDdJJJqKrSn40x]="Created ticket 34LEFEEFCWBQAB22C6MDEUPV3T: Phase 6E after-write"
step 2: model
checkpoint: run="R3P46GHGRN23VO6QD23LDVPYZB" status=completed phase=model_returned task=1 step=2 model_calls=2 model_kind="main" tool_call_id=""
```

恢复后仍然只有 2 张工单，分别来自这两个实验。恢复前后的 SHA-256 完全一致。

```text
5ea66b9c49ad5e8f878786776e97ab28e214c9bd307d63f20749fa6cacaff5e1  .tiny-agent/tickets.json
```

**结论。** 两个中断时机都留下了一次没有返回结果的工具调用。Harness 无需判断第一次分派是否已经完成写入。只要保留原操作的身份，服务端就会补建缺失的工单，或返回已有结果。两次恢复都保留了原运行 ID、任务 ID 和模型调用预算。补齐工具结果后，每次都只多调用了 1 次模型。实验 2 再次分派了工具，持久化的业务结果却没有重复产生。

以上验证的是单写入者顺序执行的模拟环境中，一次逻辑调用的幂等性。它无法保证工具恰好执行一次、断电后数据仍可用、支持并发恢复，或任意外部副作用都可以恢复。

## 归档执行记录（2026-12-18）

作者提供了[10 份实际运行留下的 JSON 文件](examples/part-6/README.md)，包括 4 份已完成的会话文件、5 份已完成运行的检查点，以及存有两张工单的模拟工单文件。发布前逐一审阅，并按原始字节保留。检查确认每次工具调用都能找到对应结果，会话和运行的历史相符（去掉系统提示词后），最终预算、工单 ID 和之前观察到的工单文件 SHA-256 也都吻合。这批文件与原始调试日志互相印证，提供的是最终状态证据，没有新增实际运行实验或 CI 结果。

## 候选版本的最终验证（2026-12-19）

以下是作者在 `part-6-session-state-management` 分支上提供的本地终端记录，日期按新加坡时间计算。8 个包的普通测试和竞态检测测试都命中缓存并通过。

```bash
go fmt ./...
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
git status --short
```

格式化、`go vet` 和列出待格式化文件的 `gofmt` 检查均未输出诊断信息。工作区最初有两个 Go 文件发生了纯格式变更。作者提交后，将改动变基到包含文档和样本记录的提交 `505836f` 上，推送为 `b1908b7`。远端差异确认，只有恢复测试里的对齐调整，以及命令行代码中删除的一个多余空行。上述缓存结果来自作者的本地运行，助手没有在自己的工作区另行执行测试。

### 默认模式的真实模型冒烟测试

作者使用原有的非交互模式，没有另行配置会话、检查点、工单或权限。

```bash
go run ./cmd/tiny-agent -debug \
  "Investigate demo-42 and look up its related metric."
```

实际记录如下。

```text
step 1: model
step 1: tool calls=1
tool: read_incident
  call_id="call_OwJ689AYtzwasVSxpZ8CDkuu" arguments="{\"id\":\"demo-42\"}"
  observation[call_OwJ689AYtzwasVSxpZ8CDkuu]="Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors."
step 2: model
step 2: tool calls=1
tool: read_metric
  call_id="call_VcGqhSvYYL1JTcIeZnKIkOmd" arguments="{\"name\":\"checkout_errors\"}"
  observation[call_VcGqhSvYYL1JTcIeZnKIkOmd]="120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."
step 3: model
step 3: tool calls=0
The investigation of incident **demo-42** reveals that there are failures in checkout requests affecting an unknown number of users. The related metric indicates that there have been **120 failed checkout requests** in the last **5 minutes**. Please note that this request count does not represent unique users.
```

**结果通过。** 默认流程仍然是 3 次模型调用、2 次工具调用，最后正常结束。日志中没有会话或检查点消息，实验没有另行对比运行前后的文件目录。最终回答保留了实际查到的指标，并区分了失败请求次数和受影响的用户人数。未提供模型名称和服务商用量。

作者已经审阅文章和图示。归档的 JSON 文件与早先的恢复实验仍是验证恢复行为的主要证据。这一次是额外的回归冒烟测试。第 6 章没有继续增加功能的计划。后续 CI 和标签核验情况见下文发布记录。

发布前，对包括候选版本文档在内的 52 个变更文件做了有限的模式扫描。没有发现匹配常见 OpenAI API 密钥、GitHub 令牌、AWS 访问密钥或私钥格式的内容。审阅过的 JSON 样本只含模拟数据。修改过的文档中的相对链接都能定位到仓库文件。此次检查未做全面安全审计，也没有审计 Git 历史。

### 发布 v0.6.0

最终的发布准备提交 `63960d6` 通过了 [PR CI 50434343804](https://github.com/yanqian/tiny-agent/actions/runs/50434343804)。[PR #6](https://github.com/yanqian/tiny-agent/pull/6) 于 2026-12-19 合并到 `main`，合并提交通过了 [Main CI 50434454774](https://github.com/yanqian/tiny-agent/actions/runs/50434454774)。作者推送了带注释的 [v0.6.0](https://github.com/yanqian/tiny-agent/tree/v0.6.0) 标签，核对后确认远端标签指向合并提交 `175ac809e7ef9405c2d406935914859b92d0cc8f`。最终发布文档在 `main` 上维护，已发布的标签保持不动。

第 6 章结束，下一阶段计划研究记忆的生命周期。并发恢复、会话版本管理和非幂等外部操作结果不明时的核对与处理，暂缓研究。
