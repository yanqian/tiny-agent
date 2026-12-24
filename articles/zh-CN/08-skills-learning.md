# 从零设计 Tiny Agent · 第 8 章：技能与学习

[English](../08-skills-learning.md) · [中文目录](README.md) · [配套资料](../../docs/zh-CN/README.md) · [本章代码 v0.8.0](https://github.com/yanqian/tiny-agent/tree/v0.8.0)

[第 7 章](07-memory-lifecycle.md)里，我们让 Agent 记住了用户喜欢的报告格式。哪怕换个会话，不加载原来的对话，它也能按这个格式写报告。

假设我们还摸索出了一套很管用的故障排查方法。

1. 读取故障记录。
2. 查询故障关联的指标。
3. 分清失败请求数和受影响的用户数。
4. 写报告时，讲清楚哪些有证据，哪些还不确定。

下次再遇到故障，我们希望 Agent 也能用上这套方法。把它保存成一条记忆当然可以。可照上一章的做法，即便用户只想请 Agent 审查一段代码，每次调用模型也得带上这份排查步骤，白白占用上下文。

**怎样让 Agent 找到合适的方法、用在当前任务上，还能把新学到的方法积累下来？能不能直接沿用现有的执行逻辑？**

## 1. 从记忆到技能

我们把一套可以反复使用的做事方法称为技能（Skill）。

| 概念 | 回答什么问题 | 举个例子 |
| --- | --- | --- |
| 工具（Tool） | 我能做什么？ | 查询一个指标 |
| 记忆（Memory） | 我知道什么？ | 用户喜欢简短的报告 |
| 技能（Skill） | 这件事可以怎么做？ | 排查故障的一套方法 |

技能和记忆都可以存成文本，甚至可以用同一套存储。我们把它们分开，主要是为了方便使用和管理。

在 Tiny Agent 里，每项技能都有名称、简短的适用场景说明和具体做法。我们采用了开放的 [Agent Skills 格式](https://agentskills.io/home)中的一小部分约定，每项技能单独占一个目录，里面放一份 `SKILL.md`。

以 `skills/incident-investigation/SKILL.md` 为例，下面节选了其中的内容。

```markdown
---
name: incident-investigation
description: Investigate an incident using the incident record and its related metrics.
---
# Incident investigation

1. Read the incident using read_incident.
2. Query the related metric.
3. Distinguish failed request counts from unique affected users.
4. Report known facts and unknowns.
```

模型先看**描述**，判断这项技能是否值得加载。加载后，模型再参考**正文**里的做法，决定当前任务具体怎么执行。比如用户已经贴出了完整的故障记录，第一步查询就可能省掉。

## 2. 先看有哪些技能，用到时再加载

排查故障时，代码审查的步骤通常派不上用场。为了让模型只在需要时才看到具体做法，我们复用了[第 2 章](02-tool-system.md)的工具系统。

进程启动时，负责控制 Agent 执行的程序（Harness）读取指定目录，在内存里建好一份只读的技能目录（Catalog）。每次调用主模型之前，程序复制一份系统消息，把技能名称和描述加到副本里。完整的技能正文仍留在本地，等模型主动来取。

模型调用 `load_skill(name)` 时，工具运行时先检查权限。通过后，工具的处理函数按名称精确查找技能，返回正文。Agent 循环把这份工具返回结果（Observation）追加到消息历史里。下一次调用模型时，模型就能读到具体步骤。

![模型先在临时请求的系统消息里看到技能名称和描述，调用 load_skill 后，下一轮再从工具返回结果中读到完整正文](assets/08-skill-loading.svg)

这种做法叫作渐进式披露。读调试日志时，要注意看两个地方。`skills: available=1` 只说明目录里有一项可用的技能。要确认模型有没有加载正文，得找 `load_skill` 的调用和返回结果。

把技能清单放进临时请求，不会改动原始消息历史。加载后的正文则和其他工具返回结果一样，会进入历史。上下文管理器以后可能会裁剪或压缩它，会话（Session）和检查点（Checkpoint）里也可能留下它的副本。

## 3. Agent 会选对技能吗？

我们准备了两项技能，一项用于排查故障，另一项用于审查代码。为了验证模型确实看到了排查步骤，我们在故障排查的正文里加了一个特殊的输出标记。

然后启用技能，分别启动两个全新的任务。

| | 排查故障 demo-42 | 用一句话解释 HTTP 503 |
| --- | ---: | ---: |
| 可用技能数 | 2 | 2 |
| 模型调用次数 | 4 | 1 |
| 加载技能次数 | 1 | 0 |
| 其他工具调用次数 | 2 | 0 |

排查故障时，Agent 按下面的顺序执行。

```text
load_skill("incident-investigation")
    → read_incident("demo-42")
    → read_metric("checkout_errors")
    → final answer
```

报告说，过去 5 分钟有 120 次结账请求失败，无法据此断定有 120 名用户受影响。最后一行是 `Evidence Status: REQUESTS_ONLY`。这个标记只出现在技能正文里，技能描述和用户的提问里都没有。

轮到解释 HTTP 503 时，模型直接回答了问题，既没加载技能，也没调用其他工具。

这两次实验里，模型在需要时选对了技能，无关的技能也没有加载。只凭这两个例子，我们还无法判断它在其他任务上能否稳定地做出正确选择。

按需加载也有成本。之前没启用技能时，做同样的故障排查用了 3 次模型调用，这次用了 4 次。按需加载能让无关的步骤少占些上下文空间，代价是可能多一次工具调用和一次模型调用。算下来到底能省多少 token，对延迟有多大影响，我们还没测过。

## 4. 让 Agent 学一项新技能

到目前为止，每份技能都是人写的。Agent 刚做完一件事，能不能自己把其中可复用的做法整理出来，留给下次用？

[最初的 8C 实验](../../docs/zh-CN/research/08-skills-learning.md#8c-真实模型实验结果2026-12-22)从一个空的技能目录开始。我们请 Agent 读取 `checkout_errors`，把分析方法保存为 `metric-evidence-review`。方法里还要写明一条要求，一旦无法确定受影响的用户人数，报告里就要加上 `Evidence Check: UNIQUE_USERS_UNKNOWN` 这一行。

```text
read_metric("checkout_errors")
    → save_skill("metric-evidence-review", ...)
    → final answer
```

指标显示，过去 5 分钟有 120 次请求失败。同一位客户可能试了好几次，光看这项指标算不出受影响的客户人数。

启用 `-learn-skills` 后，模型既可以主动提出调用 `save_skill(name, description, instructions)`，也可以应用户要求调用。这次是我们明确要求它保存。整个过程沿用原有的 Agent 循环，一共调用了 3 次模型。第 2 次调用时，模型生成了全部 3 个参数。工具运行时检查权限后，处理函数新建了一份 `SKILL.md`。如果文件已存在，它会拒绝覆盖。

文件已经写到磁盘上，但当前进程不会刷新内存里的技能清单。下次启动时，指定同一个目录就能发现新技能。

```markdown
---
name: metric-evidence-review
description: Use when reviewing metrics with unclear unique-user counts.
---
1. Begin with the metric data to analyze.
2. If the data provides a request count without mentioning unique user counts, note that we cannot determine the unique users.
3. Clearly state the request count.
4. Conclude with 'Evidence Check: UNIQUE_USERS_UNKNOWN'.
5. If any unique-user counts are determined, summarize those findings instead.
```

模型没有把这次查到的 120 写进方法里。不过，第一步说“从要分析的指标数据入手”。如果用户已经给出了请求次数，Agent 会直接用这个数字，还是会再去查一遍指标？

## 5. 换个问题，学到的方法还管用吗？

我们启动了一个新进程，关闭学习功能，没有加载以前的会话，只指定了同一个技能目录。提问时，我们没有点名要用哪项技能，只请 Agent 判断一句话是否成立。

> Review this claim: 80 failed payment requests means 80 affected customers.

有 80 次支付请求失败，就意味着有 80 名客户受影响吗？

![最初的 8C 实验中，Agent 保存了分析结账请求的方法。新进程加载这项技能来判断支付请求的说法，又额外查了一次指标，查询失败](assets/08-skill-learning.svg)

模型先加载了 `metric-evidence-review`，接着又调用了 `read_metric("failed_payment_requests")`，结果是 `METRIC_NOT_FOUND`。第 3 次调用模型时，它才解释清楚了为什么这个说法未必成立。一个客户就可能发起多次请求。输出格式也有偏差，标记前面多了个列表符号，末尾还多了个句号。

其实那次指标查询完全可以省掉。**判断一个推论是否成立，和查出实际有多少人受影响，需要的证据不同。** 假设一位客户试了两次，另外 78 位各试一次，那么 79 位客户就能产生 80 次失败请求。这个反例足以说明原来的推论站不住脚。要算出实际人数，我们才需要能区分不同客户的数据。

### 多给模型几个例子，会有什么变化？

发布 v0.10.0 后，我们在 `experiment-skill-quality` 分支上又试了几次同一道支付问题。关闭技能时，模型一次调用就答对了。换上一份模型生成的技能后，即使我们提醒它要根据当前任务灵活运用这套方法，它还是追问我们指标名或故障 ID。

接下来，我们给模型一个写作模板，请它在生成技能时写清目标、判断规则和完成条件。结果它把时间窗口列成了必需的输入。用这份技能回答支付问题时，Agent 又做了一次多余的查询，还是失败了。

我们保留模板，改成让模型先比较三次运行（Run）的经历，再提炼技能。这三份摘要由我们自己整理，放在同一条提示词里交给模型。

| 任务 | Agent 做了什么 | 得出了什么结论 |
| --- | --- | --- |
| 读取结账指标 | 查询 `checkout_errors` | 有 120 次请求失败，受影响的用户数未知。 |
| 判断关于支付请求的说法 | 尝试查询指标，查询失败 | 80 次失败无法证明有 80 名客户受影响。 |
| 判断同一个说法 | 直接作答，没有调用工具 | 得出相同的结论。 |

这次生成的文件去掉了对时间窗口的要求。更有意思的是，原先写的是“既然没有提供去重用户数”，现在改成了“如果去重用户数未知”。三个例子里，实际人数都未知，可新方法已经考虑了两种情况。人数已知就直接报告人数，只有人数未知时才加上标记。

如果用户给的数据足以算出实际人数呢？新技能里没写怎么算。

### 这一次，证据足够了

这次，我们在提示词里给出了全部 6 次密码重置失败请求对应的用户 ID。

```text
U7, U2, U7, U2, U9, U7
```

一位同事说有 6 名用户受影响。我们请 Agent 核实这个说法，算出实际有多少名用户遇到了失败。实验做了两次，每次都用新进程，提供同一份技能。

| 提问方式 | 模型调用次数 | 工具调用 | 回答 |
| --- | ---: | --- | --- |
| 让模型自己决定是否加载 | 1 | 无 | 3 人 |
| 明确要求先加载技能 | 2 | 1 次 `load_skill` | 3 人 |

两次都找出了 U7、U2 和 U9。两次都没有查询指标、追问时间窗口，也没有输出人数未知的标记。

**这份技能帮上忙了吗？** 第一次，模型只看到了技能名称和描述，就算对了人数。第二次，我们明确要求加载正文，多用了一次模型调用，算出来的人数相同。这能确认第二次模型读到了这套方法。至于它有没有让答案变得更好，或者换一道只给请求总数的新题时表现如何，我们还不知道。

提示词、生成的文件和几次失败的尝试都保留在[实验记录](../../docs/zh-CN/research/skill-generation-quality.md#从三份运行摘要中学习)里。

## 6. 技能能给出做法，不能授予权限

一份技能可以建议模型调用 `update_incident`。这个操作能不能执行，仍要按[第 5 章](05-permission-security.md)的规则，由工具运行时检查当前权限。

创建技能需要显式启用，而且只允许新建文件。和记忆一样，技能文件一旦写入成功，后面即使整次运行失败，没有提交会话，文件也会保留下来。按照[第 6 章](06-session-state-management.md)的恢复规则，待处理的 `save_skill` 调用不能安全地自动重试。

目前管理技能只需要几个简单的操作。

| 操作 | 怎么做 |
| --- | --- |
| 创建 | 启用学习功能后调用 `save_skill` |
| 查看 | 读取 `SKILL.md` 文件 |
| 更新或删除 | 手动编辑或移除文件 |
| 版本管理 | 文件纳入 Git 后，按提交记录追踪改动 |
| 让改动生效 | 重启进程，重新读取目录 |

工具的处理函数能校验模型提交的字段，却无法判断这套方法对下一个任务有没有帮助。即使删掉了技能文件，以前加载过的正文也可能还保存在会话历史或检查点里。其他限制见[研究笔记](../../docs/zh-CN/research/08-skills-learning.md)。

## 7. 现在的架构

![在原有执行和持久化机制上增加只读技能目录，加载工具从目录取出正文，保存工具只能新建技能文件](assets/08-current-architecture.svg)

这一章只增加了一份只读的技能目录和两个工具。模型照常提出下一步要做什么，Agent 循环协调执行，工具运行时判断是否允许调用。临时加入请求的技能名称和描述，以及加载后返回的正文，都交给已有的上下文管理器处理。

[动手实验](../../workshops/zh-CN/08-skills-learning.md)使用 v0.8.0 复现最初的练习。后来比较多次运行的实验，复用的还是这两个工具。Tiny Agent 目前不会自动收集或回顾过去的运行记录。

到现在为止，所有工作都由一个 Agent 循环完成。到了[第 9 章](09-subagents-delegation.md)，我们试试把一部分工作交给子 Agent。

---

[技能目录](../../internal/skill/catalog.go) · [加载技能](../../internal/tool/skill.go) · [创建技能](../../internal/tool/save_skill.go) · [上下文注入](../../internal/agent/skill.go) · [动手实验](../../workshops/zh-CN/08-skills-learning.md) · [研究笔记](../../docs/zh-CN/research/08-skills-learning.md) · [行为规格](../../docs/zh-CN/specs/008-skills-learning.md) · [设计决策](../../docs/zh-CN/decisions/008-skills-learning.md)

---

[← 上一章 · 记忆的生命周期](07-memory-lifecycle.md) · [中文目录](README.md) · [下一章 · 子 Agent 与任务委派 →](09-subagents-delegation.md)
