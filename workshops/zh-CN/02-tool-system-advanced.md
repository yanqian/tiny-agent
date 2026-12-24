# 动手实验 02 · 工具系统进阶实验

[原文](../02-tool-system-advanced.md) · [第 2 章](../../articles/zh-CN/02-tool-system.md) · [动手实验](02-tool-system.md) · [研究笔记](../../docs/zh-CN/research/02-tool-system.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 2 章](../../articles/zh-CN/02-tool-system.md)。本页复现四组探索性对照实验，以及发布候选版本的最终冒烟测试。

## 0. 准备环境

使用 Go 1.26.1 或更高版本，切换分支前先保存本地改动。

```bash
git fetch origin
git switch main
git pull --ff-only
```

当时合并前的评审使用 `part-02-tool-system` 分支。上面的命令会切到当前 `main`。如需对照第 2 章发布时的实现，请使用 `v0.2.0`。

按[动手实验 01](01-agent-loop.md) 的方式安全配置 `OPENAI_API_KEY` 和 `OPENAI_MODEL`。不要分享凭据。所有记录都是模拟数据，调用真实模型可能产生费用。

## 1. 验证实现

```bash
go fmt ./...
go test -v ./...
go vet ./...
go run ./cmd/tiny-agent -h
```

把 `-tool-contract` 放在提示词之前，选择原版说明 `baseline` 或补充过的说明 `documented`。CLI 默认使用 `documented`。复现历史实验时，两组都要明确指定选项。测试应能确认两个版本只有工具描述不同。

## 2. 实验 A：原版工具契约

```bash
go run ./cmd/tiny-agent -debug -tool-contract baseline -tool-result text -recovery-policy baseline -tool-calls multiple \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

记录实际执行过程。第 1 章中，模型曾在同一条回复里发起有先后依赖的调用，导致查询失败。你这次也可能成功。

## 3. 实验 B：补充工具说明

```bash
go run ./cmd/tiny-agent -debug -tool-contract documented -tool-result text -recovery-policy baseline -tool-calls multiple \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

模型和执行上限都保持不变，只改工具描述。模型有没有先拿到 `checkout_errors` 再请求查询？如果第一次没查到，它会改正吗？

## 4. 重复实验并记录结果

两种配置各做几次，交替运行 A 和 B，减小顺序带来的影响。记下模型 ID、代码提交号和已知的配置。每次用相同提示词。一次成功说明不了整体可靠性是否提高。

判断完成与否，看报告有没有说明结账请求失败、查到最近 5 分钟有 120 次请求失败，并明确指出受影响人数未知。不能把请求次数当成人数。

| 配置 | 轮次 | 模型调用 | 工具调用 | 工具错误 | 查到指标了吗 | 任务完成了吗 |
| --- | --- | --- | --- | --- | --- | --- |
| A | 1 | | | | | |
| B | 1 | | | | | |
| A | 2 | | | | | |
| B | 2 | | | | | |
| A | 3 | | | | | |
| B | 3 | | | | | |

