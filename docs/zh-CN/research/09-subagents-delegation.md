# 第 9 章 · 子 Agent 与任务委派

[原文](../../research/09-subagents-delegation.md) · [第 9 章](../../../articles/zh-CN/09-subagents-delegation.md) · [动手实验](../../../workshops/zh-CN/09-subagents-delegation.md) · [配套资料](../README.md)

## 问题

一个 Agent 循环就能协调多个工具。把子任务交给子 Agent，有了独立的消息历史和执行状态。要不要并发执行是另一个问题。委派本身未必能减少调用次数、缩短延迟或降低出错概率。

## 已确认的初始设计（2026-12-22）

作者选择由模型通过一个普通工具发起同步委派。我们不预设专家角色，也不增加 Agent 管理器。父 Agent 用自然语言写一段完整、独立的任务说明，附上必要的背景信息，不截取父 Agent 的历史消息。复用现有的 `RunWithState` 启动一次新的子运行，结束后只把最终答案作为工具返回结果交给父 Agent。子 Agent 只能使用已注册的只读故障查询和指标查询工具，并受当前权限约束。它不能递归委派，不使用子会话或检查点，不注入记忆或技能，也不继承审批授权和交互队列。子 Agent 使用父任务的预算，按实际调用次数结算，失败和压缩上下文的调用也计入，同时为父 Agent 预留一次模型调用。取消信号通过同一个 context 传播，子任务的一般错误作为工具返回结果交回。并行执行和恢复待处理的委派留待后续研究。

## 真实模型实验计划

显式传入 `-delegate`。只有打开此开关，demo 策略才允许委派。其他策略的权限不变。用空的消息历史和模拟数据执行下面的命令。

```bash
go run ./cmd/tiny-agent -delegate -tool-calls single -steps 8 -debug \
  "Delegate the investigation of demo-42 to a subagent. Use its findings to produce the final incident report."
```

一种可能的路径是父模型 → delegate_task → 子模型 → read_incident → 子模型 → read_metric → 子 Agent 最终回答 → 父 Agent 最终回答。查看嵌套调试输出的 `subagent:` 前缀，以及 `delegate: start` 和 `delegate: finish` 的计数器。总预算为 8 次，假设子 Agent 调用模型 3 次，父 Agent 自己调用 2 次，完成后还剩 3 次。父 Agent 的历史中记录委派调用和最后收到的工具结果，不记录嵌套调用里的每一次交互。之前的普通调查用了 3 次模型调用，有 6 条非系统消息。按预想的委派路径，总调用次数为 5，父 Agent 的非系统消息为 4 条。模型实际行为可能不同。一次实验不能证明性能或判断能力有提升。功能演示做 1 次付费实验即可，不能为了凑出理想路径反复重跑。

## 确定性验证计划

用按脚本返回结果的模型检查子 Agent 是否从空历史开始、能否关闭委派、是否筛选工具并禁止递归、是否遵守当前策略、发生失败时能否按实际用量结算预算。同时验证任务参数的严格校验、取消、父检查点中的预算记录，以及拒绝恢复待处理的委派。执行以下检查。

```bash
go fmt ./...
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
```

实现和测试均已准备好。工作区里名为 `go` 的程序无法执行 fmt、test、vet 等命令，`gofmt` 也不可用。实现阶段的 Go 检查、CI 和真实实验都待验证，作者随后实际运行得到的证据见下文。实现所用的工作区未发起付费模型调用。

## 真实模型实验结果（2026-12-22）

作者在 `part-9-subagents-delegation` 上执行了计划中的命令，并提供终端记录。模型只调用了 1 次 `delegate_task`，给出了可单独理解的任务说明，原文是 "Investigate the incident with ID demo-42, collecting details such as impact, affected user count, and any related metrics."

```text
Parent step 1: delegate_task
delegate: start parent_model_calls=1 child_max_model_calls=4
  Child step 1: read_incident("demo-42")
  Child: affected users unknown; related metric checkout_errors
  Child step 2: read_metric("checkout_errors")
  Child: 120 failed requests in 5 minutes; not unique users
  Child step 3: final answer
delegate: finish status=completed child_model_calls=3 parent_model_calls=4 remaining=4
Parent step 2: read_metric("Checkout errors")
  METRIC_NOT_FOUND
Parent step 3: final answer
```

子 Agent 说明了故障的影响、受影响用户人数未知、5 分钟内有 120 次结账请求失败，以及请求次数和去重用户数的区别。它把准确的指标标识符 `checkout_errors` 改写成了比较易读的 "Checkout errors"。父 Agent 拿着改写后的名称又查了一次，收到结构化错误 `METRIC_NOT_FOUND`。最后它仍然根据子 Agent 的调查结果给出了正确报告。

