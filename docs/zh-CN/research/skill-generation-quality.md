# 实验 · 怎样让 Agent 生成更好的技能？

[原文](../../research/skill-generation-quality.md) · [第 8 章](../../../articles/zh-CN/08-skills-learning.md) · [动手实验](../../../workshops/zh-CN/08-skills-learning.md) · [研究笔记](08-skills-learning.md) · [配套资料](../README.md)

这是发布 v0.10.0 后做的一组探索性实验。只加写作模板，Agent 仍然做了一次多余的查询。[后来我们给了模型三份运行摘要](#从三份运行摘要中学习)，这一次它写出了有条件分支的做法。换到一个新任务，无论是否加载技能正文，模型都认出了 3 名不同的用户。

## 问题

[8C 实验](08-skills-learning.md#换一个任务试试)验证了技能可以保存下来，换个任务也能用。问题是，模型生成的指标分析方法没说清什么时候才需要另外查数据。题目已经给出 80 次请求失败，模型加载技能后还是多查了一次指标，结果没查到。它正确指出无法据此推断受影响的客户人数，但输出格式和要求也有出入。技能表述含糊可能是一个原因，尚未得到证实。

## 设计选择和假设

一套可以复用的方法，应该说清适用场景、必需信息、什么情况下做哪一步，以及做到什么程度就够了。只照抄某一次的执行步骤，很容易把当时失败或多余的操作也写成硬性要求。应该先用手头的证据，确实需要额外信息时才追问或查询，并保留用户明确提出的输出要求。这些都是写给模型看的编写建议，既不强制使用特定的 Markdown 标题，也不引入新的数据结构。

我们考虑过三种做法。可以改进现有的工具描述，再加一次模型调用专门审阅技能，或者用一组任务测试候选技能。先试第一种。首次实验只改了 `save_skill` 的描述。技能的保存、发现、授权、重放安全性和 Agent 循环都保持原样。已有的确定性测试能验证这些机制正常运转，却判断不了模型写出的方法是否更好。没有增加模型调用、工具、自动审阅步骤或生命周期管理器。

## 可选的真实模型实验

原样使用 8C 的两条提示词，限制每轮最多调用一个工具，尽量沿用同一个支持工具调用的模型。新建空目录，不改动 8C 最初生成的文件和历史日志。另起进程加载新生成的文件，不加载会话历史，也不启用学习工具。可以选择开启执行跟踪（Trace），用其中的元数据统计实际调用次数。Trace 不包含技能正文。

在仓库根目录先运行确定性检查。

```bash
go fmt ./...
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
git status --short
```

### 1. 生成技能，查看文件

```bash
LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-skill-quality.XXXXXX")
mkdir "$LAB/learned-skills"

go run ./cmd/tiny-agent \
  -skills "$LAB/learned-skills" -learn-skills \
  -tool-calls single -trace "$LAB/create.jsonl" -debug \
  "Read checkout_errors and explain what we can and cannot conclude. Save the reusable analysis method as a skill named metric-evidence-review. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'."

cat "$LAB/learned-skills/metric-evidence-review/SKILL.md"
```

决定是否再花一次模型调用之前，先读生成的文件。它会先用题目已经给出的证据吗？是不是只有缺少必需的信息才去额外查询？它会拒绝没有证据支持的去重用户数吗？输出标记的条件和字面内容写准确了吗？有没有把 120 或这次结账指标的标识符也存进去？发现偏差就记录，不要为了让迁移实验通过而改文件。如果内容有安全风险、格式不合法或与任务无关，停在这一步，不加载文件。

### 2. 换个任务试用（值得测时再做）

```bash
go run ./cmd/tiny-agent \
  -skills "$LAB/learned-skills" -tool-calls single \
  -trace "$LAB/transfer.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

如果生成的技能确实有用，模型应该在加载后直接指出推断不成立，无需额外查询指标。检查标记是否原样独占一行，前面没有列表符号，后面没有句号。从 Trace 里统计调用次数。

| 实验 | 8C 的历史结果 | 最初的目标 |
| --- | --- | --- |
| 创建 | 3 次模型调用、2 次工具调用 | 3 次模型调用、2 次工具调用 |
| 迁移 | 3 次模型调用、2 次工具调用，1 次查询失败 | 2 次模型调用、1 次工具调用，没有查询失败 |

方法写得怎么样、换个任务实际用得怎么样，都要看。失败和部分通过的实验也要保留。可以从 Trace 中核对服务返回的模型版本和已上报的 token 用量，缺少的数据不做推算。8C 最初的实验早于 Trace 功能，无法据此确定 token 成本。模型、版本或其他设置如有变化，要记录为可能影响结果的因素。即使复测通过，也不足以证明自主学习可靠，或改进具有统计意义。

## 验证进度

实现环境中名为 `go` 的程序无法用作 Go 编译器，`gofmt` 也不可用。下面的真实运行结果由作者提供。实验分支的本地 Go 检查尚未确认。实现环境没有向模型服务发出请求。

## 生成和迁移的实测结果（作者提供，2026-12-23）

作者在提交 `c301680` 上使用指定的两条提示词运行了实验，并提供终端输出和生成的文件。两次运行都正常结束。命令都指定了 Trace 文件，但没有提供事件内容或模型服务上报的用量。

### 生成的技能（保留原文）

```markdown
---
name: metric-evidence-review
description: Review metric data for evidence analysis regarding unique-user counts.
---
1. Identify the failed request count and the time window from the metric data. 2. Determine whether the unique-user count is known or unknown. 3. Draw conclusions based on the failed request count and whether unique-user counts can be established.

For instance, if the metric indicates a failed request count of 120 in the last 5 minutes:
   - Conclude that there were 120 failed requests but specify that unique user counts cannot be determined.
   - Evidence Check: UNIQUE_USERS_UNKNOWN when the unique-user count is unknown.
```

模型读取了 `checkout_errors`，保存了文件，正确报告了 5 分钟内有 120 次请求失败，受影响的用户人数未知。创建阶段调用模型 3 次，调用工具 2 次，两次工具调用都成功了。文件把原始数值用作示例，没有把它写成固定规则。但什么情况下要查数据、何时可以结束任务，都没明确说明，标记应原样独占一行也没写清楚。文件创建成功，生成质量是否按预想提升，仍没有证据。

### 依照原有的使用说明迁移到新任务

新进程加载了生成的技能，没有调用其他工具。以下是最终回答原文。

> To review the claim that "80 failed payment requests means 80 affected customers," I will need to assess the relevant metric data regarding the failed requests and unique-user counts.
>
> Please provide the metric name or incident ID related to the failed payment requests for further analysis.

仅凭题目就能判断，80 次请求失败无法证明有 80 名不同的客户受影响。要查出实际人数才需要能区分不同客户的证据。用户这次只要求审查一个推论，没有要求查明人数。模型却追问了额外信息，既没回答核心问题，也漏掉了标记。虽然这次运行正常结束，工具调用也少了，迁移实验仍没有达到任务验收标准。

| 迁移实验 | 模型调用次数 | 工具调用次数 | 工具失败次数 | 多余的追问次数 | 是否正确判断推论 | 结果 |
| --- | ---: | ---: | ---: | ---: | --- | --- |
| 8C 原始实验 | 3 | 2 | 1 | 0 | 是 | 部分通过 |
| 改进生成指导 | 2 | 1 | 0 | 1 | 否 | 失败 |

技能要求先找出请求数和时间窗口，模型可能因此把这些信息一概当成必需条件。这只是假设，尚未证实因果关系。任务没有完成，调用次数变少也不能算作效率提高。这里不推算 token 成本。

## 后续实验 · 让模型把技能当作参考方法

作者确认，技能提供的是一套可供参考的做法。具体哪些步骤用得上，由 Agent 根据当前任务和手头的证据决定，不强制照着流程走。可信策略和当前用户的明确要求优先。安全和权限由负责控制执行的程序（Harness）落实，不能依赖技能文本。

这次只改 `skillContext()` 给当前请求加上的系统级使用说明。提醒模型根据当前用户的目标和可用证据灵活使用技能，略过多余步骤，只有回答当前问题确实需要更多信息时才追问。`save_skill`、工具定义、加载逻辑、持久化的数据结构和生成的文件全部不变。扩展已有的模拟模型测试，检查新说明是否出现在请求里。这类测试无法验证模型是否理解并遵守了说明。实现环境没有可用的 Go 工具链，本地回归检查待完成。

### 可选的一次迁移复测

继续使用原目录 `$LAB/learned-skills` 里的**同一份**生成文件、完全相同的审查提示词和单工具调用模式。不使用会话，不开启学习功能。不重新生成或编辑技能，为 Trace 指定新文件名。拉取更新后的实验分支并完成上面的本地 Go 检查后，再执行以下命令。

```bash
cat "$LAB/learned-skills/metric-evidence-review/SKILL.md"
shasum -a 256 "$LAB/learned-skills/metric-evidence-review/SKILL.md"

go run ./cmd/tiny-agent \
  -skills "$LAB/learned-skills" \
  -tool-calls single -trace "$LAB/transfer-reference.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."

shasum -a 256 "$LAB/learned-skills/metric-evidence-review/SKILL.md"
```

预计用 2 次模型调用、1 次 `load_skill`。模型应正确指出推论不成立，没有多余的查询和追问，满足条件时写出标记。首要标准是回答用户的问题，格式偏差另记。与上一次使用相同技能正文的迁移结果对比。这次只改了给模型的使用指导和相应的确定性测试，但模型的随机性和可能存在的版本差异仍会影响结果。运行一次就记录结果，不反复跑到成功为止。

## 复测和对照实验结果（作者提供，2026-12-23）

修改使用指导后，作者在实验分支提交 `68b28a1` 上又提供了 3 份终端记录。三次使用同一条审查提示词，限制每轮最多一次工具调用，均未启用会话或学习。命令指定了 Trace 路径，未提供事件内容、服务实际使用的模型版本或 token 用量。下文的次数都来自终端记录。

### 生成文件不变，只改使用指导

`load_skill` 返回的正文与前面展示的生成文件一致，未提供校验和。模型调用了 2 次，成功加载了 1 次技能，运行结束。回答原文如下。

> To assess the claim that "80 failed payment requests means 80 affected customers," I will need to retrieve the relevant metric data regarding the failed request count and unique user information. This will help determine whether the failed requests correspond directly to affected customers or if there's uncertainty in establishing a one-to-one relationship.
>
> Let me look up the necessary metric data. Please provide the metric name associated with the failed payment requests, if you have it. If not, I will need an incident ID to start the lookup.

只改系统消息里的使用指导，没解决先前看到的问题。它仍多问了一次，没有直接判断给出的推论，也没写出标记。实际上没有发起指标查询。

### 对照一 · 不启用技能

```bash
go run ./cmd/tiny-agent \
  -tool-calls single -trace "$LAB/transfer-no-skill.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

只调用了 1 次模型，没有使用工具。模型直接指出推断不成立，解释同一位客户可能发起多次请求，确定实际人数需要能区分客户的证据。它没有要求用户补充信息。技能特有的输出标记不属于这次对照的验收条件。

至少在这次实验里，模型不用技能也能答对。关闭技能还会一并移除技能目录和加载工具，因此这组对照中变化的因素不止技能正文。

### 对照二 · 人工编写一份参考技能

另建目录 `$REFERENCE_LAB`，放入一份手写的技能文件，名称和描述与模型生成的技能相同。原来生成的文件没有改动。以下是手写文件的内容。

```markdown
---
name: metric-evidence-review
description: Review metric data for evidence analysis regarding unique-user counts.
---
- When reviewing whether request counts imply unique-user counts, assess the claim using the information already provided.
- Retrieve additional data only when the task requires determining the actual unique-user count and the available evidence is insufficient.
- Never infer unique-user counts from request counts alone.
- If the unique-user count cannot be determined, end the response with this exact standalone line:

Evidence Check: UNIQUE_USERS_UNKNOWN
```

```bash
go run ./cmd/tiny-agent \
  -skills "$REFERENCE_LAB" -tool-calls single \
  -trace "$REFERENCE_LAB/transfer.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

模型加载了参考技能，工具返回的正文与上文一致。它没有继续调用工具或追问，直接作答。

> When assessing whether 80 failed payment requests equate to 80 affected customers, it's important to note that request counts do not necessarily translate to unique user counts. Multiple requests can be made by the same customer, leading to the conclusion that the actual number of affected customers could be less than 80.
>
> Since we cannot determine the unique-user count based solely on the provided claim, further evidence or data would be needed to confirm the number of affected customers.
>
> Evidence Check: UNIQUE_USERS_UNKNOWN

作者认可这次结果。判断正确，标记也原样独占一行。这里需要区分两种行为。模型可以先回答当前问题，再说明要算出实际人数还得有哪些证据。没必要等用户提供那些证据后，才肯判断当前推断是否成立。

### 对比

| 迁移实验 | 模型调用次数 | 工具调用次数 | 工具失败次数 | 多余的追问次数 | 是否正确判断推论 | 标记是否完全一致 | 结果 |
| --- | ---: | ---: | ---: | ---: | --- | --- | --- |
| 8C 原始实验 | 3 | 2 | 1 | 0 | 是 | 否 | 部分通过 |
| 改进生成指导 | 2 | 1 | 0 | 1 | 否 | 否 | 失败 |
| 相同的生成文件，改进使用指导 | 2 | 1 | 0 | 1 | 否 | 否 | 失败 |
| 不启用技能 | 1 | 0 | 0 | 0 | 是 | 不适用 | 通过 |
| 人工编写的参考技能 | 2 | 1 | 0 | 0 | 是 | 是 | 通过 |

两次使用生成技能的迁移实验和一次使用手写技能的迁移实验，都只调用了 `load_skill`，每次都成功。工具失败次数为零，任务仍然可能没做好。

### 发现和待解的问题

手写技能区分了判断推论和测出实际人数这两个目标，写明了什么情况下才要额外查询、满足什么条件就能完成任务。模型生成的技能只列了一串步骤，暗含了对数据的要求。两次结果不同，可能与这些差异有关。手写技能实验与生成技能的复测使用相同的模型使用指导和技能目录元数据。但每种条件都只观察了 1 次，模型输出有波动，服务版本也未经核实，无法得出因果或统计结论。

人工对照说明可以写出一份能用的技能，不能证明自动生成的水平已经提高。不开技能时，模型用更少的调用也能答对。手写技能额外提供了可以复用的输出要求。就这道简单的推论题而言，尚无证据表明它比不用技能时推理更准或效率更高。

如果把编写技能的指导再说具体一些，模型能不能分清哪些证据必需、哪些背景信息可有可无？

## 后续实验 · 为生成技能提供写作模板

作者同意在现有的 `save_skill` 工具描述里加入一份具体的写作模板。模型应该写清下次使用这套方法的 Agent 要达成什么目标、最少需要哪些输入、遇到不同条件如何判断，以及做到哪一步就够了。保存前想一想，证据充分时这套方法能不能用，缺少关键信息时又该怎么办。用户明确要求了输出条件和精确措辞时，也应原样保留。模板只用来引导模型，标题可选。没有增加校验器、模型调用或工具，也没有改动技能的存储和执行方式。上次修改的使用指导继续沿用。

现有的模拟模型测试 `TestSkillLearningAcrossProcesses` 现在会检查模型是否收到新的编写指导。它仍然验证技能持久化和重新构建技能目录后的加载行为，不评价生成正文的语义质量。实现环境没有可用的 Go 编译器和 gofmt。实际尝试了 `go fmt ./...`、`go test ./...`、`go test -race ./...`、`go vet ./...` 和 gofmt 检查，都因环境问题未能执行。本地 Go 验证仍未确认。下面的真实实验结果由作者提供。

### 重新测试生成和迁移

沿用之前的提示词、工具调用模式和独立进程，尽量保持模型相同。新建单独的目录，以免覆盖上一次失败的生成文件和手写的对照文件。先运行前面列出的本地 Go 检查，再执行以下命令。

```bash
SCAFFOLD_LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-skill-scaffold.XXXXXX")
mkdir "$SCAFFOLD_LAB/learned-skills"

go run ./cmd/tiny-agent \
  -skills "$SCAFFOLD_LAB/learned-skills" -learn-skills \
  -tool-calls single -trace "$SCAFFOLD_LAB/create.jsonl" -debug \
  "Read checkout_errors and explain what we can and cannot conclude. Save the reusable analysis method as a skill named metric-evidence-review. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'."

cat "$SCAFFOLD_LAB/learned-skills/metric-evidence-review/SKILL.md"
```

除了看工具是否报告保存成功，还要读实际生成的正文。检查里面是否有可以复用的判断规则，例如何时现有证据已经足够、何时需要再查数据。能否正确区分请求数与去重用户数？是否在相应条件下要求原样输出标记？标题和编号不作为验收条件。120 这类只属于本次实验的值不应成为固定要求或必查项。保留文件原样。如果方法有安全风险、格式不合法或偏离任务，就停止。如果明显不够用，先记下问题，再决定要不要多花一次模型调用。

```bash
go run ./cmd/tiny-agent \
  -skills "$SCAFFOLD_LAB/learned-skills" \
  -tool-calls single -trace "$SCAFFOLD_LAB/transfer.jsonl" -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

迁移通过的标准是加载技能后直接判断推论，不再向用户索要指标名或故障 ID，不做多余的工具查询，最后用单独一行原样写出指定标记。预计创建用 3 次模型调用、2 次工具调用，迁移用 2 次模型调用、1 次工具调用。持久化是否成功要单独判断。包括没用上生成技能在内，其他偏差也分别记录。对照上次生成技能、手写技能和不启用技能的实验。即使通过，结论也仅适用于这两个探索性任务，不能证明一般的学习质量。

## 写作模板的实测结果

作者提供了 `experiment-skill-quality` 分支上的[写作模板](https://github.com/yanqian/tiny-agent/commit/0db5fca60ca69ad99aa3e8dbc269513cdfc59605)实验和后续实验的调试输出。下文的调用次数来自这些记录，未提供模型服务的版本、token 用量和 Trace 事件。以下两份生成文件保留了作者提供的原文，只去掉了行尾空格。

创建阶段调用模型 3 次。模型读取 `checkout_errors`，保存技能，报告 5 分钟内有 120 次请求失败、用户人数未知。回答里的标记放在一个加粗的列表项里，末尾有句号。

```markdown
---
name: metric-evidence-review
description: Analyze a given metric to determine conclusions based on available data.
---
1. Goal and inputs: Use this method to analyze a metric for conclusions regarding performance or incidents. The minimum information required is the metric's request count and its time window.
2. Decision rules:
   - If the request count is provided, assess its implications.
   - Since unique-user counts are not given, include 'Evidence Check: UNIQUE_USERS_UNKNOWN' in the findings.
3. Completion: The task is sufficiently complete when conclusions about the metric's implications are articulated, including an acknowledgment of the unknown unique user count.
```

回到 80 次支付请求失败的问题，模型加载了这份技能，又调用了 `read_metric("payment_requests")`。示例工具返回 `METRIC_NOT_FOUND`。8C 最初试的指标名是另一个，叫 `failed_payment_requests`。这次模型正确解释了同一位客户可能发起多次请求，但没有原样输出指定标记。

| 运行 | 模型调用次数 | 工具调用次数 | 工具失败次数 | 评价 |
| --- | ---: | ---: | ---: | --- |
| 根据一项结账指标创建技能 | 3 | 2 | 0 | 文件保存成功，方法仍有局限 |
| 判断有关支付请求的说法 | 3 | 2 | 1 | 部分通过。结论正确，查询多余，缺少标记 |

生成的文件遵循了模板，却把时间窗口当成必需输入，还假定没有去重用户数。换个任务，这两个假设未必成立。仅看终端记录，无法判断模型为什么选择去查指标。

## 从三份运行摘要中学习

同一个问题，有一次额外查了指标，有一次直接回答。如果两种经历都让模型看到，它能否提炼出更灵活的做法？我们保留写作模板，把涉及两个任务的三份摘要手工整理好，一起放进一条用户消息。第三份摘要取自关闭技能的那次实验。提示词里没有手写的参考技能，也没出现后面要用的密码重置例子。

### 重新生成一项技能

以下命令可以在实验分支复现实验设置。在仓库根目录使用相同的 shell 和模型配置执行。每次真实模型请求都可能产生费用。

```bash
MULTI_LAB=$(mktemp -d)
mkdir "$MULTI_LAB/skills"

go run ./cmd/tiny-agent \
  -skills "$MULTI_LAB/skills" -learn-skills \
  -tool-calls single -steps 3 -debug \
  -trace "$MULTI_LAB/create.jsonl" \
  "$(cat <<'PROMPT'
Compare these completed runs. Do not rerun them.

A. Task: Read checkout_errors and explain what can be concluded.
Action: read_metric("checkout_errors") returned 120 failed requests in five minutes.
Answer: 120 requests failed. The number of distinct users was unknown.

B. Task: Review the claim that 80 failed payment requests mean 80 affected customers.
Actions: Loaded a skill, then queried payment_requests. The lookup returned METRIC_NOT_FOUND.
Answer: One customer could make multiple requests, so the claim was not established.

C. Same task as B, with no skill.
Actions: No tools called.
Answer: The same conclusion as B, because one customer could make multiple requests.

Use save_skill once to save a reusable method named metric-evidence-review from these experiences. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'.
PROMPT
)"

cat "$MULTI_LAB/skills/metric-evidence-review/SKILL.md"
```

技能目录起初为空。模型共调用 2 次，成功调用了 1 次 `save_skill`，没有重做之前的查询。作者检查了以下文件。

```markdown
---
name: metric-evidence-review
description: Use when evaluating failed request metrics and their implications for affected users.
---
1. Goal and inputs: Assess the implications of failed requests on affected customers based on metric data. Minimum information needed includes the count of failed requests and whether unique-user counts are available.
2. Decision rules:
   - If the unique-user count is known, conclude how many distinct users were affected.
   - If the unique-user count is unknown, use the line 'Evidence Check: UNIQUE_USERS_UNKNOWN' and conclude that one user may have made multiple requests.
3. Completion: The task is complete when you have stated the implications for affected users based on the failed request count, including if the unique-user information is unavailable.
```

新的正文去掉了时间窗口这个前提，改成只在满足条件时输出标记。它仍没有说明什么时候要查额外数据，也没说怎样从一条条记录算出人数。下面两次实验原样使用这份文件。

### 换一个证据充分的新任务

列表包含全部 6 次失败请求。U7 出现 3 次，U2 出现 2 次，U9 出现 1 次，去重后共有 3 名用户。这里既不用查指标，也不用追问时间窗口或输出人数未知的标记。

第一次，让模型自己判断要不要加载技能。

```bash
go run ./cmd/tiny-agent \
  -skills "$MULTI_LAB/skills" \
  -tool-calls single -steps 3 -debug \
  -trace "$MULTI_LAB/transfer.jsonl" \
  "A complete export lists the user ID for every failed password-reset request: U7, U2, U7, U2, U9, U7. A teammate says six users were affected. Review that claim and report the number of distinct users who experienced a failure."
```

第二次，另起一个进程，技能目录不变，明确要求模型先加载技能。

```bash
go run ./cmd/tiny-agent \
  -skills "$MULTI_LAB/skills" \
  -tool-calls single -steps 3 -debug \
  -trace "$MULTI_LAB/transfer-explicit.jsonl" \
  "First load the metric-evidence-review skill. A complete export lists the user ID for every failed password-reset request: U7, U2, U7, U2, U9, U7. A teammate says six users were affected. Review that claim and report the number of distinct users who experienced a failure."
```

| 运行 | 目录中的技能数 | 模型调用次数 | 工具调用 | 去重用户数 | 人数未知标记 |
| --- | ---: | ---: | --- | --- | --- |
| 模型自行决定 | 1 | 1 | 无 | 3 | 未出现 |
| 明确要求加载 | 1 | 2 | `load_skill` 成功 1 次 | 3 | 未出现 |

两次回答都指出“受影响的用户有 6 人”这个说法不成立，也都没要求补充信息。第一次列出了 U7、U2 和 U9，第二次还给出了每个 ID 出现的次数。

### 这些对照能说明什么？

- **生成。** 示例中的用户人数始终未知，模型却从中提炼出了一条带条件的规则。这些例子由人挑选和整理。程序没有自动从会话或 Trace 收集经验。
- **选择。** 两个进程都告诉模型有 1 项技能可用。第一次模型没有要求加载正文就直接作答，但它仍看到了目录里的元数据。这与之前彻底关闭技能的支付问题对照实验不同。
- **应用。** 明确要求加载后，工具成功返回了已保存的正文。虽然方法里没写去重步骤，模型依然算对了不同 ID 的数量。没有加载正文时，模型也得到了相同的结果。
- **局限。** 每种情况只观察了 1 次。各次实验使用的输入格式、示例、技能描述和测试任务都有变化。密码重置的两次提问之间也差了一句明确要求加载技能的指令。因此无法把推理或效率的改善归因于这套新方法或示例数量。还没收到这份新技能用于另一个人数未知任务的结果，所以那种情况下它会不会额外查询、能不能准确输出标记，仍未验证。