成功和失败都要记。调试输出包含原始参数和工具返回结果，只用非敏感数据。[第 2 章第 2 节](../../articles/zh-CN/02-tool-system.md#2-工具契约让模型知道-api-怎么用)记录了作者的六次实验，你的结果可能不同。

## 5. 想一想

如果补充说明有效，原先少了什么信息？如果两组都失败，问题出在契约、模型的判断，还是有些规则应该由 Harness 强制执行？

这轮对照里先别改系统提示词、执行策略或结果格式。它们要分别做实验。

## 6. 工具运行时重构后的回归检查

契约实验之后，注册和分发逻辑移到了独立的工具运行时。本节不用新加参数，也不用调用 API。

```bash
go test -v ./internal/tool -run '^TestRuntime'
go test -v ./internal/agent
go test ./...
go vet ./...
```

对照 [runtime.go](../../internal/tool/runtime.go) 和 [agent.go](../../internal/agent/agent.go)，确认工具未注册或参数无效时，模型仍能收到结果；取消会终止运行；结果中的调用 ID 仍由 Agent 负责关联。也可以再跑一次实验 B 做冒烟测试。单凭模型表现不同，无法断定重构引入了回归。这一步不计作一组新的真实模型对照实验。

## 7. 阶段 2C：对比错误信息的格式

做真实对照前，拉取开发分支最新代码，执行 `go fmt ./...`、`go test -v ./...` 和 `go vet ./...`，然后记录模型和提交号。

```bash
printf 'Model: %s\n' "$OPENAI_MODEL"
git rev-parse HEAD
```

两组都用原版契约。此前实验中，它曾让模型填错指标名。这样我们就有机会观察模型如何补救，不用特意把工具改坏。

```bash
for i in 1 2 3; do
  for format in text structured; do
    echo "=== Trial $i: $format ==="
    go run ./cmd/tiny-agent -debug -tool-contract baseline \
      -tool-result "$format" -recovery-policy baseline -tool-calls multiple \
      "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
  done
done
```

`text` 沿用原来的文本错误，`structured` 增加状态、工具名、原始参数和明确的错误码。成功时两者的返回结果完全一样。程序不自动重试。

| 格式 | 轮次 | 查询失败了吗 | 说对了哪个请求出错吗 | 改正后查到了吗 | 任务完成了吗 | 模型调用 |
| --- | --- | --- | --- | --- | --- | --- |
| text | 1 | | | | | |
| structured | 1 | | | | | |
| text | 2 | | | | | |
| structured | 2 | | | | | |
| text | 3 | | | | | |
| structured | 3 | | | | | |

看最终回答或后续动作，判断模型是否找对了出错的请求。查询 `demo-42` 失败，不能说明 `checkout_errors` 不存在。只有后续用 `checkout_errors` 调用 `read_metric` 并成功才算恢复。第一次就成功的任务计入任务完成率，计算恢复率时要排除。只对模拟数据保留原始日志。作者的八次运行见[详细实验记录](../../docs/zh-CN/research/02-tool-system-experiments.md)。两种格式都没让模型成功补查，但在重复的三组对照中，结构化错误帮助模型辨认出了真正失败的请求。你的结果可能不同。

## 8. 阶段 2D：比较是否提供恢复指导

沿用上一节的模型，能用 `gpt-4o-mini` 就继续用它。工具描述和错误格式也保持不变。

```bash
git pull --ff-only
go fmt ./...
go test -v ./...
go vet ./...
printf 'Model: %s\n' "$OPENAI_MODEL"
git rev-parse HEAD
for i in 1 2 3; do
  for policy in baseline guided; do
    echo "=== Trial $i: $policy ==="
    go run ./cmd/tiny-agent -debug -tool-contract baseline \
      -tool-result structured -recovery-policy "$policy" -tool-calls multiple \
      "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
  done
done
```

| 策略 | 轮次 | 查询失败了吗 | 改正后查到了吗 | 任务完成了吗 | 模型调用 | 工具调用 |
| --- | --- | --- | --- | --- | --- | --- |
| baseline | 1 | | | | | |
| guided | 1 | | | | | |
| baseline | 2 | | | | | |
| guided | 2 | | | | | |
| baseline | 3 | | | | | |
| guided | 3 | | | | | |

先查错、再改正并成功，才算恢复。第一次就查对了，单独记作避免了错误，恢复一栏填 `N/A`。如果出错后模型直接结束，看看它能否指出哪个请求失败了。任务完成标准沿用契约实验。脚本化测试能验证配置和循环行为，真实模型是否遵循指导要看实验。作者的六次运行见[详细实验记录](../../docs/zh-CN/research/02-tool-system-experiments.md)。原策略有一次没出错就完成了任务，两种策略都没有从查询失败中恢复。你的结果可能不同。

## 9. 阶段 2E：每轮允许一次还是多次工具调用？

继续使用同一个模型。运行格式检查、测试和 `go vet`，记下模型和代码版本。`multiple` 省略服务商的并行选项，`single` 发送 `parallel_tool_calls=false`。两种模式下，Go 程序都按顺序执行处理函数。

```bash
git pull --ff-only
go fmt ./...
go test -v ./...
go vet ./...
printf 'Model: %s\n' "$OPENAI_MODEL"
git rev-parse HEAD
for workload in dependent independent; do
  if [ "$workload" = dependent ]; then
    prompt="Investigate demo-42. Report the impact and unknowns. Look up its related metric."
  else
    prompt="Independently retrieve incident demo-42 and metric checkout_errors. Report both results and distinguish request count from affected-user count."
  fi
  for i in 1 2 3; do
    for mode in multiple single; do
      echo "=== $workload / Trial $i: $mode ==="
      go run ./cmd/tiny-agent -debug -tool-contract baseline \
        -tool-result structured -recovery-policy baseline \
        -tool-calls "$mode" "$prompt"
    done
  done
done
```

以下命令会执行 12 次真实任务，可能产生 API 费用。两类任务分开比较。完成任务需要拿到两份模拟数据，并说明 5 分钟内有 120 次失败请求，受影响人数未知。记录单条回复里最多有几次工具调用、模型与工具各调用多少次、错误次数和最终结果。服务商拒绝参数或违反调用限制，都算执行失败。独立任务的提示词直接给出了两个查询键，所以它衡量的是合并调用的效率，无需推断依赖关系。12 次运行见[详细实验记录](../../docs/zh-CN/research/02-tool-system-experiments.md)。

## 10. 用最终默认配置做一次冒烟测试

```bash
go fmt ./...
go test -v ./...
go vet ./...
gofmt -l .
go run ./cmd/tiny-agent -h
go run ./cmd/tiny-agent -debug "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

默认组合是 `documented / structured / baseline / multiple`。确认两个工具都查到结果，报告给出 5 分钟内 120 次请求失败，并指出受影响人数未知。记录遇到的失败。每个选项单独测过，还得把它们放在一起验证。要用当前代码复现第 1 章的行为，明确选择 `baseline / text / baseline / multiple`。当时的源码保存在 `v0.1.0`。