| 指标 | 之前的单 Agent 实验 | 预想的委派路径 | 实际委派结果 |
| --- | ---: | ---: | ---: |
| 父 Agent 模型调用次数 | 3 | 2 | 3 |
| 子 Agent 模型调用次数 | 0 | 3 | 3 |
| 模型调用总数 | 3 | 5 | 6 |
| 父 Agent 非系统消息数 | 6 | 4 | 6（根据执行记录推算） |
| 预算为 8 次时的剩余额度 | 5 | 3 | 2（根据执行记录推算） |

结算日志直接表明，子 Agent 用掉了父任务的 3 次额度。子 Agent 返回时，父任务共计已用 4 次，还剩 4 次。执行记录中还能看到之后的 2 次父模型调用。此次实验没有保存会话或检查点文件，历史消息数是根据实际消息顺序推算的，没法直接从文件核实。隔离和预算持久化另有脚本化测试覆盖。

委派、子任务执行、预算结算和结果处理都能工作。问题在于，子 Agent 用自然语言交接结果时丢失了精确的标识符，父 Agent 多做了一次查询，还查失败了。现有证据无法确定父 Agent 为什么要再查一次，也无法证明委派能提高推理质量、减少 token 消耗或缩短延迟。保留这次偏差，不为凑出预想路径再做付费实验。

实验后，作者确认 `go fmt ./...`、`go test ./...`、`go test -race ./...` 和 `go vet ./...` 均在本地通过。这里记录的是作者反馈的结果。尚未收到完整的检查记录、本地格式化差异、独立 Go 验证或 PR 的 CI 结果。实现所用的工作区未发起付费调用。

下一步要研究的是，对于相互独立的任务，限制并发规模后再委派是否值得。当时尚未批准并行实现或额外的付费实验。

## 9A 后续改进 · 把原始证据交给父 Agent（2026-12-22）

作者复查了真实的执行记录，将最初的实验判为部分通过。子 Agent 完成了调查，预算也结算正确，但父 Agent 重复查询，还用了不准确的标识符，不能算端到端委派完全成功。

我们讨论过两种做法。一种只改工具说明，另一种给自然语言回答附上原始证据。作者选择了后者，同时在工具说明里简要写清用法。子 Agent 运行成功后，负责控制执行的程序（Harness）组装一条 JSON 格式的工具返回结果。其中 `answer` 是子 Agent 的最终回答，`evidence` 保留了它实际使用的工具名、原始参数字符串及对应的工具返回结果，包括失败的调用。复用已有的交互组校验逻辑，在每一批内按调用 ID 配对。即便请求格式有误，也保留原始参数文本。不转发系统消息、用户消息、助手的中间文本或完整的子 Agent 历史。整个过程不增加模型调用，证据也不由模型生成，权限、子任务预算和重放规则保持不变。

工具描述现在提醒模型优先使用已有的成功查询结果，保留精确的标识符，只有信息缺失或互相冲突时才重新查询。这段话只引导模型，程序不强制执行。证据来自工具输出，没有经过独立验证，也不能授予权限。带上证据后，返回结果可能比单独一份回答更长，仍要经过原有的上下文预算检查，也可能保存在父 Agent 的会话或检查点里。

更新后的测试覆盖以下情形。子 Agent 用自然语言改写了答案，程序仍取出准确的证据。失败的工具结果、不同批次重用的关联 ID、格式有误的原始参数、没有工具证据的情况也能正确处理。子 Agent 的中间回答不会转发给父 Agent。实现所用的工作区再次尝试了 go fmt、测试、竞态检测和 vet，但其中的 Go 程序并非编译器，gofmt 也不可用。改动后的代码检查和针对这次问题的真实复测仍待完成。

本地 Go 检查结束后，把**原来的命令原样**再跑一次。验收时检查子 Agent 是否按要求查询了故障和指标，父 Agent 是否拿到了准确的 `checkout_errors` 和原始工具结果，能否在证据充分时直接完成报告，省掉重复查询。预算结算也要和实际调用次数一致。总计 5 次调用只是一种预期路径。不能为了得到这个结果，就随意禁止父 Agent 调用只读工具或改动用户的提示词。

后面的并行委派，作者倾向于使用显式的批量工具 `delegate_tasks(tasks)`。先复测同步委派的结果交接方式，再着手实现并行版本。

### 真实复测通过（2026-12-22）

引入结构化返回结果后，作者在开发分支的 `fff8d28` 提交上重新执行了同一条命令。调试记录显示，父 Agent 调用了 1 次 `delegate_task`，随后子 Agent 调用 `read_incident("demo-42")` 和 `read_metric("checkout_errors")`，再给出最终回答。返回的 JSON 同时包含两次工具调用的原始参数字符串和两份工具返回结果。父 Agent 在下一次模型调用时直接完成了任务，没有再调用工具。报告保留了精确的指标名，说明 5 分钟内有 120 次请求失败，受影响的用户人数未知。

