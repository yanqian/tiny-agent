# 动手实验 06 · 会话与状态管理

[原文](../06-session-state-management.md) · [第 6 章](../../articles/zh-CN/06-session-state-management.md) · [研究笔记](../../docs/zh-CN/research/06-session-state-management.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 6 章](../../articles/zh-CN/06-session-state-management.md)。先试试在新进程里接着聊，再恢复一次用完预算的任务。选做部分会中断一次只读查询，并在写工单前后分别模拟崩溃。全部数据和工具操作都是模拟的。

## 1. 准备环境

需要 Go 1.26.1 或更高版本、macOS 或 Linux 的 Shell，以及用来查看 JSON 的 `jq`。切换版本前先保存本地改动。

```bash
git fetch origin --tags
git switch --detach v0.6.0
go test ./...
go vet ./...
```

第 6 章的实现保存在 `v0.6.0`。首次下载仓库和配置 API 的步骤见[动手实验 01](01-agent-loop.md)。在环境里设置 `OPENAI_API_KEY` 和 `OPENAI_MODEL`。真实请求可能产生费用。

先编译一次，然后到新建的临时目录里运行可执行文件。

```bash
LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-06.XXXXXX")
go build -o "$LAB/tiny-agent" ./cmd/tiny-agent
cd "$LAB"
pwd
```

**第 2 至 5 节都在同一个临时目录里做。** CLI 会在当前工作目录下新建 `.tiny-agent/`，用不到仓库里已有的文件。恢复期间别换目录，也别删除或编辑已保存的状态。不要让另一个进程同时访问同一次运行、同一个会话或同一份工单文件。文件和调试日志会以明文保存消息、参数及工具结果，只用可信的模拟数据。

真实模型可能按不同的顺序调用工具，也可能给出不同的回答。恢复前先查看实际日志和检查点。第 6 节的确定性测试无需 API 密钥。

## 2. 换个进程，接着上次的对话往下聊

```bash
./tiny-agent -session workshop-06 -tool-calls single -debug \
  "Investigate demo-42. First read the incident, then read its related metric. Report how many requests failed."

./tiny-agent -session workshop-06 -debug \
  "How many requests failed? Answer using only the earlier conversation, without calling tools."

jq '{id, message_count: (.history | length)}' \
  .tiny-agent/sessions/workshop-06.json
```

原实验里，第一个进程调用了 2 次工具、3 次模型，保存了 6 条消息。第二个进程恢复了这 6 条消息，没有调用工具就答出了过去 5 分钟有 120 次结账请求失败，最后共保存 8 条消息。注意指标统计的是请求次数，受影响的用户数仍然未知。

换个会话 ID，或者去掉会话参数，做一组对照。

```bash
./tiny-agent -session workshop-fresh -debug \
  "How many requests failed? Answer using only the earlier conversation, without calling tools."
```

看看日志里是否有 `restored_messages=0`。对照组的历史里不该有这项指标的数据。即使回答看起来正确，也可能是模型猜中的，所以还要核对恢复的消息条数。

## 3. 用完预算后恢复原任务

启动一个新会话，只给两次模型调用额度。

```bash
./tiny-agent -checkpoint -session workshop-budget -steps 2 -tool-calls single -debug \
  "Read incident demo-42 first. Then read the metric named in the incident in a separate tool call. Report both results."
```

如果模型先请求 `read_incident`，再请求 `read_metric`，第二次模型调用就用完了全部预算。CLI 这时报错退出，指标查询还没执行。

从这次的检查点日志复制实际的 Run ID，替换下面的占位符。不要沿用文章或之前实验中的 ID。

```bash
BUDGET_RUN='REPLACE_WITH_RUN_ID'
BUDGET_CP=".tiny-agent/checkpoints/$BUDGET_RUN.json"
jq '{ID, Status, Phase, ModelKind, CurrentTask, last_message: .History[-1]}' "$BUDGET_CP"
test ! -e .tiny-agent/sessions/workshop-budget.json && echo "Session not committed"
```

**先确认检查点满足实验条件。** 运行状态为 `failed`，主模型停在 `model_returned`，还有一条待处理的指标查询，模型调用已用 2/2 次。在 `History` 里应该能看到故障记录的返回结果，以及尚未收到结果的指标查询。如果模型提前答完，或请求工具的顺序不同，就换个新会话 ID 重试，核对时使用新会话对应的文件。

