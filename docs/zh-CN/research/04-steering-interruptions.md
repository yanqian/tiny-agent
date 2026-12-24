# 指令引导与中断 · 讨论笔记

[原文](../../research/04-steering-interruptions.md) · [第 4 章](../../../articles/zh-CN/04-steering-interruptions.md) · [动手实验](../../../workshops/zh-CN/04-steering-interruptions.md) · [配套资料](../README.md)

来源：[用户交接记录](../handoff.md)，整理日期：2026-12-01。状态：讨论整理，未完成外部源码验证，未作为已采纳决策。

讨论时，我们按处理消息的时机区分插队指令队列（Steering Queue）和后续任务队列（Follow-up Queue）。前者在当前任务的安全点加入新指令，后者等当前任务结束后再取消息。倾向于让用户通过界面或 API 明确指定消息送到哪里，将内容与投递方式分开。以上是初步思路，还没选定具体的队列实现。

指令引导（Steering）改变用户希望 Agent 做的事，取消（Cancellation）尝试终止正在执行的工作，无法保证撤销已经生效的外部操作。待研究的问题包括安全点、并发控制、退出时的竞态、如何拦截尚未执行的工具调用、如何取消正在进行的操作，以及如何补偿已经产生的副作用。

相关问题见[待研究问题清单](../../questions.md)，外部证据统一登记在 [参考资料](../references.md)。后续实验应记录输入、版本、预期与实际结果，再关联规格、决策和文章。

## 阶段 4A–4B · 初版实现

作者同意采用保守的中断方式。循环到达安全点后，跳过当前这批里尚未开始的全部调用，按调用 ID 分别给出明确标为“已跳过”的工具结果，再按先进先出的顺序追加用户的新指令。负责组织执行的程序（Harness）不解读指令的含义。正在执行的操作可以做完，取消走另一条路径。

每次运行使用一个由互斥锁保护的队列，支持提交（`Submit`）、一次取出所有待处理消息，以及在接受最终答案的同时原子地关闭提交入口。提交成功只说明消息已入队。如果运行失败或预算用尽，消息可能还没来得及处理。工具分发前的最后一次队列检查一过，这次调用就确定要执行。之后才收到的输入只能影响后续调用。这里不提供回滚，也不强制检查权限。

第一版集成只支持完整历史。在扩展第 3 章的消息结构规则和保留策略之前，程序会明确拒绝同时开启上下文预算和插队指令。CLI 还不支持交互输入。后续任务、生命周期管理和错误传递留待后续步骤。已添加确定性测试，尚待本地 Go 检查和 CI 验证。

## 接入上下文管理

作者报告，切换到 `6c44d36` 后，首批 5 个指令引导测试和各包的竞态检测测试全部通过，没有提供 `vet` 诊断信息。之后我们取消了只能使用完整历史的限制。作者同意原样保留所有用户指令，既不概括，也不移出上下文。

`Groups` 校验每批工具调用是否完整，批次之间允许出现用户消息和不含工具调用的助手回复。滑动窗口按原顺序保留所有用户消息，再从末尾连续选取最近的若干批完整工具交互。压缩时，原始历史中位于压缩边界两侧的用户消息都固定保留。我们把指令单独交给摘要模型，实际发给主模型的仍是原始用户消息，以用户消息本身为准。预算不足以容纳必须保留的输入时明确报错。构建上下文时可能调用模型做压缩，所以构建完要再检查一次插队指令队列。

固定保留所有用户消息，固定输入会越来越长。指令冲突处理、指令合并和权限约束暂不在范围内。这个版本尚未调用真实模型服务验证，也还没运行 Go 测试。

## 阶段 4C.2 · 后续任务与任务生命周期

作者报告，在接入上下文管理的版本上，`contextmanager` 的全部测试（包括固定保留、压缩和候选回复被替代）、5 个指令引导测试和各包的竞态检测全部通过。未单独核实本地工作区的确切内容和 `vet` 输出。

作者同意后续任务继承消息历史、系统提示词、工具运行时和压缩状态。每个任务单独计算模型调用预算，整次运行共用一个超时时间。后续任务按入队顺序处理。实现上采用两层循环，并独立设置 `FollowUpQueue`。收到候选最终回答时，同时锁住两个队列作决定。优先处理插队指令，其次取出一个后续任务，两者都没有时原子地关闭两个队列。任务切换后提交的消息作用于新任务。

