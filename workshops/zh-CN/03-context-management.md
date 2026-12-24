# 动手实验 03 · 上下文管理

[原文](../03-context-management.md) · [第 3 章](../../articles/zh-CN/03-context-management.md) · [研究笔记](../../docs/zh-CN/research/03-context-management.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 3 章](../../articles/zh-CN/03-context-management.md)。同一项任务用三种策略各跑一次，比较它们保留了什么、付出了什么代价。真实模型的输出可能不同。

## 1. 准备环境并运行确定性测试

使用 Go 1.26.1 或更高版本，切换版本前先保存本地改动。

```bash
git fetch origin --tags
git switch --detach v0.3.0
go mod download
go test ./...
go vet ./...
```

`v0.3.0` 对应第 3 章当时的实现。按[动手实验 01](01-agent-loop.md) 配置 API 密钥。将 `OPENAI_MODEL` 设为账号可用且支持工具调用的模型。原实验使用 `gpt-4o-mini-2024-07-18`。要估算 token 数，分词器还得支持你选的模型。

故障和指标都是模拟数据。真实调用可能产生费用。调试模式会打印工具的原始输入、返回结果和摘要。

## 2. 对比三种策略

```bash
prompt="Investigate demo-42. Report the impact and unknowns. Look up its related metric."

go run ./cmd/tiny-agent -context-budget 0 -trace-estimate -trace-usage -debug "$prompt"

go run ./cmd/tiny-agent -context-budget 325 -compact=false -trace-estimate -trace-usage -debug "$prompt"

go run ./cmd/tiny-agent -context-budget 325 -compact=true -trace-estimate -trace-usage -debug "$prompt"
```

先发送完整历史，再试滑动窗口，最后开启摘要压缩。先前实验中，完整历史的估算值为 339 个 token，所以这里故意把预算收紧到 325。判断有没有超预算，要看去掉关联 ID 后按字段估算的值。注意区分原始历史有多长和本次实际选中了多少条消息。统计总用量时，别漏掉生成摘要的辅助调用。预算不足或回答不完整都值得记录，这些结果本身并不说明测试程序出错。

完整的回答应说明部分用户的结账请求失败，受影响人数未知，关联指标 `checkout_errors` 显示 5 分钟内有 120 次请求失败。120 是请求次数，不能当作用户数。只看退出码为零无法判断任务是否完成。

## 3. 从代码检查确定的行为

```bash
go test -v ./internal/contextmanager
go test -v ./internal/agent
```

阅读 [group.go](../../internal/contextmanager/group.go)、[manager.go](../../internal/contextmanager/manager.go) 和 [compact.go](../../internal/contextmanager/compact.go)。检查交互组有没有被拆开、最新一组是否保留、原始历史是否保持不变、滚动摘要记录的位置怎样前移，以及超出预算时返回什么错误。主调用和辅助调用共用模型调用额度。

## 选做：再收紧预算

```bash
go run ./cmd/tiny-agent -context-budget 310 -compact=true -trace-estimate -trace-usage -debug "$prompt"
```

原实验中，即使压缩后仍预计需要 319 个 token，Agent 因此返回预算错误。程序不会自动重试，也不会悄悄截掉一部分输入。估算方法和三种策略的完整对比见[研究笔记](../../docs/zh-CN/research/03-context-management.md)。
