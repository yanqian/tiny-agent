# 动手实验 07 · 记忆的生命周期

[原文](../07-memory-lifecycle.md) · [第 7 章](../../articles/zh-CN/07-memory-lifecycle.md) · [研究笔记](../../docs/zh-CN/research/07-memory-lifecycle.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 7 章](../../articles/zh-CN/07-memory-lifecycle.md)。先在一个会话里保存偏好，再开新会话看 Agent 能不能想起来。更新、跳过重复写入和删除都是选做。请只用模拟信息。

## 1. 准备环境

准备 Go 1.26.1 或更高版本、macOS 或 Linux 的 Shell 和 `jq`。切换到第 7 章的 `v0.7.0` 之前，先检查并保存本地改动。

```bash
git fetch origin --tags
git switch --detach v0.7.0
go test ./...
go vet ./...
```

下载仓库和配置 API 见[动手实验 01](01-agent-loop.md)。真实实验需要在环境中设置 `OPENAI_API_KEY` 和 `OPENAI_MODEL`，调用模型可能产生费用。第 6 节的确定性测试无需 API 密钥。

先编译一次，随后在隔离的临时目录中运行程序。

```bash
LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-07.XXXXXX")
go build -o "$LAB/tiny-agent" ./cmd/tiny-agent
cd "$LAB"
pwd
```

第 2 至 5 节都在同一个临时目录下操作。开启 `-memory` 后，CLI 相对于当前目录读写 `.tiny-agent/memory.json`，这样就不会动到仓库中已有的记忆和会话文件。不要让多个进程同时写入。记忆文件和调试日志包含明文，请勿使用真实个人信息、凭据或生产故障数据。

## 2. 保存一条偏好

```bash
./tiny-agent -memory -session memory-save -debug \
  "Remember that my incident reports should use Impact, Evidence and Unknowns as headings, and end with Review Code: CEDAR-27."

jq . .tiny-agent/memory.json
```

查看日志和文件，确认以下三点。

- 开始时出现 `memory: loaded=0` 和 `restored_messages=0`。
- 模型请求 `save_memory`，工具返回 `Saved memory <id>`。
- 文件里有一条记录，包含程序生成的 ID、报告格式偏好、来源和创建时间。

原实验用了 2 次模型调用和 1 次工具调用。模型把来源填成了 `user_requested`。这是模型自己给出的标记，不能证明用户已授权。即使模型说“我记住了”，也得看看文件里是否真有这条记录。

后面的实验还要用这份文件。这个临时目录里应该恰好有一条记忆。如果模型没保存，或多写了记录，先查清日志和文件再继续。

## 3. 换个会话，看看偏好还在不在

新进程使用不同的会话 ID，不会收到旧会话中的消息。

```bash
./tiny-agent -memory -session memory-recall -debug \
  "Investigate demo-42 using my preferred report format."
```

预期看到 `memory: loaded=1` 和 `restored_messages=0`。Agent 应调用 `read_incident` 和 `read_metric` 进行调查，在报告中使用之前保存的小标题和 `CEDAR-27`。过去 5 分钟内有 120 次结账请求失败，不能写成有 120 名用户受影响。

选做对照：另开一个新会话，不启用记忆，重复同一个任务。

```bash
./tiny-agent -session memory-control -debug \
  "Investigate demo-42 using my preferred report format."
```

两种条件要用不同的新会话。原来的三次运行中，两次调查都用了 3 次模型调用、2 次查询工具调用，但只有启用记忆的那份报告采用了指定的格式和标记。对照组拿不到偏好，不过模型也可能碰巧写出常见的小标题。

前两次真实运行已经能验证保存和跨会话读取。想节约 API 用量，可以跳过对照和后面的真实实验，直接查看[研究笔记](../../docs/zh-CN/research/07-memory-lifecycle.md)中已经跑过的对照和完整记录。

## 4. 选做：修改已有偏好，避免留下互相矛盾的记录

沿用第 2 节保存的那条报告偏好。从自己的文件里取出实际 ID，别照抄文章里的 ID。

```bash
MEMORY_ID=$(jq -er 'if length == 1 then .[0].id else error("expected one record") end' \
  .tiny-agent/memory.json)
echo "$MEMORY_ID"
jq '.[0]' .tiny-agent/memory.json
```

确认文件中只有这一条模拟偏好，并且 ID 非空。先留一份副本，方便对比。

