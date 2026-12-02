# Tiny Agent

## Designing a Tiny Agent from Scratch

> Building an AI agent is not just an AI problem. It is a systems engineering problem.

从后端工程师的视角，用 Go 从零探索如何构建可靠、可控、可扩展的 Agent Harness。这里是一个长期工程实验室：代码、研究笔记和系列文章在同一个 Git Repository 中逐步演进。

## 项目原则

- 不依赖现成的 Agent Framework，从实际问题出发理解每个组件。
- 每篇文章对应一个经过验证、可以运行的代码版本，使用 Git Tag 保留阶段快照。
- 先提出问题、研究和设计，再实现、验证与写作。
- 架构随需求演进，避免提前引入抽象或未来模块。
- 优先使用确定性代码；仅在需要语义理解和推理时引入 LLM。
- LLM 提出决策，Harness 控制执行与权限边界。重要架构决策先讨论，再记录和实现。

## 当前状态

第一篇 Agent Loop 的 Go 实现与英文文章已提交至开发分支，已完成两次本地真实 API 实验，作者确认本地 Go 验证通过，尚未发布版本标签。

本机初始化使用 Go 1.26.1；模块的 Go 版本要求见 [go.mod](go.mod)。

## 目录

```text
cmd/tiny-agent/    CLI 入口
internal/agent/   Agent Loop
internal/llm/     LLM API 适配
internal/tool/    工具接口与注册
articles/         系列文章
workshops/        配套动手实验
docs/             架构、资料、问题与设计决策
examples/         随实现加入可运行示例
```

第一阶段使用固定的只读演示工具，其他模块仍未实现。

## 研究与写作

每篇文章遵循 Question → Research → Design → Implementation → Writing → Publish。用户负责提出问题和做出设计决策；AI 辅助调研、验证假设、实现代码与整理表达。

- [项目交接记录](docs/handoff.md)
- [技术讨论索引](docs/research/README.md)
- [规格说明](docs/specs/README.md)
- [设计决策](docs/decisions/README.md)
- [系列路线图](ROADMAP.md)
- [第一篇文章](articles/01-agent-loop.md)
- [Workshop 01：运行与探索 Agent Loop](workshops/01-agent-loop.md)
- [研究资料](docs/references.md)
- [开放问题](docs/questions.md)
- [架构边界](docs/architecture.md)
- [开发与写作约定](AGENTS.md)

发布时为验证通过的提交创建对应标签。未来读者可用 `git checkout v0.1.0` 回到 Agent Loop 阶段；该标签对应的运行方式由该版本 README 记录。初始化阶段不创建标签，不自动推送或发布。

`docs/questions.md` 是持续维护的 Research Backlog。研究笔记保留讨论、假设与验证计划；只有用户确认的决策才记录为已采纳。文章采用 Problem → Naive Implementation → Limitations → Design Alternatives → Implementation → Experiments & Tests → Trade-offs → References 的结构。

## Run Part 1

```bash
export OPENAI_MODEL=your-tool-capable-model
# Supply OPENAI_API_KEY securely in your environment.
go run ./cmd/tiny-agent -steps 8 -timeout 60s 'Investigate demo-42 and its related metric.'
go test ./...
go vet ./...
```

The sample records are synthetic. Two local live API experiments are documented in [Part 1](articles/01-agent-loop.md); local Go validation was confirmed by the project author. For step-by-step setup, experiments and troubleshooting, follow [Workshop 01](workshops/01-agent-loop.md).
