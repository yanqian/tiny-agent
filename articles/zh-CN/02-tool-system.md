# 从零设计 Tiny Agent · 第 2 章：工具系统

[English](../02-tool-system.md) · [中文目录](README.md) · [配套资料](../../docs/zh-CN/README.md) · [本章代码 v0.2.0](https://github.com/yanqian/tiny-agent/tree/v0.2.0)

在[上一章](01-agent-loop.md)里，我们写出了一个最小的 Agent 循环。模型提出要调用哪个工具，负责组织执行的程序（Harness）就去调用它，再把结果交回模型。模型看到结果，再决定下一步。

可在调查一次故障时，模型把故障 ID 当成了指标名。工具按收到的参数去查，没查到用户想要的指标。整个循环都跑通了，调查却没做完。

这一章，我们换个角度看这个问题。工具怎么设计，模型才更容易用对？

## 1. 把工具当作 API 来设计

后端工程师接入一个 API 时，通常会先翻文档。这个接口能做什么？什么时候该调？请求怎么写？返回结果怎么看？

大语言模型（LLM）使用工具时，也需要这些信息。

![开发者阅读 API 文档来编写调用代码，模型阅读工具定义来生成调用请求](assets/02-api-consumers.svg)

**工具就是给大语言模型用的 API。**

两者有个区别。开发者读完文档，知道第二个接口的参数要从第一个接口的返回值里取，写代码时就能把这层依赖安排好。Agent 往往得等程序跑起来，读到前一次调用的结果，才能确定接下来该怎么调。

因此，设计工具系统得同时照顾两边。模型需要知道该调用什么，Harness 需要知道怎么把请求执行好。

Tiny Agent 里的工具已经分成了两部分。

```go
type Handler func(context.Context, string) (string, error)

type Entry struct {
    Definition llm.Tool
    Execute    Handler
}
```

`Definition` 是给模型看的工具定义，`Execute` 指向实际执行操作的处理函数（Handler）。沿用这个简单的划分就够了，暂时用不着引入框架。

## 2. 工具契约：让模型知道 API 怎么用

以查询指标为例，一份实用的工具契约要讲清楚四件事。

| 模型需要知道什么 | 查询指标的例子 |
| --- | --- |
| 能做什么？ | 查询一个指标 |
| 什么时候能查？ | 已经拿到准确的指标名时 |
| 参数怎么传？ | 用字符串传入指标名 |
| 能查到什么？ | 失败请求数、统计时间范围，以及解读数据时要注意的限制 |

JSON Schema 描述请求的结构。工具说明则告诉模型每个参数代表什么、在什么情况下适合用这个工具。两者都写清楚了，程序执行时仍得校验参数。

### 问题出在哪儿？

示例里有两个只读工具。

- `read_incident(id)` 返回故障记录，其中包含关联指标的名称。
- `read_metric(name)` 根据指标名查询数据。

用户希望调查 `demo-42`，说明影响范围和仍待确认的信息，再查一下关联指标。原始请求是这样写的。

> Investigate demo-42. Report the impact and unknowns. Look up its related metric.

用户给出的 `demo-42` 是故障 ID。只有读过故障记录，才知道关联指标叫 `checkout_errors`。

再看我们最初给 `read_metric` 写的说明，只有短短一句。

```text
Read a synthetic metric by name.
```

“按名称读取一个模拟指标。”这句话没说名称从哪儿来。模型有时会在同一条回复里生成两个调用，参数都填 `demo-42`。即使我们按顺序执行这两个工具也没用。第一个结果还没回来，第二个调用的参数就已经定了。

![原说明下模型提前填写了指标名，补充说明后模型先读故障记录，再用返回的名称查询指标](assets/02-contract-comparison.svg)

### 把依赖关系写进工具说明

我们把两个工具的说明都补充了一下。下面摘录了新版 `read_metric` 的一段。

```text
Retrieve a synthetic metric by its exact metric name.
For an incident investigation, first obtain the related
metric name from the incident record and use it only
after receiving that result.
The name is a metric name, not an incident ID.
```

这里写清了指标名的来源，也说清了什么时候才能用它。调查故障时，要先等故障记录返回，再从中取出准确的指标名。拿故障 ID 去查指标是查不到的。

我们也在 `read_incident` 的说明里写明，它会返回关联指标名。两版工具的参数结构、处理函数和模拟数据完全相同。

用户请求和执行逻辑都保持不变。我们用两版说明各跑了三次调查。

| 观察项 | 原版（Baseline） | 补充说明后（Documented） |
| --- | ---: | ---: |
| 每次调查调用模型的次数 | 2 | 3 |
| 每次调查执行工具的次数 | 2 | 2 |
| 完成调查的次数 | 0/3 | 3/3 |

补充说明后，模型先读了故障记录，再查询 `checkout_errors`。它查到 5 分钟内有 120 次请求失败，也说明了受影响的用户数仍然未知。

每组只跑了三次，还没法据此判断这套做法在其他任务里有多可靠。不过，下次再遇到类似的问题，我们可以先看看工具文档有没有把调用条件讲清楚，再决定要不要写更复杂的调度逻辑。

**用户说清楚要达到什么目标。至于 API 怎么用，应该由工具契约来说明。**

## 3. 工具运行时：接到请求后，谁来执行？

工具契约写得清楚，有助于模型选对工具。至于模型提出的请求，仍然得由 Harness 分发给已注册的工具执行。我们不能让模型绕过校验，随意运行代码。

上一章里，`Agent.Run` 自己建了一张表，收到工具调用后，按名称去表里找处理函数。随着工具系统的职责增多，我们可以把这部分工作单独拿出来。

![Agent 循环从工具运行时获取工具定义，并将模型提出的调用交给运行时执行](assets/02-runtime.svg)

这里用一个具体的 `Runtime` 类型就能处理注册和执行两件事，无须再为它们分别定义接口。

```go
type Runtime struct {
    handlers    map[string]Handler
    definitions []llm.Tool
}
```

构造函数逐个注册工具，遇到无效或重复的名称就报错。它还保留了工具定义的原始顺序。`Definitions` 返回要发给模型的工具契约，`ExecuteWithFormat` 则负责查找并调用相应的处理函数。

下面这段代码展示了 Agent 怎么用它。

```go
runtime, err := tool.NewRuntime(a.Tools)
if err != nil {
    return "", err
}
definitions := runtime.Definitions()

// Inside the existing tool-call loop:
result, err := runtime.ExecuteWithFormat(ctx, call, a.ResultFormat)
if err != nil {
    return "", err
}

history = append(history, llm.Message{
    Role:       "tool",
    ToolCallID: call.ID,
    Content:    result,
})
```

对话历史仍由 Agent 管理。什么时候调用模型、回复是否符合协议、执行预算还有多少，都由 Agent 循环负责。最后把工具返回结果（Observation）写进历史时，循环还要带上原请求的调用 ID。

### 校验得落实到代码里

假设模型给 `read_metric` 传了这样的参数。

```json
{"name": "demo-42"}
```

这段 JSON 语法正确，`name` 字段也符合 Schema 对字符串类型的要求。可在我们的示例数据里，根本没有叫 `demo-42` 的指标。

![结构校验检查参数格式，业务校验检查指标是否存在](assets/02-validation.svg)

所以要做两层校验。**结构校验**看字段类型对不对、必填字段有没有缺、有没有多余的字段。**业务校验**看要查的对象是否存在、请求是否符合业务规则。

目前两层校验都写在工具处理函数里，运行时负责注册和分发。光靠工具契约，约束不了实际传进来的参数。

这些规则都有确定的预期结果，直接写 Go 测试就能验证，无须反复调用真实模型。

## 4. 工具出错了，该把什么告诉模型？

调用 API 出错时，调用方需要足够的信息才能判断哪里出了问题。最初，我们交给模型的工具结果只有一句话。

```text
error: metric not found
```

找不到指标。找不到的是哪个指标？有几次，模型告诉用户 `checkout_errors` 不存在。可回头看调用记录，查不到的明明是 `demo-42`。

我们让处理函数返回一个带错误码的 `Failure`。

```go
return "", &Failure{
    Code:    "METRIC_NOT_FOUND",
    Message: "metric not found",
}
```

工具运行时就能把这次失败连同原始请求一起编码，作为工具结果交给模型。

```json
{
  "status": "error",
  "tool": "read_metric",
  "arguments": "{\"name\":\"demo-42\"}",
  "error": {
    "code": "METRIC_NOT_FOUND",
    "message": "metric not found"
  }
}
```

现在，模型可以直接看到哪个工具用什么参数发起了查询。`arguments` 特意保留为字符串，这样即使输入本身不符合 JSON 语法，也能把它记录下来。示例里用的都是模拟数据，生产环境要对敏感参数脱敏。成功时，工具仍然返回普通文本。

![指标查不到时把失败信息交给模型，运行被取消时向上返回 Go 错误并停止](assets/02-error-flow.svg)

**一次工具调用失败，整个 Agent 仍有机会完成任务。** 比如查不到指标时，模型可以读完这条结果，调整下一步操作。如果收到的是 `context` 取消信号，程序会向上返回 Go 错误，结束本次运行。

这次调整有用吗？我们又做了 8 次探索性实验，看看模型能否准确指出，查询失败时传入的指标名是 `demo-42`。用结构化错误时，模型在 4 次里答对了 3 次。用纯文本时，4 次里一次也没答对。

可这 8 次里，**没有一次换成正确的指标名重新查询**。更多的错误信息能帮模型看清问题。至于出错后怎样补救、怎样确认任务确实完成，还得另行设计。本章的工具系统暂时不处理这两件事。

## 5. 现在的架构

![第 2 章的 Tiny Agent 架构，工具定义、工具运行时和处理函数各司其职](assets/02-current-architecture.svg)

到这里，工具系统有了三项明确的分工。

- **工具定义**说明工具能做什么、什么时候用、怎么调用。
- **工具运行时**负责注册工具、分发请求，并按指定格式组织错误信息。
- **工具处理函数**校验参数，执行业务逻辑。

Agent 循环把它们串在一起。先从运行时取出工具定义，放进发给模型的请求里。模型提出工具调用后，循环把请求交给运行时，最后将工具结果追加到消息历史。

图里的虚线表示工具定义传到哪里，实线表示程序按什么逻辑执行。LLM 客户端实现了上一章的 `Model` 接口，目前我们只实现了 OpenAI 客户端。为了简洁，图里省略了中间的函数返回。处理函数的结果会先经过运行时，再由循环组装成一条工具消息。

CLI 默认使用补充过的工具说明和结构化错误。想做对照，也可以切回原来的版本。我们还保留了两个实验开关，一个给模型提供出错后如何恢复的提示，另一个限制模型每条回复最多请求一个工具。理解基本的工具系统，暂时用不到这两个开关。无论怎样设置，处理函数都按顺序执行。

这个版本还没有依赖调度器、自动重试机制、权限管理器或任务完成校验器。[研究笔记](../../docs/zh-CN/research/02-tool-system.md)保留了全部 32 次探索性实验，记录了失败的尝试，也讨论了每条回复只允许一次工具调用和允许多次调用各有什么利弊。想亲手复现主要的对比，照着[配套实验](../../workshops/zh-CN/02-tool-system.md)跑两次真实任务就行。

## 6. 下一步

上一章写的循环已经能调工具。这一章，我们把工具定义、请求分发和具体的业务逻辑分开，搭起了一个小型工具系统。

不过，循环每调用一次工具，历史里就要记下调用请求和返回结果。Agent 跑得越久，积累的消息就越多。下一次调用模型时，这些消息还得再读一遍。

第 3 章我们就来做上下文管理。怎样把模型需要的信息留下来，又把每次传给模型的内容控制在预算内？

---

[工具包](../../internal/tool/) · [Agent 循环](../../internal/agent/agent.go) · [配套实验](../../workshops/zh-CN/02-tool-system.md) · [研究笔记](../../docs/zh-CN/research/02-tool-system.md)

*验证范围和实验局限详见[本章规格说明](../../docs/zh-CN/specs/002-tool-system.md)。*

---

[← 上一章 · Agent 循环](01-agent-loop.md) · [中文目录](README.md) · [下一章 · 上下文管理 →](03-context-management.md)