| 指标 | 原始执行记录 | 复测 |
| --- | ---: | ---: |
| 父 Agent 模型调用次数 | 3 | 2 |
| 子 Agent 模型调用次数 | 3 | 3 |
| 模型调用总数 | 6 | 5 |
| 父 Agent 重复查询次数 | 1 | 0 |
| 剩余模型调用次数（总预算 8 次） | 2 | 3 |

子 Agent 返回时，日志直接给出 `child_model_calls=3 parent_model_calls=4 remaining=4`。再算上父 Agent 最后一次模型调用，可以推算出一共用了 5 次，剩下 3 次。复测达到了这个案例的验收标准。不过这一次，子 Agent 的自然语言回答也恰好保留了准确的标识符。单凭这份执行记录，很难分清是结构化证据、修改过的工具说明，还是模型本身的波动起了作用。不能据此断定调用次数、成本或延迟普遍会下降。

最初部分通过的记录继续保留。当时尚未收到修订版的格式化、测试、竞态检测、vet 记录或 CI 结果，这些检查仍待确认。接下来讨论有并发上限的批量委派，普通工具不自动并发执行。

## 9B · 限制并发规模的批量委派（2026-12-22）

作者选择显式提供 `delegate_tasks(tasks)`，保留普通工具调用原来的调度方式。每批可以有 2 到 4 个相互独立、信息完整的任务。demo 策略下，现有的 `-delegate` 参数同时启用单次和批量委派。限制更严的策略不会因此获得新授权。复用单次委派构建子 Agent、提取答案和证据的逻辑。每个子 Agent 都有自己的消息历史、RunState、工具运行时、授权和上下文压缩状态，能用的仍是原来那组只读工具。不能递归委派，也不继承父 Agent 的执行状态。

有 N 个任务时，先为父 Agent 预留 1 次模型调用，再用整数除法给每个子 Agent 分配 `min(4, (MaxModelCalls - ModelCalls - 1) / N)` 次调用。分配结果小于等于 0 就在执行前拒绝整批任务。整除后的余数和子任务没用完的额度，批次结束后仍可使用。每个任务启动一个 goroutine，把结果写到数组中自己的位置。用 WaitGroup 等全部子任务结束，再把实际模型调用次数计入父任务，包括失败和压缩上下文的调用。执行期间不并发访问父 Agent 状态，也不动态调配预算。结果按输入顺序返回，先结束的任务不一定排在前面。成功项包含 `task`、`model_calls` 和 `result`（已有的 `answer` 与 `evidence`），失败项包含 `task`、`model_calls` 和 `error`。失败的子任务不返回尚未收集完整的证据。一般的子任务失败不会触发自动重试，也不会取消其他子任务。父任务的取消信号和截止时间会传给所有子任务。父 Agent 等它们退出，结算全部用量，再按原来的流程终止。整批任务在父 Agent 看来只有一条普通工具返回结果，检查点也按一次工具调用处理。该调用不能安全重放。

CLI 中不可变的权限策略、示例只读工具的处理函数和 HTTP 模型实现都能并发使用。共享分词器的编解码调用和每批任务的跟踪回调要串行执行。自定义的模型实现、注册的只读工具处理函数和上下文估算器必须支持并发使用。这次没有增加通用并行工具运行时、后台任务、调度器、常驻 Agent 或新依赖。

确定性测试用 channel 同步两个子任务，只有第二个子任务完成后，第一个才能返回首次响应，从而验证执行时间确实有重叠。其他测试检查结果是否按输入顺序排列并保留准确证据、预算不足时是否拒绝执行、子任务耗尽预算或模型服务出错时能否保留其他成功结果。也覆盖各自计数和检查点结算、关闭或拒绝委派、严格参数校验、取消，以及拒绝恢复执行中的批次。实现所用的工作区试过 go fmt、go test、go test -race、go vet 和 gofmt -l，但其中的 go 并非编译器，gofmt 也不可用。这里尚未成功运行这些测试，没有发起付费模型调用。

### 可选的一次批量委派实验

```bash
go run ./cmd/tiny-agent -delegate -tool-calls single -steps 8 -debug \
  "Use delegate_tasks exactly once for two independent tasks: (1) Read incident demo-42 using read_incident and summarize only the incident record. (2) Read checkout_errors using read_metric and explain what it measures. Combine their findings into one report without repeating successful lookups."
```

按预想路径，父 Agent 先调用模型 1 次，两个子 Agent 各调用 2 次（一次发起各自的读取，一次给出最终回答），父 Agent 最后调用 1 次。总计 6 次，还剩 2 次。批次开始时，每个子任务分到 3 次。批次结算后、父模型最后一次调用前，预计共计用掉 5 次，还剩 3 次。检查日志是否区分了子任务编号、两条原始证据是否都在、最终报告是否明确受影响用户人数未知，以及父 Agent 有没有多查一次。提示词直接给出指标名，两个任务无需相互等待。交错的日志能展示并发过程，不能证明延迟有所改善。两个任务是否重叠，另有同步测试做确定性验证。功能演示只需一次真实运行，无须再花钱做耗时对照。

