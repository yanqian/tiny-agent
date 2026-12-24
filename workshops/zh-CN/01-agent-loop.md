# 动手实验 01 · 跑一遍 Agent 循环

[原文](../01-agent-loop.md) · [第 1 章](../../articles/zh-CN/01-agent-loop.md) · [研究笔记](../../docs/zh-CN/research/01-agent-loop.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 1 章 · Agent 循环](../../articles/zh-CN/01-agent-loop.md)。

不用改一行 Go 代码，我们就能跟着日志看模型怎样调用工具。先跑一次故障调查，再试试预算用完、超时或工具出错时，循环会停在哪里。

## 0. 准备工作

- 安装 Git 和 Go 1.26.1 或更高版本，版本要求见 [go.mod](../../go.mod)。
- 准备一个终端。下文命令使用 macOS 或 Linux 的 Shell。
- 只有调用真实模型才需要 OpenAI API 密钥，以及账号有权使用、支持 Chat Completions 函数调用的模型。API 请求可能产生费用。
- 实验中的故障记录和指标都是模拟数据。

## 1. 获取代码

如果还没下载仓库，执行下面的命令。

```bash
git clone https://github.com/yanqian/tiny-agent.git
cd tiny-agent
git switch --detach v0.1.0
go version
```

如果已经有本地仓库，先保存手头的改动，再切换版本。

```bash
git status
git fetch origin --tags
git switch --detach v0.1.0
```

`v0.1.0` 保留了第 1 章当时的实现。切到标签后 Git 提示 `detached HEAD` 属正常现象。如果想用后来改进过的代码格式和 CI 配置，可以切到 `main`。要复现实验，请切回标签。

## 2. 不用 API 密钥，先验证循环

```bash
go test -v ./...
go vet ./...
```

[agent_test.go](../../internal/agent/agent_test.go) 里的六个测试让模型按脚本返回预设结果，不访问 API。看 `agent` 包是否通过即可。没写测试的包可能显示 `[no test files]`，这很正常。

如果只想检查预算耗尽时的行为，运行这个测试。

```bash
go test -v ./internal/agent -run '^TestBudgetSkipsFinalTool$'
```

测试会确认，剩余预算不够再调一次模型时，程序不会执行模型刚请求的工具。接着测试完整的反馈过程。

```bash
go test -v ./internal/agent -run '^TestLoop$'
```

这个测试检查后续模型调用能否收到与原请求一一对应的工具结果。真实模型会不会选对工具，还要另外观察。

## 3. 配置真实模型

用平时的安全环境或密钥管理器设置 `OPENAI_API_KEY`。也可以在交互式终端里执行下面的命令。输入时密钥不会显示在屏幕上，也不会随命令写入历史记录。

```bash
printf 'OpenAI API key: '
IFS= read -r -s OPENAI_API_KEY
printf '\n'
export OPENAI_API_KEY
export OPENAI_MODEL="your-tool-capable-model"
```

把模型占位符换成你的 API 账号可用的模型 ID。不要把密钥提交到仓库或截进图片。ChatGPT 订阅与 API 分开计费。

用下面的命令检查环境变量是否已设置，避免打印密钥。

```bash
test -n "$OPENAI_API_KEY" && echo "API key is set"
printf 'Model: %s\n' "$OPENAI_MODEL"
go run ./cmd/tiny-agent -h
```

命令行选项要放在提示词前面。默认最多调用 8 次模型，整次运行限时 60 秒。`-debug` 会打印工具的原始参数、调用 ID 和返回结果，只在数据不敏感时开启。

## 4. 练习 A：直接回答

```bash
go run ./cmd/tiny-agent -debug "What does HTTP 500 mean?"
```

如果模型直接作答，你可能会看到这样的输出。这里只演示格式。

```text
step 1: model
step 1: tool calls=0
HTTP 500 means ...
```

看看日志中是否只有一次模型调用，工具执行次数为零。CLI 依然把工具提供给了模型，这条路径和后面调用工具的路径共用同一个循环。

## 5. 练习 B：调用一次工具

```bash
go run ./cmd/tiny-agent -debug "Read incident demo-42 and summarize it."
```

典型的执行过程如下。

```text
step 1: model
step 1: tool calls=1
tool: read_incident
  ...
step 2: model
step 2: tool calls=0
...
```

核对参数和工具结果。故障 ID 应该是 `demo-42`。工具会告诉模型，部分用户的结账请求失败，受影响人数未知，关联指标是 `checkout_errors`。看看最终回答有没有用上这条记录。

## 6. 练习 C：只说明调查目标（文章中的实验 A）

```bash
go run ./cmd/tiny-agent -debug "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

文章记录的那次运行中，模型在同一条回复里请求了两个工具，把 `demo-42` 当作指标名。它收到 `error: metric not found` 后就给出了最终回答，前后一共调用了两次模型。

你可能得到不同的结果。成功时，看模型是否先查到了正确的指标名再使用它。失败时，记下实际参数和工具结果。保留真实表现，不必为了复现文章里的失败去改程序。

读日志时，留意四个问题。

- 两个调用是同一条回复里生成的，还是分两轮生成的？
- 第二个工具收到的指标名对吗？
- 工具出错后，模型有没有尝试补救？
- 最终回答满足了用户的要求吗？

## 7. 练习 D：把依赖关系说清楚（文章中的实验 B）

```bash
go run ./cmd/tiny-agent -debug \
  "First call read_incident for demo-42. Wait for its result. Then extract the related metric name from the result and call read_metric. Finally, report the impact and unknowns."