现有的 `Run` 只返回最后一个答案。此前的答案保留在历史里，但筛选上下文时可能被略去。如果运行失败，程序就停止，不再执行排队中的后续任务。接收消息不代表保证处理。程序不会空等新消息，没有设置队列容量或任务总数上限，也没有中间答案回调或持久化会话。新增的确定性测试覆盖先进先出和预算重置、插队指令优先、共享取消信号、跨任务延续压缩状态。此版本待验证。

## 阶段 4D · 取消和生命周期验证

作者报告，切换到 `beb5d80` 后，4 个后续任务测试和各包竞态检测全部通过。没有独立核实本地工作区和 `vet` 输出。继续通过现有的 Go 上下文传递取消信号，不引入 `CancellationManager`。发出主模型请求前、接受最终回答前都再检查一次取消信号。新增可选的同步回调 `OnTaskComplete`，在释放锁后执行。用实际并发提交消息的协程做测试，并通过 Go 通道协调它们到达指定的执行位置。

测试覆盖模型推理和工具执行期间配合取消的情形，也安排了一个刻意不理会取消信号、照样完成模拟写入的工具。另用本地测试服务器验证 HTTP 客户端取消，在程序正常退出时逐条核对并发提交的消息究竟被接收还是拒绝。任务完成事件的测试覆盖候选回复被替代、顺序执行多个任务，以及后续任务失败。

程序先决定是否完成任务，再触发回调。最后一次回调不能给已经关闭的运行续加任务。调用方应尽快从回调返回，使用不当会阻塞。客户端取消成功或 `Run` 返回已取消，都不能证明外部操作已经撤销。新版本未做 Go 验证，也未调用真实模型服务。

## 阶段 4D 验证和阶段 4E.1 命令行

作者提供了快进到 `af2dba4` 后的本地输出。3 个运行中取消的子测试（含不配合取消的工具）、任务完成顺序与后续失败、退出时并发接收消息、HTTP 适配器取消，以及各包的竞态检测全部通过。日志中 `go fmt` 和 `go vet` 未输出诊断信息。压力测试 `go test -race ./internal/agent -run TestConcurrentAdmissionAtRunExit -count=100` 在 1.294s 内通过。每次调用 50 轮，累计 5,000 轮，没有观察到数据竞争或断言失败。这不能穷尽所有可能的执行顺序。未独立核实本地工作区。

作者同意用 `-interactive` 开启交互，通过明确的命令分发输入，并允许给模拟工具加延迟。CLI 在独立的 goroutine 中读取输入，不判断消息语义，也不写消息历史。读到文件末尾（EOF）不会取消运行，`/cancel` 才会取消共享的上下文。每个确认过的任务答案都通过回调打印一次。默认模式不变。人为延迟发生在模拟处理函数执行前，可响应取消信号，只是为观察留出时间，不能当成工具的实际延迟。读取标准输入的协程可能一直阻塞到进程退出，这个取舍仅适用于一次只跑一个 Run 的 CLI。已添加命令分发和取消测试，新版测试和真实 API 实验待完成。

## 阶段 4E · 真实交互记录