明确给原任务追加额度。

```bash
./tiny-agent -resume "$BUDGET_RUN" -extra-steps 2 -tool-calls single -debug
jq '{ID, Status, Phase, CurrentTask}' "$BUDGET_CP"
jq '{id, message_count: (.history | length)}' \
  .tiny-agent/sessions/workshop-budget.json
```

对照恢复前后的日志，检查以下几点。

- Run ID 和 Task ID 都没变。
- 恢复后先执行等待中的 `read_metric`，工具调用 ID 与检查点里一致。此前没有先调用模型或重查 `read_incident`。
- 预算上限从 2 次变成 4 次，已用次数仍是 2。原实验只多调用了一次模型，任务完成时已用 3/4 次。
- 最终状态为 `completed`，这时会话文件才保存下来。

不追加额度，就无法从这个检查点继续。恢复时不接受新的用户输入，也不能同时使用 `-session`、`-steps` 或 `-interactive`。

## 4. 选做：恢复一次被中断的只读查询

启动一次新运行，不关联会话。我们给工具加一段延迟，方便在“工具执行中”的检查点写完后中断它。

```bash
./tiny-agent -checkpoint -tool-delay 15s -timeout 180s -tool-calls single -debug \
  "Read incident demo-42 first. Then read the metric named in the incident in a separate tool call. Report both results."
```

先等故障查询完成。日志出现 `phase=tool_executing`，随后打印 `tool: read_metric` 时，趁指标查询还在等待、尚未返回结果，按 Ctrl-C。等进程完全退出再继续。这里是程序配合取消，第 5 节则会让进程突然退出。

使用刚刚被中断的那次运行的实际 ID。

```bash
READ_RUN='REPLACE_WITH_RUN_ID'
READ_CP=".tiny-agent/checkpoints/$READ_RUN.json"
jq '{ID, Status, Phase, ToolCallID, CurrentTask, last_message: .History[-1]}' "$READ_CP"
```

确认阶段为 `tool_executing`，第一条没有结果的调用是指标查询，并且原预算还够再调用模型。正常取消通常会记下 `cancelled`。如果进程在保存最终状态前就停了，文件里也可能留着 `running`，不能据此认定进程仍在运行。如果延迟已经结束或阶段不对，请重新启动一次实验，别强行从不支持的阶段恢复。

```bash
./tiny-agent -resume "$READ_RUN" -tool-calls single -debug
jq '{ID, Status, CurrentTask}' "$READ_CP"
```

工具运行时应重新检查权限，再执行原来的指标查询。原实验复用了此前读到的故障记录，只执行了这次查询，又调了一次主模型（2/8 → 3/8）。在真实系统中，稍后重读可能得到不同的数据。

再试着恢复刚刚已经完成的运行。

```bash
./tiny-agent -resume "$READ_RUN" -debug
```

预期程序拒绝恢复，不会执行任何工具。

## 5. 选做：用幂等键恢复一次外部写入

需要显式启用的 `create_ticket` 把工单写进 `.tiny-agent/tickets.json`，与检查点分开保存。这里用单个写入进程模拟支持幂等的工单服务，没有接入真实工单系统。两组练习做完前，请留在同一个目录并保持工单文件完好。

### A. 写入工单前退出

```bash
./tiny-agent -checkpoint -ticket-demo -ticket-crash before-write -debug \
  "Use create_ticket exactly once with title 'Phase 6E before-write'."
echo "exit status: $?"
```

预期退出码为 2，并打印 `ticket demo: abrupt exit before ticket write`。最新检查点应处于 `running / tool_executing`，包含工具调用 ID 和非空的幂等键。

```bash
BEFORE_RUN='REPLACE_WITH_RUN_ID'
BEFORE_CP=".tiny-agent/checkpoints/$BEFORE_RUN.json"
jq '{ID, Status, Phase, ToolCallID, IdempotencyKey, CurrentTask}' "$BEFORE_CP"
BEFORE_KEY=$(jq -er '.IdempotencyKey | select(type == "string" and length > 0)' "$BEFORE_CP")

if [ -f .tiny-agent/tickets.json ]; then
  jq --arg key "$BEFORE_KEY" '.[$key]' .tiny-agent/tickets.json
else
  echo "Ticket store does not exist"
fi
```

在全新的实验目录里，工单文件此时应该还不存在。如果已有文件，里面应该查不到这个键。去掉故障注入参数，恢复原调用。

