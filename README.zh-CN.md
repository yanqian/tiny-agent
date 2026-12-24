# Tiny Agent

**从零设计 Tiny Agent**

[![Go checks](https://github.com/yanqian/tiny-agent/actions/workflows/go-checks.yml/badge.svg?branch=main)](https://github.com/yanqian/tiny-agent/actions/workflows/go-checks.yml)
[![Go 1.26.1+](https://img.shields.io/badge/Go-1.26.1%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Latest version — v0.10.0](https://img.shields.io/badge/Latest%20version-v0.10.0-blue)](https://github.com/yanqian/tiny-agent/tree/v0.10.0)

> 模型可以决定下一步做什么。谁来执行、何时停下、失败后怎么恢复，都是系统工程问题。

我们用 Go 从头搭建一个能调用工具的 Agent，每次只解决一个实际遇到的问题。负责组织模型调用、执行工具、控制预算和权限的这层程序，通常称为 Agent Harness。

[English](README.md) · [十章文章](articles/zh-CN/README.md) · [按章查找实验和研究资料](docs/zh-CN/README.md)

## 这个项目做什么？

Tiny Agent 是一个学习项目，离生产级框架还有距离。我们从最小实现开始，通过实验找出局限，再决定需要增加哪些机制。整个过程不依赖现成的 Agent 框架。

十章均已完成。每章都有文章、可运行的代码、动手实验和对应的 Git 标签。

**第 1 章**从一次模型调用开始，把它扩展成有上限的循环，加入工具调用、内存中的消息历史、取消机制和确定性测试。两次真实 API 实验说明，循环正常结束时，任务仍有可能没做完。

**第 2 章**把工具当作提供给模型的 API，将工具定义和执行分开，加入工具运行时和有明确类型的错误。正文比较两种工具契约，研究笔记记录了 32 次探索性 API 任务。

**第 3 章**把完整历史和本次发给模型的上下文分开，设置输入预算，比较滑动窗口和滚动压缩。成功和失败的运行记录都保留了下来。

**第 4 章**加入交互式命令行、新指令和后续任务各自的队列，以及在安全位置中断和切换任务的机制。六次实际演示包括压缩期间收到新指令，以及运行中遇到的预算冲突。

**第 5 章**分别检查工具和具体操作的权限，引入人工审批、限定范围的授权和撤销。通过 11 组真实实验和确定性安全测试，观察权限检查能拦住什么，还有哪些局限。

**第 6 章**分开保存已完成的对话和运行中的进度。在关键操作前后保存检查点，支持从部分中断位置恢复。我们用模拟工单服务验证幂等键怎样避免重复写入，并保留了实际使用的本地 JSON 文件和恢复记录。

**第 7 章**用一个小型本地存储跨会话读取记忆，沿用工具机制更新和删除记录。内容与来源完全相同时跳过写入。按需检索留待后续研究，实验、最终回归和 CI 结果均已归档。

**第 8 章**按需加载技能说明。显式开启学习后，Agent 可以通过现有工具运行时把方法保存为新技能。四次真实运行暴露了一次多余的指标查询和输出格式偏差。技能文件仍由人维护。

**第 9 章**复用 Agent 循环，让子 Agent 独立完成任务，支持同步委派和限制并发规模的批量委派。子任务消耗父任务的预算，结果保留原始工具证据。研究记录包括首次多余的查询、成功复测和批量实验。

**第 10 章**按需记录结构化执行事件，测试两种持久化失败情形，再从正确性、指令遵循和效率三个角度复评历史任务。主要实验无需付费调用模型。

![第 10 章发布时的 Tiny Agent 架构](articles/zh-CN/assets/10-current-architecture.svg)

## 按章阅读与实践

| 章节 | 主题 | 文章 | 动手实验 | 代码版本 |
| --- | --- | --- | --- | --- |
| 01 | Agent 循环 | [阅读](articles/zh-CN/01-agent-loop.md) | [动手试试](workshops/zh-CN/01-agent-loop.md) | [v0.1.0](https://github.com/yanqian/tiny-agent/tree/v0.1.0) |
| 02 | 工具系统 | [阅读](articles/zh-CN/02-tool-system.md) | [动手试试](workshops/zh-CN/02-tool-system.md) | [v0.2.0](https://github.com/yanqian/tiny-agent/tree/v0.2.0) |
| 03 | 上下文管理 | [阅读](articles/zh-CN/03-context-management.md) | [动手试试](workshops/zh-CN/03-context-management.md) | [v0.3.0](https://github.com/yanqian/tiny-agent/tree/v0.3.0) |
| 04 | 运行中的引导与中断 | [阅读](articles/zh-CN/04-steering-interruptions.md) | [动手试试](workshops/zh-CN/04-steering-interruptions.md) | [v0.4.0](https://github.com/yanqian/tiny-agent/tree/v0.4.0) |
| 05 | 权限与安全 | [阅读](articles/zh-CN/05-permission-security.md) | [动手试试](workshops/zh-CN/05-permission-security.md) | [v0.5.0](https://github.com/yanqian/tiny-agent/tree/v0.5.0) |
| 06 | 会话与状态管理 | [阅读](articles/zh-CN/06-session-state-management.md) | [动手试试](workshops/zh-CN/06-session-state-management.md) | [v0.6.0](https://github.com/yanqian/tiny-agent/tree/v0.6.0) |
| 07 | 记忆的生命周期 | [阅读](articles/zh-CN/07-memory-lifecycle.md) | [动手试试](workshops/zh-CN/07-memory-lifecycle.md) | [v0.7.0](https://github.com/yanqian/tiny-agent/tree/v0.7.0) |
| 08 | 技能与学习 | [阅读](articles/zh-CN/08-skills-learning.md) | [动手试试](workshops/zh-CN/08-skills-learning.md) | [v0.8.0](https://github.com/yanqian/tiny-agent/tree/v0.8.0) |
| 09 | 子 Agent 与任务委派 | [阅读](articles/zh-CN/09-subagents-delegation.md) | [动手试试](workshops/zh-CN/09-subagents-delegation.md) | [v0.9.0](https://github.com/yanqian/tiny-agent/tree/v0.9.0) |
| 10 | 可靠性与可观测性 | [阅读](articles/zh-CN/10-reliability-observability.md) | [动手试试](workshops/zh-CN/10-reliability-observability.md) | [v0.10.0](https://github.com/yanqian/tiny-agent/tree/v0.10.0) |

[路线图](ROADMAP.md)记录各阶段完成了什么。[待研究问题](docs/questions.md)列出仍需探索的方向，后续是否实现取决于实际需要。

## 快速开始

安装 Git 和 Go 1.26.1 或更新版本。要做真实模型实验，还需要 OpenAI API 密钥，以及一个支持 Chat Completions 函数调用的模型。

克隆仓库，切换到第 10 章发布时的代码。

```bash
git clone https://github.com/yanqian/tiny-agent.git
cd tiny-agent
git switch --detach v0.10.0
```

以下测试和静态检查无需 API 密钥。

```bash
go test -v ./...
go vet ./...
```

如果要实际调用模型，请通过环境变量安全地提供 `OPENAI_API_KEY`，把 `OPENAI_MODEL` 设为你有权使用且支持工具调用的模型。配置步骤见[第 1 章实验](workshops/zh-CN/01-agent-loop.md)。先试一个不需要工具的问题。

```bash
go run ./cmd/tiny-agent "What does HTTP 500 mean?"
```

再试一次需要调用工具的故障调查。

```bash
go run ./cmd/tiny-agent -debug \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

故障记录和指标都是模拟数据。真实模型的行为可能变化，API 调用可能产生费用。`-debug` 会打印原始工具参数和返回结果，请只用非敏感数据。

[第 2 章实验](workshops/zh-CN/02-tool-system.md)介绍如何对比工具契约，也说明了默认配置。

要复现某一章，请按上表切换到对应的版本标签。`main` 可能已包含后续修改。切换到旧标签后，本地看到的是当时的文档，可以在浏览器里保留这份中文指南。

## 动手实验怎么用

每章都给出命令、预期行为、真实运行记录、排错方法和进一步思考的问题。

建议从[第 1 章](workshops/zh-CN/01-agent-loop.md)开始，比较直接回答、单次工具调用和有依赖关系的多次调用，再试试预算耗尽、超时、取消和工具失败。之后可按上表选题。[第 2 章进阶实验](workshops/zh-CN/02-tool-system-advanced.md)可以选做。[第 10 章](workshops/zh-CN/10-reliability-observability.md)可以直接用已有的执行记录练习分析。

## 设计原则

- 先用最简单的实现把问题暴露出来。
- 确实需要时再引入抽象。
- 语义判断交给模型，执行和控制优先用确定性的代码。
- 由程序限制执行次数、决定能否调用工具并分发请求。
- 保留真实实验中的失败案例，从中找出局限。
- 研究要深入，文章要易懂。正文聚焦核心问题，完整实验留在研究笔记中。
- 分别判断程序是否按设计运行、Agent 是否把任务做好。

## 项目结构

```text
tiny-agent/
├── cmd/tiny-agent/      命令行入口
├── internal/
│   ├── agent/           Agent 循环与测试
│   ├── llm/             模型接口和 API 适配器
│   ├── tool/            工具契约、运行时和处理函数
│   ├── contextmanager/  上下文选择和滚动压缩
│   ├── permission/      权限策略、审批接口与授权生命周期
│   ├── session/         用 JSON 保存已完成的对话
│   ├── checkpoint/      用 JSON 保存运行状态快照
│   ├── memory/          持久化的本地记忆
│   ├── skill/           技能目录和仅支持新建的文件存储
│   └── trace/           可选的结构化执行事件
├── skills/              手写的示例技能
├── articles/            技术文章与 SVG 插图
├── workshops/           动手实验
├── docs/                研究笔记、行为规格和设计决策
├── examples/            为后续示例预留
├── .github/workflows/   持续集成检查
├── AGENTS.md            开发与协作约定
└── ROADMAP.md           系列路线图
```

## 开发与测试

开发时请使用 `main` 或单独的开发分支。历史标签用于复现当时的行为。

```bash
go fmt ./...
go test ./...
go vet ./...
```

GitHub Actions 在向 `main` 推送和提交拉取请求时检查格式、运行测试并做静态分析。开发约定见 [AGENTS.md](AGENTS.md)。

## 研究与参考

- [待研究的工程问题](docs/questions.md)
- [研究笔记和配套资料](docs/zh-CN/README.md)
- [架构和职责边界](docs/zh-CN/architecture.md)
- [行为规格](docs/specs/README.md)
- [设计决策](docs/decisions/README.md)
- [参考资料](docs/zh-CN/references.md)
- [项目背景](docs/zh-CN/handoff.md)
