# 第 8 章 · 技能与学习

[原文](../../research/08-skills-learning.md) · [第 8 章](../../../articles/zh-CN/08-skills-learning.md) · [动手实验](../../../workshops/zh-CN/08-skills-learning.md) · [配套资料](../README.md)

2026-12-22，完成初步讨论，确定设计方案，开始准备实现。

## 要解决的问题和设计方向

工具决定 Agent 能做什么，记忆保存以后还用得上的信息和偏好，技能则描述一项任务可以怎么做。用户指出，与当前的记忆存储相比，技能的两个主要特点是按需加载、内容更有结构。技能保存的是做事的方法，底层存储可以复用。

[Agent Skills 概览](https://agentskills.io/home)介绍了一种可在不同项目间复用的目录格式。核心文件是 `SKILL.md`，Agent 先发现技能，需要时再加载正文。我们只读了这份概览，没有逐个研究各框架的实现。Tiny Agent 只采用了其中一小部分约定，用来处理本地文件。

在 8A 和 8B 中，用户同意把技能的名称和描述放进临时系统消息，加载时复用工具运行时。完整的技能正文以普通工具返回结果（Observation）的形式进入消息历史。以后遇到实际需求，再考虑单独维护已激活的技能（Active Skills）、自动学习和生命周期管理。详见[设计决策](../decisions/008-skills-learning.md)和[行为规格](../specs/008-skills-learning.md)。

## 实验计划：在两个任务上调用真实模型

两次实验都从空历史开始，使用模拟文件和默认的 demo 权限策略，不启用记忆或会话。故障排查技能的正文里有一个特殊标记，用户提示词和技能描述里都没有。为方便对比执行顺序，我们限制模型每次回复最多提出一次工具调用。下面写的是预期路径，模型实际怎么做要看运行结果。

先试一个能用上技能的任务。

```bash
go run ./cmd/tiny-agent -skills ./skills -tool-calls single -debug \
  "Investigate incident demo-42."
```

检查启动日志里有没有 `skills: available=2`。看模型是否先用 `load_skill` 加载 `incident-investigation`，再查询故障和指标，并以 `Evidence Status: REQUESTS_ONLY` 这一行结束回答。按这条路径执行，大约要调用 4 次模型。遇到偏差就记录下来，不反复调整提示词直到成功。

再试一个无关的任务。

```bash
go run ./cmd/tiny-agent -skills ./skills -tool-calls single -debug \
  "What is HTTP 503? Answer in one sentence."
```

看模型能否直接回答，不调用技能。两次实验只检查这两个场景，无法据此评判模型在其他任务上选择技能的能力。

## 验证进度

已准备好确定性测试，覆盖文件解析、快照查询、权限检查、参数校验、技能发现与工具返回结果的区分（包括同时开启记忆的情况）、技能目录与会话及检查点的隔离、功能关闭和输入预算。实现所用的工作区里，名为 `go` 的可执行文件无法执行 fmt、test 和 vet，也找不到 `gofmt`。2026-12-22 实际尝试了要求的全部 Go 检查，都因环境问题未能执行。当时还不能确认测试通过，也没有真实模型的运行结果，仍需作者或 CI 验证。这个工作区没有发起付费 API 调用。

## 真实模型实验结果（2026-12-22）

作者在第 8 章开发分支上执行了计划中的两条命令，并提供终端记录。两次都使用 `-skills ./skills -tool-calls single -debug` 和 demo 策略，从空历史开始，没启用记忆或会话。

| 任务 | 发现的技能数 | 模型调用次数 | 加载技能次数 | 其他工具调用次数 | 结果 |
| --- | ---: | ---: | ---: | ---: | --- |
| 排查 demo-42 | 2 | 4 | 1 | 2 | 选对了技能，回答中有指定标记 |
| 用一句话解释 HTTP 503 | 2 | 1 | 0 | 0 | 直接用一句话回答，内容切题 |

排查故障时，实际顺序是 `load_skill(incident-investigation)` → `read_incident(demo-42)` → `read_metric(checkout_errors)` → 最终回答。加载技能的工具返回了完整的排查步骤，里面有 `Evidence Status: REQUESTS_ONLY` 这个标记。最终回答指出，5 分钟内有 120 次请求失败，受影响的用户人数未知，末尾的标记与要求完全一致。用户最初的输入和技能目录中的描述都没出现过它。由此可见，这次模型在发现技能之后，确实用到了加载的正文。

第二个任务只调用了 1 次模型，直接得到了回答 “HTTP 503 is a status code indicating that the server is temporarily unavailable to handle the request, often due to maintenance or overload.” 没有加载技能，也没有调用其他工具。

两次探索性实验都达到了功能验收标准。之前不启用技能时，同样的故障调查用了 3 次模型调用、2 次工具调用。这次各多用了 1 次。这里只是与一次历史运行对照，我们没有做控制变量实验来衡量 token 成本、延迟或技能的整体质量。

两次实验表明，作者本地的 CLI 可以编译并运行这版实现。2026-12-22，作者确认 `go fmt`、`go test`、`go test -race` 和 `go vet` 均已在本地通过。实现所用的工作区依然缺少编译器，也未收到完整命令日志或本地差异。发布时另行确认了 CI 结果，见下文。这两个例子无法验证模型能否稳定地按语义选择技能、避免重复加载，也没有验证上下文压缩或跨会话时的表现、可扩展性和自主学习能力。8A 和 8B 的初步演示无需再花钱重跑。

## 8C · 学习技能

用户同意显式开启学习功能，而且只允许新建技能。模型在常规 Agent 循环中就可以提出要保存的做法。现有工具运行时检查权限，调用工具把内容写进本地 `SKILL.md`，再把结果返回给模型。无需再单独提取一次，也不维护已激活的技能列表。用户可以在两次调用之间检查文件，程序不强制审核，也不判断方法在语义上是否正确。技能可能在任务完成前就已经写入，之后即使整次运行失败，已经生效的独立写入也不会回滚。

功能实现前，作者试跑了计划中的命令，收到了 `flag provided but not defined: -learn-skills`，退出码为 2。CLI 解析参数时就退出了，还没调用模型。当时这条命令只是实验设想，这次实现才加入该参数。

### 真实模型实验计划

在 Git 已忽略的 `.tiny-agent` 路径下，新建一个空的本地目录。第一次由用户明确要求 Agent 学习，第二次启动新进程，检查是否能找回并复用这项技能。

```bash
mkdir -p .tiny-agent/learned-skills
go run ./cmd/tiny-agent \
  -skills .tiny-agent/learned-skills \
  -learn-skills -tool-calls single -debug \
  "Read checkout_errors and explain what we can and cannot conclude. Save the reusable analysis method as a skill named metric-evidence-review. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'."
```

检查是否依次出现 `read_metric`、`save_skill` 和最终回答，以及是否新建了 `.tiny-agent/learned-skills/metric-evidence-review/SKILL.md`。读一遍正文，看看模型有没有从指标中提炼出通用方法，还是只记下了数字 120。预计调用模型 3 次，实际次数可能不同。如果本地已经有这项技能，不要为了重新生成它就删除文件或重复发起付费调用。

```bash
cat .tiny-agent/learned-skills/metric-evidence-review/SKILL.md
go run ./cmd/tiny-agent \
  -skills .tiny-agent/learned-skills -tool-calls single -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

第二个进程只读技能，没有之前的对话。观察它能否发现并加载新生成的技能，在回答中区分请求数和去重客户数，按要求写出 `Evidence Check: UNIQUE_USERS_UNKNOWN` 这一行。按预想的做法需要 2 次模型调用。判断方法有没有迁移到新任务上，要看它用的分析方法和输出标记，不能看它是否复述了原来的指标值。

### 实现验证

已准备好测试，检查新建文件时内容是否原样保存、是否拒绝无效路径和元数据、重复参数及已存在的路径，也覆盖权限拒绝、技能目录快照隔离、新进程独立只读加载，以及拒绝重放待处理的保存操作。实现所用的工作区仍缺少 Go 编译器和 `gofmt`。实际尝试了 `go fmt`、`go test`、`go test -race`、`go vet` 和 `gofmt -l`，都没能执行，名为 `go` 的程序无法处理这些命令。当时 8C 的 Go 检查和真实实验尚未得到确认。后续验证见下文。这个工作区没有发起付费模型调用。计划中的真实实验只验证用户要求下的学习行为，自主提炼的质量、审核和维护仍有待验证。

## 8C 真实模型实验结果（2026-12-22）

作者在开发分支上执行了计划中的两条命令，提供了终端记录和生成的 `SKILL.md`。两次都从新进程开始，限制每轮最多调用一个工具。只有第一次启用 `-learn-skills`。

| 实验 | 启动时的技能数 | 模型调用次数 | 工具调用 | 结果 |
| --- | ---: | ---: | --- | --- |
| 从 checkout_errors 学习 | 0 | 3 | read_metric、save_skill | 成功新建技能 |
| 判断 80 次支付请求失败是否意味着 80 名客户受影响 | 1 | 3 | load_skill、read_metric（METRIC_NOT_FOUND） | 在新任务中复用了技能，但执行有偏差 |

### 生成的技能

第一次运行时，工具报告 5 分钟内有 120 次结账请求失败。这个数字统计的是请求次数，无法代表去重后的用户数。模型生成了一项新技能 `metric-evidence-review`。进程退出后，作者从磁盘读出了以下文件。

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

工具确认写入成功，原文是 “Saved skill metric-evidence-review; available on next process startup”。技能正文没有保留原来的次数、时间范围或结账指标名。最终回答正确区分了请求次数和受影响的用户人数，也写出了标记，但末尾多了一个句号。正文的第 4 步和第 5 步可以再写清楚各自的适用条件。为了观察原始效果，第二次实验前没有人工修改文件。

### 换一个任务试试

第二次运行发现了 1 项技能。用户没有在提示词里点名，模型仍然选中了 `metric-evidence-review`。本以为 2 次模型调用就能完成，结果模型又自行选了一个指标名 `failed_payment_requests` 发起查询。模拟工具返回结构化错误 `METRIC_NOT_FOUND`。模型承认没查到数据，随后解释同一位客户可能多次发起请求，因此已知 80 次支付请求失败，仍然推不出有 80 名客户受影响。标记出现在一个列表项里，末尾还带句号，与要求的独立一行并不完全一致。它没有声称那次失败的查询成功了。

从功能上看，持久化、发现、加载和跨任务复用都成功了。执行成本和输出格式却偏离了预期。多查一次可能与生成的步骤表述含糊有关，这只是推测，没有独立证据证明两者有因果关系。两次运行合计用了 6 次模型调用，比原先预计的 5 次多 1 次。

### 结论和局限

这两次实验表明，用户明确要求时，Agent 能提炼出一套可复用的方法，换到另一个任务，即使没有原先的对话也能用上。至于 Agent 能否自己稳定地识别值得积累的经验、生成正确高效的做法、验证技能内容或降低成本，这两次实验都回答不了。要展示目前这项有限的能力，无需继续花钱重跑。原始文件和负面结果都要保留，不能只为让实验通过就去修改文件。

### Go 检查与 8D 的范围（2026-12-22）

作者确认，8C 完成后在本地执行的 `go fmt ./...`、`go test ./...`、`go test -race ./...` 和 `go vet ./...` 均已通过。该结果由作者提供，实现所用的工作区没有独立运行这些 Go 检查。后续 PR 和 main 分支的 CI 结果见下文。

用户确认，8D 不再增加实现，也不需要额外的付费实验。技能文件仍由人来查看、编辑、管理版本和删除。程序只负责新建文件，并在启动时发现技能。旧会话和检查点可能已经保存了加载过的技能正文，删除文件不会抹去这些历史。方法在语义上是否正确、能否自主提炼技能、如何自动管理生命周期、固定版本和恢复写到一半的文件，仍有待研究。

[文章](../../../articles/zh-CN/08-skills-learning.md)和[动手实验](../../../workshops/zh-CN/08-skills-learning.md)记录了已验证的最小实现和实际观察到的偏差。文章已完成审阅。

## 发布与验证（2026-12-22）

- [PR #8](https://github.com/yanqian/tiny-agent/pull/8) 已合并到 main，合并提交为 `7e546f59a0159f063e0d9042aada3007d8c2e1c0`。
- [PR 的 CI](https://github.com/yanqian/tiny-agent/actions/runs/51008612188) 和 [main 分支的 CI](https://github.com/yanqian/tiny-agent/actions/runs/51009633436) 均通过格式检查、Go 测试和 vet。竞态检测由作者在本地执行并确认通过，没有纳入 CI。
- 作者创建并推送了带注释的 [v0.8.0 标签](https://github.com/yanqian/tiny-agent/tree/v0.8.0)，已核实标签指向合并提交。发布后的文档改动留在 main 上，标签位置不变。
- 无需再发起付费模型实验。额外查询指标和格式偏差都保留在证据中。能否可靠地自主学习、提升效率或自动管理技能生命周期，仍待验证。