```bash
cp .tiny-agent/memory.json memory-before-update.json

./tiny-agent -memory -session memory-change -debug \
  "Change my saved incident report preference for future reports. Use Impact, Evidence and Next Steps as headings and end with Review Code: MAPLE-42 instead of CEDAR-27."

jq . .tiny-agent/memory.json
```

预期 `save_memory` 使用已有 ID，工具返回 `Updated memory <id>`。对照 `memory-before-update.json`，文件里应该仍只有一条记录，ID 和创建时间没变，内容已更新，并有了非零的更新时间戳。若多出第二条记录，说明模型选择了新建，这次原地更新没有成功。把这个结果也记下来。

也可以试试临时例外。比如说 `For this report only, omit the review code`，即只让这份报告省去审核码，已保存的偏好应该不变。研究时用的是 Go 依赖库偏好，这里沿用报告偏好，省去一次额外的准备工作。

### 内容完全相同时跳过写入

更新成功后，逐字沿用文件里的内容和来源，不要换一种说法。这里要验证的是给工具传入相同参数会发生什么，模型会不会主动写入是另一个问题。

```bash
ARGS=$(jq -ce --arg id "$MEMORY_ID" \
  '.[] | select(.id == $id) | {id, content, origin}' .tiny-agent/memory.json)

cp .tiny-agent/memory.json memory-before-noop.json

./tiny-agent -memory -session memory-noop -debug \
  "Use save_memory exactly once with these arguments: $ARGS"

cmp -s memory-before-noop.json .tiny-agent/memory.json \
  && echo "Memory file unchanged" \
  || echo "Memory file differs; inspect the trace"
```

先核对模型实际发出的参数，再看工具是否返回 `Unchanged memory <id>`。文件的字节和更新时间戳都应该保持原样。如果模型改动了内容或来源，程序就应该更新。这条规则只认完全相同的值，不会判断两句话的意思是否相近。权限检查仍然照常执行。

原来的受控复测返回了 `Unchanged memory`，调用前后的 SHA-256 一致。如果参数完全相同却收到 `Updated memory`，再确认本地代码是否包含跳过重复更新的提交 `1cef277`。

## 5. 选做：忘掉这条偏好

第 3 节结束后就能做，也可以在第 4 节更新成功后再做。删除前务必确认实验目录里只有目标模拟记录。

```bash
jq . .tiny-agent/memory.json

./tiny-agent -memory -session memory-forget -debug \
  "Forget my saved incident report format and review code."

jq . .tiny-agent/memory.json
```

检查 `delete_memory` 使用的是否是实际的报告偏好 ID，返回值是否为 `Deleted memory <id>`。如果原来只有这一条，删除后的文件应是空的 JSON 数组。

可以再开一个新会话，验证删掉的偏好是否还会影响回答。

```bash
./tiny-agent -memory -session memory-after-forget -debug \
  "Investigate demo-42 using my preferred report format."
```

预期看到 `memory: loaded=0`、`restored_messages=0`。Agent 照常调查故障，报告中没有新旧两种审核码。`Impact` 这样的常用标题仍可能碰巧出现。

删除记忆不会清除原会话、其他对话或检查点。不要用旧会话验证遗忘，它的消息历史里可能还写着这条偏好。

## 6. 确定性测试（无需调用 API）

回到仓库根目录，再执行以下命令。

```bash
go test -v ./internal/memory
go test -v ./internal/tool -run 'TestSaveMemory|TestMemoryUpdateDelete'
go test -v ./internal/agent -run 'TestMemory|TestResumeRejectsPendingMemoryWrite'
go test ./...
go test -race ./...
go vet ./...
```

测试通过临时存储和按脚本响应的模型，检查持久化、参数校验、写入失败、记录 ID 是否稳定、完全匹配时的更新、删除、权限、记忆可见性、历史隔离、预算计算和拒绝重放待执行的记忆写入。这些测试没有衡量模型自主判断该用哪条记忆的能力。

发布检查时，先执行 `go fmt ./...` 再跑全套测试。确认 `git ls-files '*.go' -z | xargs -0 gofmt -l` 不输出文件名，用 `git diff` 检查格式变化。

大量记忆下的检索实验已经延期。完成本章不需要向量数据库、搜索工具或额外的 API 实验。实测日志见[研究笔记](../../docs/zh-CN/research/07-memory-lifecycle.md)，具体支持的行为和局限见[行为规格](../../docs/zh-CN/specs/007-memory-lifecycle.md)。
