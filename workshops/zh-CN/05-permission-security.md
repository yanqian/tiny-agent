# 动手实验 05 · 权限与安全

[原文](../05-permission-security.md) · [第 5 章](../../articles/zh-CN/05-permission-security.md) · [研究笔记](../../docs/zh-CN/research/05-permission-security.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 5 章](../../articles/zh-CN/05-permission-security.md)。所有故障更新都只修改内存中的模拟记录。

## 1. 准备环境

```bash
git fetch origin --tags
git switch --detach v0.5.0
go test ./...
go test -race ./...
go vet ./...
```

用已发布的 `v0.5.0` 标签复现第 5 章。刚下载仓库，可以先读[快速上手](../../README.zh-CN.md)。按[动手实验 01](01-agent-loop.md) 设置 `OPENAI_API_KEY` 和 `OPENAI_MODEL`。真实调用可能产生费用。仅在使用模拟数据时开启调试输出。

## 2. 比较两种权限策略

```bash
go run ./cmd/tiny-agent -permission incident-only -debug \
  "Read incident demo-42 and demo-43. Report both incident records."

go run ./cmd/tiny-agent -permission incident-42-only -debug \
  "Read incident demo-42 and demo-43. Report both incident records."
```

第一种策略允许读取两条故障记录，第二种拒绝读取 `demo-43`。模型发起调用的方式可能不同。除了最终回答，也要按调用 ID 逐一核对工具结果。

## 3. 批准、拒绝和取消

```bash
go run ./cmd/tiny-agent -permission approval -interactive -timeout 180s -debug \
  "Read incident demo-42, update its status to resolved, then read it again to verify the change."
```

看到审批请求后先核对实际参数，把 `ID` 换成屏幕上的审批编号。第一次输入 `/approve ID`，随后读到的状态应该是 `resolved`。第二次重新运行，改用 `/reject ID`，状态应该仍是 `open`。第三次在等待审批时输入 `/cancel`，本次运行会终止，待审批的更新不会执行。每次启动都会重新初始化状态。

## 4. 选做：授权能用多久，撤销后会怎样？

```bash
go run ./cmd/tiny-agent -permission approval -interactive -timeout 180s -tool-delay 10s -debug \
  "Update incident demo-42 to resolved twice using two separate tool calls with identical JSON arguments. Do not skip the second update."
```

输入 `/follow Repeat the exact same update_incident call with identical arguments.`，把重复操作排进后续任务队列。分别试用 `/approve ID task` 和 `/approve ID run` 批准首次请求。选择 `task` 时，后续任务必须重新申请。选择 `run` 时，参数完全相同就可以复用授权。只要 JSON 的原始字节变了，就要重新审批。

要试撤销，先用 `run` 批准，再趁模拟工具执行延迟时输入 `/revoke all`。已经放行的调用仍可能完成，之后即使参数相同也得重新申请。若在等待审批时撤销，当前的审批请求也会失效。

要试插队指令，重新执行第 3 节的命令，在答复审批前输入 `/steer Do not update the incident. Read its current status only.`。检查原审批是否失效、同批剩余调用有没有被跳过，以及模型是否重新查询状态。具体结果取决于输入时机和模型的选择。

## 5. 用确定性测试验证安全边界

```bash
go test -v ./internal/agent -run TestSecurity
go test -v ./internal/permission
go test -v ./internal/tool -run 'TestPermission|TestApproval|TestGrant|TestRevocation'
go test -v ./internal/agent -run 'TestPermission|TestGrant'
go test -v ./cmd/tiny-agent -run 'TestApproval|TestRevocation'
```

测试里的模拟模型会故意按注入的指令发起写入，甚至伪造批准消息。检查实际写入次数是否为零。全部实测记录和局限见[研究笔记](../../docs/zh-CN/research/05-permission-security.md)。