```bash
./tiny-agent -resume "$BEFORE_RUN" -ticket-demo -debug
jq --arg key "$BEFORE_KEY" '.[$key]' .tiny-agent/tickets.json
jq '{ID, Status, CurrentTask}' "$BEFORE_CP"
```

从日志确认，恢复时沿用了相同的工具调用 ID 和幂等键，补建了工单并完成原来的运行。工具返回的工单 ID 应与文件中一致。原实验中，模型调用从 1/8 次增加到 2/8 次。

### B. 工单已写入，工具结果还没记下来时退出

```bash
./tiny-agent -checkpoint -ticket-demo -ticket-crash after-write -debug \
  "Use create_ticket exactly once with title 'Phase 6E after-write'."
echo "exit status: $?"
```

预期退出码为 2，并打印 `ticket demo: abrupt exit after ticket write, before observation`。检查点仍停在 `tool_executing`，但这次工单已经写入。

```bash
AFTER_RUN='REPLACE_WITH_RUN_ID'
AFTER_CP=".tiny-agent/checkpoints/$AFTER_RUN.json"
jq '{ID, Status, Phase, ToolCallID, IdempotencyKey, CurrentTask}' "$AFTER_CP"
AFTER_KEY=$(jq -er '.IdempotencyKey | select(type == "string" and length > 0)' "$AFTER_CP")
jq --arg key "$AFTER_KEY" '.[$key]' .tiny-agent/tickets.json
jq 'length' .tiny-agent/tickets.json
cp .tiny-agent/tickets.json tickets-before-resume.json
```

继续之前先确认记录存在，标题也对。记下工单 ID，保留文件副本。

```bash
./tiny-agent -resume "$AFTER_RUN" -ticket-demo -debug
jq --arg key "$AFTER_KEY" '.[$key]' .tiny-agent/tickets.json
jq 'length' .tiny-agent/tickets.json
cmp -s tickets-before-resume.json .tiny-agent/tickets.json \
  && echo "Ticket store unchanged" \
  || echo "Ticket store differs; inspect the trace"
jq '{ID, Status, CurrentTask}' "$AFTER_CP"
```

恢复后，键和工单 ID 应沿用原值，工单数量和文件字节都不变。再调用一次模型，任务就能完成。在全新目录里依次成功做完这两次实验，应该有两张工单。可用 `cmp` 逐字节比较文件，在 macOS 上也可像原实验那样用 `shasum -a 256` 对比哈希。

两次退出时，检查点里都没有工单调用的返回结果。Harness 无从判断写入是否已经发生。它只管用原来的键重试，由工单服务判断该新建工单，还是返回之前的工单。

模型如果又提出一次新的调用，请求会分到一个新键。发现文件变了，先看日志里是不是多了一次调用。幂等键只能关联同一次调用的重试，无法识别两个请求是否出于同一意图，也不保证工具只执行一次。恢复时要保留原始键、参数和服务端认定这个键有效的范围。

## 6. 确定性测试

现在切回仓库根目录执行测试。测试用按脚本响应的模型或模拟存储，无需 API 凭据。

```bash
go test -v ./internal/session ./internal/checkpoint
go test -v ./internal/agent -run 'TestSession|TestCheckpoint|TestResume|TestValidateRecovery'
go test -v ./internal/tool -run 'TestTicketDemoIdempotency|TestKeyedRuntimeRechecksPermission|TestRuntimeRejectsKeyForOrdinaryTool'
go test ./...
go test -race ./...
go vet ./...
```

测试覆盖快照读写与隔离、检查点的写入顺序和保存失败、恢复预算和未完成的批量调用、重新检查当前权限，以及拒绝无效或不支持的恢复。工单部分还覆盖写入前后按键恢复、原键丢失和同一个键对应不同工单参数的情况。

发布前还要在测试前执行 `go fmt ./...`，再确认 `git ls-files '*.go' -z | xargs -0 gofmt -l` 没有打印文件名。用 `git diff` 检查格式变化。是否在某个提交上通过了全套检查，要看实际运行记录。

真实实验、原始证据和当时待验证的项目见[研究笔记](../../docs/zh-CN/research/06-session-state-management.md)。支持哪些恢复阶段、有哪些限制，见[行为规格](../../docs/zh-CN/specs/006-session-state-management.md)。