```

文章里那次成功的调查按以下顺序执行。

```text
step 1: model
step 1: tool calls=1
tool: read_incident
  arguments={"id":"demo-42"}
  observation=... Related metric: checkout_errors.

step 2: model
step 2: tool calls=1
tool: read_metric
  arguments={"name":"checkout_errors"}
  observation=120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count.

step 3: model
step 3: tool calls=0
```

这里节选了文章里的执行记录，CLI 还会打印带引号的字符串和调用 ID。模型也可能选择别的路径。

判断任务是否完成，先看报告有没有说清楚三件事：结账请求失败、5 分钟内有 120 次失败请求、受影响的用户数未知。不能把请求次数当成人数。

两次实验用的是同一份 Go 代码。这一次，用户在提示词里写出了部分执行计划。后面我们会研究怎样让用户省去这一步。

## 8. 练习 E：循环会在什么情况下停止？

### 模型调用预算

```bash
go run ./cmd/tiny-agent -debug -steps 1 "Use the read_incident tool to read demo-42."
```

如果模型请求工具，预期会看到 `model call budget exhausted`，进程以非零状态码退出，工具没有执行。如果模型直接给出答案，程序也可以正常结束。要确定地验证预算规则，请看第 2 节的单元测试。

### 超时

```bash
go run ./cmd/tiny-agent -debug -timeout 1ms "Investigate demo-42."
```

实际调用通常会报超时错误，报错文字和时机会有差异。超时限制的是 Agent 的运行时间，`go run` 编译程序的时间不算在内。

### 取消

发起一次普通的真实调查，运行中按 Ctrl+C。取消需要程序配合。如果按键前任务已经完成，就没有可取消的工作了。

### 工具执行失败

```bash
go run ./cmd/tiny-agent -debug "Use read_incident to look up the incident demo-99 and explain the result."
```

工具收到这个 ID 会返回 `error: incident not found`。程序把错误作为工具结果交回模型，既不自动重试，也不因此终止整次运行。观察模型下一步会怎么做。

## 9. 记录实验结果

对比时固定模型和代码版本，记下模型 ID、提交号、提示词和实际输出。即使输入完全一样，模型的表现也可能不同。

```bash
git rev-parse --short HEAD
printf 'Model: %s\n' "$OPENAI_MODEL"
```

| 练习 | 模型调用次数 | 工具执行次数 | 工具错误次数 | 任务结果 |
| --- | --- | --- | --- | --- |
| A · 直接回答 | | | | |
| B · 单次工具调用 | | | | |
| C · 只给调查目标 | | | | |
| D · 明确依赖关系 | | | | |
| E · 执行边界 | | | | |

可选练习：把 C 和 D 各做几次，比较实际结果。一次成功还不足以说明表现稳定。每次真实调用都可能产生 API 费用。

## 10. 常见问题

| 现象 | 检查方法 |
| --- | --- |
| 找不到标签 | 执行 `git fetch origin --tags`，再按第 1 节切换版本。 |
| Go 版本不匹配 | 对照 `go version` 和 `go.mod`。 |
| `set OPENAI_API_KEY and OPENAI_MODEL` | 检查两个环境变量是否都已设置，超时值是否为正数。 |
| `model HTTP status 401` | 检查密钥、账号或项目的访问权限，确认密钥适用于 OpenAI 端点。 |
| `model HTTP status 403` 或 `404` | 检查项目权限和模型 ID。 |
| `model HTTP status 429` | 检查 API 速率限制、用量上限和计费状态。 |
| 看不到工具调用详情 | 把 `-debug` 放在提示词之前。 |
| `metric not found` | 检查指标名。示例里应传 `checkout_errors`，传 `demo-42` 会失败。 |
| `model call budget exhausted` | 先查执行记录，确认值得继续调用模型时再增加 `-steps`。 |

本章的模型适配器只显示 HTTP 状态码，省略了服务端的详细错误正文。遇到 401，可以单独检查身份验证，且不打印密钥。

```bash
curl -sS -o /dev/null -w 'HTTP %{http_code}\n' \
  https://api.openai.com/v1/models \
  -H "Authorization: Bearer $OPENAI_API_KEY"
```

能获取模型列表，也不代表账号能调用列表中的每个模型。服务端的报错可能含凭据信息，分享前务必脱敏。

## 11. 回顾

- 有些任务调用一次模型就能完成。
- 工具返回结果会进入消息历史，供模型下一轮使用。
- 同一条回复中生成的工具请求，参数已经定了。按顺序执行工具也无法自动解决它们之间的数据依赖。
- 控制执行上限和处理错误是 Harness 的职责。
- 循环正常结束，任务仍有可能没做完。
- 单元测试能验证确定的程序行为，真实实验能观察模型的选择，两者互相补充。

设计思路见[第 1 章](../../articles/zh-CN/01-agent-loop.md)，实现见[核心循环](../../internal/agent/agent.go)。

下一次[动手实验](02-tool-system.md)会继续追查工具依赖和出错后的恢复问题。
