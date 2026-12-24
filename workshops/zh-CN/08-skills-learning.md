# 动手实验 08 · 技能与学习

[原文](../08-skills-learning.md) · [第 8 章](../../articles/zh-CN/08-skills-learning.md) · [研究笔记](../../docs/zh-CN/research/08-skills-learning.md) · [配套资料](../../docs/zh-CN/README.md)

配套文章：[第 8 章](../../articles/zh-CN/08-skills-learning.md)。让 Agent 在一个进程里总结出一套方法，换个进程再把它用在另一项任务上。最初的两次技能发现实验放在选做部分。只用模拟数据。

## 1. 准备环境

使用 Go 1.26.1 或更高版本和 macOS 或 Linux 的 Shell。先检查并保存本地改动，再切到已发布的 `v0.8.0`。

```bash
git fetch origin --tags
git switch --detach v0.8.0
go test ./...
go vet ./...
```

下载仓库和配置 API 见[动手实验 01](01-agent-loop.md)。真实实验需要设置环境变量 `OPENAI_API_KEY` 和 `OPENAI_MODEL`，模型请求可能产生费用。第 5 节无需 API 密钥。

在仓库根目录编译程序，准备独立的实验目录。

```bash
LAB=$(mktemp -d "${TMPDIR:-/tmp}/tiny-agent-08.XXXXXX")
go build -o "$LAB/tiny-agent" ./cmd/tiny-agent
cp -R skills "$LAB/skills"
mkdir "$LAB/learned-skills"
cd "$LAB"
pwd
```

后面的真实实验都在这个目录下做。里面有预置技能的临时副本，还有一个空目录，用来存新学的技能。技能文件和调试日志里不要出现真实凭据、生产故障数据和个人信息。

## 2. 学一项新技能

```bash
./tiny-agent -skills ./learned-skills -learn-skills \
  -tool-calls single -debug \
  "Read checkout_errors and explain what we can and cannot conclude. Save the reusable analysis method as a skill named metric-evidence-review. When unique-user counts cannot be determined, the method should include the line 'Evidence Check: UNIQUE_USERS_UNKNOWN'."

cat ./learned-skills/metric-evidence-review/SKILL.md
```

核对以下内容。

- 启动时显示 `skills: available=0`。
- 指标查询结果显示，过去 5 分钟有 120 次请求失败，无法据此确定用户人数。
- 模型请求 `save_skill`，工具返回 `Saved skill metric-evidence-review; available on next process startup`。
- 新文件包含名称、描述和能复用的做法。看看换一组数据后，这套方法还能不能用。尤其要检查它有没有把这次实验的数字 120 写成固定条件。

原实验如预期用了 3 次模型调用，但最终回答的标记后多了个句号。保留模型生成的文件原样，方便下一次检验它究竟学到了什么。若发现意外内容或敏感数据，先停下来检查，不要继续使用。

工具会拒绝覆盖已有技能。想从头再试，请另建实验目录，别删除已有工作区里的文件。

## 3. 换一项任务复用技能

```bash
./tiny-agent -skills ./learned-skills \
  -tool-calls single -debug \
  "Review this claim: 80 failed payment requests means 80 affected customers."
```

这次不开启学习，也不恢复以前的会话。检查以下三点。

- 启动时显示 `skills: available=1`。
- 模型通过 `load_skill` 加载了刚才生成的那项技能，名称一致。
- 最终回答区分了失败请求次数与受影响的客户人数，最好还能按要求输出保存的标记。

原实验中，模型还尝试查询 `failed_payment_requests`。工具返回了 `METRIC_NOT_FOUND`。模型说明查询失败，随后根据题目给出了正确判断。原本预计调用 2 次模型，实际用了 3 次，标记也没有严格按要求单独成行。遇到这类偏差，照实记录即可，无需一直重跑到路径完全符合预期。

两次核心实验合计调用了 6 次模型。我们看到了模型能按用户要求提炼方法、换个任务再用。它能多稳定地自主学习、能否节省费用，还没有答案。

## 4. 选做：发现手写技能

使用准备阶段复制的预置技能目录，复现最初的两次实验。

```bash
./tiny-agent -skills ./skills -tool-calls single -debug \
  "Investigate incident demo-42."

./tiny-agent -skills ./skills -tool-calls single -debug \
  "What is HTTP 503? Answer in one sentence."
```

原实验的第一个任务发现了两项技能，加载了 `incident-investigation`，读取故障和指标后，输出了以 `Evidence Status: REQUESTS_ONLY` 结尾的报告。共调用 4 次模型。第二个任务与这些技能无关，模型一次就答完了，没有加载技能。

这是两次探索性实验里观察到的选择，无法保证模型每次都选对。

## 5. 确定性测试（无需调用 API）

回到仓库根目录运行以下命令。

```bash
go test -v ./internal/skill
go test -v ./internal/tool -run 'TestLoadSkill|TestSaveSkill'
go test -v ./internal/agent -run 'TestSkill|TestResumeRejectsPendingSkillWrite'
go test ./...
go test -race ./...
go vet ./...
git ls-files '*.go' -z | xargs -0 gofmt -l
```

测试覆盖文件解析、精确查找、只允许新建的持久化规则、权限和参数校验。还会检查技能元数据是否只进入临时请求、上下文预算是否计入这些内容、工具结果是否按常规流程处理、目录快照是否隔离、关闭功能后的行为，以及恢复时是否拒绝重放待写入的技能。按脚本回复的模型可以验证这些机制，无法衡量模型提炼和选择技能的质量。

实验证据和设计局限见[研究笔记](../../docs/zh-CN/research/08-skills-learning.md)与[行为规格](../../docs/zh-CN/specs/008-skills-learning.md)。
