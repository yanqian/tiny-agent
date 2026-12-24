# 动手实验 02 · 工具系统

[原文](../02-tool-system.md) · [第 2 章](../../articles/zh-CN/02-tool-system.md) · [研究笔记](../../docs/zh-CN/research/02-tool-system.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 2 章](../../articles/zh-CN/02-tool-system.md)。主实验只做一组 A/B 对照，调用真实模型完成两次任务。其余实验可以选做。

## 1. 准备环境并运行测试

使用 Go 1.26.1 或更高版本。切换版本前先保存本地改动。

```bash
git fetch origin
git switch main
git pull --ff-only
go test -v ./...
go vet ./...
```

当时合并前的评审用的是 `part-02-tool-system` 分支。按[动手实验 01](01-agent-loop.md) 安全设置 API 密钥，把 `OPENAI_MODEL` 设为账号可用且支持工具调用的模型。检查两个环境变量时不要打印密钥。

```bash
echo "$OPENAI_MODEL"
test -n "$OPENAI_API_KEY" && echo "API key set"
```

实验数据均为模拟数据。真实 API 调用可能产生费用，调试输出会包含工具的原始参数和返回结果。

## 2. 主实验：只改工具契约

把同一个请求跑两遍。命令里明确指定每个选项，这样即使 CLI 的默认配置变了，也能按原来的条件比较。

```bash
for variant in baseline documented; do
  echo "=== $variant ==="
  go run ./cmd/tiny-agent -debug \
    -tool-contract "$variant" -tool-result text \
    -recovery-policy baseline -tool-calls multiple \
    "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
done
```

看 `read_metric` 收到了什么参数，模型有没有等故障记录返回再查指标。调查成功时，报告应指出 5 分钟内有 120 次请求失败，受影响的用户数未知。

最初的六次实验中，使用原版说明（`baseline`）时，3 次都没完成任务。补充说明后（`documented`），3 次都完成了。你的结果可能不同。做一组对照可以看懂机制，不能据此估算成功率。

## 3. 不调用真实模型，看看工具运行时做了什么

阅读 [runtime.go](../../internal/tool/runtime.go)、[demo.go](../../internal/tool/demo.go) 和 [result.go](../../internal/tool/result.go)。

```bash
go test -v ./internal/tool
go test -v ./internal/agent
```

看看什么样的注册会被拒绝、参数在哪里校验、工具未注册时怎么办，以及错误和取消怎样处理。查不到指标时，模型能收到一条工具结果。收到取消信号时，程序会结束运行。这些测试不用 API 密钥。

## 4. 试试默认配置

```bash
go run ./cmd/tiny-agent -debug \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

默认组合是 `documented / structured / baseline / multiple`。核对查到的指标值和报告中的未知人数。退出码为零也可能漏掉关键信息。

## 选做：继续比较

[进阶实验](02-tool-system-advanced.md)列出了完整的对照命令，包含重复试验、出错后的恢复指导和每轮工具调用数量限制。[研究笔记](../../docs/zh-CN/research/02-tool-system.md)记录了全部 32 次任务的结果和局限。完成本章不需要跑完这些实验。