### 批量委派的真实实验结果（2026-12-22）

作者在实现后的开发分支提交 `fb96172` 上做了计划中的双任务实验，并提供调试记录。父 Agent 只调用了 1 次 `delegate_tasks`，传入要求的两个独立任务。以下节选省略了关联 ID、原始参数和工具返回结果。

```text
delegate batch: start children=2 parent_model_calls=1 child_max_model_calls=3
subagent[2]: start
subagent[1]: start
subagent[2]: step 1: model
subagent[1]: step 1: model
subagent[1]: step 1: tool calls=1
subagent[1]: tool: read_incident
subagent[1]: step 2: model
subagent[2]: step 1: tool calls=1
subagent[2]: tool: read_metric
subagent[2]: step 2: model
subagent[1]: step 2: tool calls=0
subagent[2]: step 2: tool calls=0
delegate batch: finish parent_model_calls=5 remaining=3
step 2: model
step 2: tool calls=0
```

两个子 Agent 都以完成状态退出，各调用模型 2 次。执行记录表明两者有一段时间同时在工作。第二个子任务先启动，在它完成之前，第一个子任务也已启动。整批返回一条 JSON 数组形式的工具结果，顺序与输入一致，每项都有 `task`、`model_calls=2` 和包含 `answer`、`evidence` 的结果。第一项的证据是 `read_incident` 和精确参数 `{"id":"demo-42"}`，第二项是 `read_metric` 和精确参数 `{"name":"checkout_errors"}`。两次调用的原始返回结果都在。父 Agent 在下一次模型调用时直接作答，没再用工具。最终报告明确指出，5 分钟内有 120 次请求失败，受影响的用户人数未知。

| 指标 | 预期 | 实测 |
| --- | ---: | ---: |
| 父 Agent 自己调用模型 | 2 | 2 |
| 子 Agent 1 调用模型 | 2 | 2 |
| 子 Agent 2 调用模型 | 2 | 2 |
| 计入预算的模型调用总数 | 6 | 6 |
| 剩余额度（总预算 8 次） | 2 | 2 |
| 父 Agent 重复查询次数 | 0 | 0 |

父模型最后一次调用前，批次结算日志直接报告已用 5 次、剩余 3 次。总计已用 6 次、剩余 2 次是结合这行日志和最后一次模型调用推算出来的。日志没有单独打印最终计数器。这个功能实验通过了，验证了这两个独立任务执行时间有重叠、可以静态分配预算、按实际用量结算并汇总证据。它不能证明延迟或成本更低，也无法证明一般意义上的可靠性。这次真实运行没有出现部分子任务失败的情况。针对失败、权限和取消已经准备好确定性测试。仅凭这份终端记录，还不能确认修订版的 Go 格式、测试、竞态检测、vet 或 CI 结果。这次功能演示无需继续做付费实验。

### 作者本地验证

真实批量实验后，作者确认要求的本地 Go 检查（go test、go test -race、go vet）均已通过。这是作者对最新委派实现的验证，当时没有提供逐条命令的输出、格式检查清单或 PR 的 CI 结果。工作区没有独立重跑 Go 检查或发起付费 API 调用。两种委派模式和改进后的证据交接方式，在记录的案例中都得到了真实运行验证。保留第一次部分通过的结果。动态预算调度、异步或递归委派、长期运行的子 Agent 和性能对照暂缓。文章和动手实验已放在开发分支待审阅，发布和 CI 仍待完成。

## 发布与验证（2026-12-23）

- 文章审阅后，[PR #9](https://github.com/yanqian/tiny-agent/pull/9) 合并到 main，合并提交为 `3f08061e426836ebd5ea62665e92516bc9f0bde7`。
- [PR 的 CI](https://github.com/yanqian/tiny-agent/actions/runs/51270107759) 和 [main 分支的 CI](https://github.com/yanqian/tiny-agent/actions/runs/51270313255) 均通过格式检查、Go 测试和 vet。竞态检测由作者在本地执行并确认通过，没有纳入 CI。
- 作者创建并推送了带注释的 [v0.9.0 标签](https://github.com/yanqian/tiny-agent/tree/v0.9.0)。2026-12-23 已确认标签指向合并提交。发布后的文档改动留在 main 上，标签位置不变。
- 无需再做付费模型实验。第一次父 Agent 查询失败的记录、成功的证据交接复测和批量委派实验都保留下来。动态调度、异步或递归委派、自动重试和性能对照仍超出本阶段范围。