作者提供了交互式 CLI 版本的三次运行记录，都使用完整历史（未设置 `-context-budget` 或 `-compact`）、`-tool-delay 10s`、`-debug` 和模拟数据。未记录确切的本地 SHA、模型快照、用量或时间戳。三次分别演示不同功能，不构成受控对照，也没有测量延迟。人为延迟发生在实际调用模拟工具处理函数之前。提交 [4b2f268 的 PR CI](https://github.com/yanqian/tiny-agent/actions/runs/47262397130) 已通过，尚未提供最新的本地 CLI 竞态检测输出。

### 插队指令

用户提示词为 `Read incident demo-42 and metric checkout_errors using both tools in one batch. Report the findings.`

第 1 步返回两个工具调用。程序先分发了 `read_incident demo-42`。在它延迟等待时，用户输入 `/steer Do not read the metric. Report only the incident information.`，消息成功入队。故障工具返回 `Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors.` 程序明确跳过了 `read_metric`，插队指令生效。

第 2 步只有一个调用，又是 `read_incident demo-42`，结果相同。第 3 步没有工具调用，最终回答原文为 `The incident "demo-42" reports that checkout requests are failing for some users. The affected user count is unknown, and the related metric for this incident is "checkout_errors."`

模型调用 3 次，工具执行完成 2 次（同一条故障读了两遍），明确跳过 1 次，确认最终回答 1 份。用户不想查的指标没有被分发执行，回答保留了正确的故障影响描述和受影响人数未知这一点。模拟数据没变，重复读取故障记录实属多余。此次使用完整历史，重复读取无法归因于上下文裁剪或压缩。可能是模型重新规划，也可能是跳过工具后，模型不确定先前哪些结果还能用。内部原因尚未证实。这延续了第 3 章的问题，事实还在，模型能否接着往下做？不宜自动去重，因为读取有时确实要刷新数据，而且某次工具执行过和任务已经完成是两回事。

### 取消

沿用上面的初始提示词。第 1 步返回两个调用，`read_incident` 已分发，进入人为延迟。用户输入 `/cancel`，输出为 `cancellation requested; context canceled; exit status 1`。之后没有工具结果、第二次分发或最终回答。共调用模型 1 次、尝试分发工具 1 次，得到 0 条已执行完的工具结果，也没有专门生成“已跳过”的结果。这次验证了人为延迟能配合取消。实际延迟未知，也无法据此确定远端操作或模型推理是否被取消。

### 后续任务

用户提示词为 `Investigate demo-42. Report the impact and unknowns. Look up its related metric.`

第 1 步调用 `read_incident demo-42`。在延迟期间，用户输入 `/follow Summarize the findings in Chinese.`，队列接收了消息，故障工具照常返回原结果。第 2 步调用 `read_metric checkout_errors`，返回 `120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count.` 第 3 步没有工具调用，模型用英文回答了三项发现。

随后程序输出 `follow-up: starting next task`。新任务的第 1 步没有工具调用。中文回答保留了同样的影响描述、受影响人数未知、5 分钟内有 120 次请求失败，并明确指出这并非去重用户数。两份确认过的答案都打印了出来。共调用模型 4 次（3 + 1），工具执行完成 2 次（2 + 0），完成 2 个任务。记录里没有重复调用工具，结果符合复用消息历史的预期。

| 实验 | 模型调用次数 | 工具执行完成次数 | 明确跳过的次数 | 完成任务数 |
| --- | ---: | ---: | ---: | ---: |
| 插队指令 | 3 | 2 | 1 | 1 |
| 取消 | 1 | 0 | 0 | 0 |
| 后续任务 | 4 | 2 | 0 | 2 |

作者同意停止扩展功能，开始撰写文章。待研究的问题包括完整历史下仍有多余的读取、运行状态持久化、指令不断累积、不配合取消的外部操作，以及如何强制执行权限策略。此时不计划为本章增加优化或实验。

## 指令引导与摘要压缩同时开启

应作者要求追加两次实验。两次的初始任务和插队指令相同，模型为 `gpt-4o-mini-2024-07-18`，未提供确切的本地提交。命令行参数为 `-interactive -context-budget 450 -compact -tool-delay 10s -trace-usage -trace-estimate -timeout 180s -debug`，第二次把 450 改成 355。两次都先后调用了 `read_incident` 和 `read_metric`，在第一个工具延迟期间把插队指令排入队列，工具返回后应用。辅助调用本身执行期间没有新指令到达，这种时序还要单独验证。

初始任务为 `Investigate demo-42. Read the incident and then its related metric in separate tool calls. Report all findings.`

插队指令为 `Continue the investigation, but report the final findings in Chinese. Clearly distinguish failed requests from affected users.`

### 各次模型调用的记录

| 预算 | 第几次调用 | 历史消息数 | 选中或发出的消息数 | JSON 估算 | 逐字段估算 | 跳过 ID 的估算 | 实际输入 | 输出 | 缓存 |
| ---: | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 450 | 主调用 1 | 2 | 2 | 277 | 255 | 255 | 227 | 17 | 0 |
| 450 | 主调用 2 | 5 | 5 | 414 | 363 | 323 | 298 | 15 | 0 |
| 450 | 主调用 3 | 7 | 7 | 518 | 441 | 367 | 344 | 86 | 0 |
| 355 | 主调用 1 | 2 | 2 | 277 | 255 | 255 | 227 | 17 | 0 |
| 355 | 主调用 2 | 5 | 5 | 412 | 361 | 323 | 298 | 15 | 0 |
| 355 | 辅助调用 | — | 2 | — | — | — | 254 | 15 | 0 |
| 355 | 主调用 3 | 7 | 6 | 443 | 389 | 347 | 321 | 84 | 0 |

预算为 450 时，已开启压缩但没有触发。最终回答提到部分用户的结账请求失败、受影响的用户数未知、5 分钟内有 120 次请求失败（不是去重用户数），没有明确写出指标名 `checkout_errors`。

预算为 355 时，主循环第 3 步推理前执行了一次辅助调用，记录为 `compacted_through=5`、`compacted_messages=2`。摘要原文为 “Checkout requests are failing; affected user count unknown. Metric: checkout_errors.” 中文最终回答提到 5 分钟内 120 次请求失败，说明这不是去重用户数、受影响人数未知，但漏掉了结账故障的具体影响和指标名。两次运行各完成 2 次工具调用，都没有重复调用。

### 还原上下文

以下根据记录和 `compact.go` 还原，并未抓取实际发往模型服务商的请求。原始历史依次为［系统消息、用户最初的请求、助手请求读故障、故障结果、用户插队指令、助手请求查指标、指标结果］。`Through=5` 表示原始历史中的结束位置（不包含该位置），不能理解为删了 5 条消息。

筛选后的上下文依次为［系统消息、用户最初的请求、用户插队指令、带 `Earlier observations (summary):` 前缀的助手摘要、助手请求查指标、指标结果］。只有两条故障相关消息被移出，用户消息原样保留。选中的 6 条消息里有 1 条是新生成的摘要。日志中输入估算为 347，离上限还有 8 个 token。这只是估计值，无法保证服务商的计数也在上限内。辅助调用不受主请求输入预算约束，但和主调用共用任务的模型调用次数预算。

| 指标 | 450 | 355 |
| --- | ---: | ---: |
| 主模型调用次数 | 3 | 3 |
| 辅助调用次数 | 0 | 1 |
| 工具执行完成次数 | 2 | 2 |
| 主调用输入 token 数 | 869 | 846 |
| 辅助调用输入 token 数 | 0 | 254 |
| 输入 token 总数 | 869 | 1100 |
| 输出 token 总数 | 118 | 131 |
| token 总数 | 987 | 1231 |

对比两次记录，最后一次主请求的估算输入少了 20 个 token（5.4%），实际输入少了 23 个，总用量却增加了 244 个 token（24.7%）。355 是看到 450 那次记录后才选的阈值。两次运行只用于探索，不能做统计比较，也没测实际账单。355 那次没有记录第 3 次主请求压缩前的估算值。因此用来对照的 367 来自预算为 450 的记录，两个数并非在 355 的同一次运行里分别于压缩前后测得。

### 怎样解读这些结果

两次插队指令都生效了，这也符合代码中明确保留用户消息的规则和之前确定性测试的结果。摘要丢掉了 “for some users” 这层限定。压缩后的最终回答还漏掉了故障对结账的具体影响和指标名。指标名在摘要和指标调用里都还在，没触发压缩时，回答同样省略了指标名，无法单凭这一点归因于压缩。保留指令、保留事实和最终答得完整与否要分开看。我们无法据此断言模型内部是怎样推理的。作者同意把结果存档，暂不修改压缩器。辅助调用过程中收到新输入的确定性测试仍待补充，但不妨碍本次文档更新。


## 压缩过程中收到插队指令

这次真实实验由作者于 2026-12-04 提供。模型为 `gpt-4o-mini-2024-07-18`，未提供确切的本地提交。与前两次不同，用户在辅助模型调用开始之后、结果写入日志之前提交了插队指令。初始提示词沿用第 3 章的故障排查原题，没有用对比 450 和 355 时较长的提示词。本次单独演示这种时序及其失败路径，不计入预算对照。

### 复现方法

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

当日志出现 `step 3: compaction model call=3` 后，提交 `/steer Report the findings in Chinese.`。

### 作者提供的执行记录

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

| 实际调用 | 输入 token 数 | 输出 token 数 | 缓存 |
| --- | ---: | ---: | ---: |
| 主调用 1 | 223 | 17 | 0 |
| 主调用 2 | 270 | 15 | 0 |
| 辅助压缩调用 | 230 | 18 | 0 |
| 合计 | 723 | 50 | 0 |

实际调用模型 3 次（主调用 2 次，辅助调用 1 次），总计 773 个 token，执行完 2 次工具调用，任务未完成。程序算出了第 3 步主请求的估算值 322，但没有发出这个请求。没有观察到服务商返回第 3 次主调用或第 4 步的用量。

### 还原失败路径

以下根据执行记录和实现还原压缩后的上下文，没有抓取实际 HTTP 请求。辅助调用成功返回时，`Through=4`。原始历史包含系统消息、用户最初的请求、故障调用及结果、指标调用及结果。选出的上下文包含系统消息、用户最初的请求、摘要、指标调用及结果。跳过 ID 后估算是 322，距离 325 的上限只剩 3 个 token。这次摘要保留了故障影响、受影响人数未知和指标名。

插队指令入队前，辅助调用的请求已经构建好了。`Agent.Run` 保存成功生成的 `CompactionState`，随后在递增 `modelCalls` 并调用主推理 `Generate` 之前，再次检查 `Steering`。程序取走排队的所有指令，把新的用户消息追加到原始历史，再通过 `continue` 进入第 4 步。重新选取上下文时，新指令必须保留。程序用之前的摘要重新检查预算，发现已有摘要和最新的完整交互组一起放不下了。

具体报错的位置是 `BuildCompact` 中的 `latest <= state.Through` 分支。此时，不带摘要的最小候选请求已经通过预算检查。`latest` 和 `Through` 都是 4，已经没有更早的、尚未处理的工具交互组可供压缩。设计上，程序不会再缩短或丢掉已有摘要，不会去掉最新交互，也不会丢掉用户指令。日志没有记录重建后的确切估算值，也没有记录新指令单独多用了多少 token。从这条分支只能推断当前候选请求超过 325，最小候选请求仍能放下。

### 评估与待研究问题

Harness 达到了预期目标。在辅助推理期间接收输入，在下一次发出主请求之前处理它，重新构建上下文，避免发送过时的请求，同时遵守估算输入预算。用户任务没有完成，程序未输出最终回答，所以也没有实际回答可以证明模型遵守了用中文输出的要求。辅助调用没有被中断或重启。

刚压缩完时满足预算的请求，遇到必须保留的新输入后就可能超限。这是输入变化导致的预算冲突，和前面 355 那次实验中的语义丢失不同。以后可以考虑为新指令预留空间，允许显式地再次压缩已有摘要，只按调用方策略调整预算，或把预算错误交给调用方决定怎样恢复。这些方案各有取舍，还没有采用。继续做有损压缩可能会丢失事实。本次没有增加自动扩充预算或恢复的机制。

日志也暴露了一个问题。现有的 `step-N: model` 记录出现在估算和最后一次插队指令检查之前。它只能说明程序正在准备调用。本次 `step 3: model` 容易让人误以为请求已经发出。要结合服务商用量和实际代码路径才能确认调用次数。可以考虑以后把分发日志移到 `Generate` 调用的前一刻，或分别记录准备和发出请求。本次存档没有改日志。

对于预算不足的失败路径，此前待验证的“辅助调用中收到新输入”现在已有真实实验记录。还没有为这个时序编写确定性测试，应分别验证重建后放得下和超出预算两种情况。不能据此认为所有时序或成功复用的路径都得到了验证。作者要求先存档，不再扩展实现。

## 最终回归与发布准备

作者已确认文章和配图。默认 CLI 冒烟测试调用模型 3 次，依次执行 `read_incident demo-42` 和 `read_metric checkout_errors`，没有重复调用。最终回答准确说明部分用户结账请求失败，受影响人数未知，5 分钟内有 120 次请求失败（不是去重用户数）。没有提供模型快照、确切的 SHA 或用量。这是回归检查，未计作第 7 次交互实验。

作者提供的 `git pull --ff-only` 输出显示已是最新，`go test -race ./...` 显示全部 5 个包均使用缓存结果通过，`git status --short` 输出为空。提交 `44dcd65` 通过了 [PR CI 47298457360](https://github.com/yanqian/tiny-agent/actions/runs/47298457360)。我们对该提交改动的 30 个文件做了有限的模式扫描，没有发现能识别出的 OpenAI 风格密钥、GitHub token、AWS 密钥 ID 或私钥头。提交历史和其他类型的机密信息没有单独审计。候选发布版本验证完成。

## 发布

2026-12-04，PR #4 合并到 `main`，提交为 `736bb06fd2818a6281038491b565c097ebe673ed`。作者创建了 `v0.4.0` 标签，远端指向的提交已核实。[最终 PR CI](https://github.com/yanqian/tiny-agent/actions/runs/47301868544) 和 [main CI](https://github.com/yanqian/tiny-agent/actions/runs/47302116258) 均通过。早期标签保持不变。第 4 章到此结束，未解决的问题继续留在研究清单中。
