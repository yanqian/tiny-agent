# 研究资料与证据

[原文](../references.md) · [配套资料](README.md)

这里记录读过的资料、证据位置和结论适用的范围。外部项目的源码调研尚未完成。

## 待调研线索

| 项目 | 关注方向 | 状态 |
| --- | --- | --- |
| Pi | Agent 循环、消息投递与中断 | 待确认准确仓库与版本，未阅读 |
| OpenClaw | 记忆的生命周期、权限边界 | 待确认准确仓库与版本，未阅读 |
| Hermes | 记忆、技能与会话管理 | 待确认准确仓库与版本，未阅读 |

这些只是研究线索，不代表已验证其实现。

## 来源记录模板

- 名称与链接：
- 类型：源码 / 官方文档 / 论文 / 其他
- 阅读日期：
- 版本或 commit：
- 对应问题或文章：
- 证据位置：文件、符号或文档章节
- 已观察到的行为：
- 推断与适用限制：
- 对 Tiny Agent 的启发：

## 已接收的讨论材料

- [项目交接记录](handoff.md)：用户于 2026-12-01 提供的历史讨论，用于了解项目背景。它无法证明 Hermes、OpenClaw 或 Pi 具体是怎么实现的。
- [技术讨论整理](../research/README.md)：按主题标记假设、设计倾向与待验证项。

交接称此前有过框架研究；原始官方链接、版本和源码证据尚未导入本仓库。上表的“未阅读”指本仓库尚未记录可核查的阅读证据，不否定用户此前的研究经历。

## 第 2 章 · 函数调用

- [OpenAI 函数调用指南](https://developers.openai.com/api/docs/guides/function-calling#parallel-function-calling)，2026-12-03 阅读。官方文档中关于并行函数调用的一节说明，`parallel_tool_calls=false` 把一轮内的函数调用限制为零次或一次。阶段 2E 用这个选项约束 API 请求。其他兼容服务是否支持这个参数、模型实际会怎么做，还要验证。

## 第 3 章 · 上下文管理

- [OpenAI Chat Completions API 参考](https://developers.openai.com/api/reference/python/resources/chat/subresources/completions/methods/create)，2026-12-03 阅读。响应示例包含 `model`、`usage.prompt_tokens`、`usage.completion_tokens` 和 `usage.prompt_tokens_details.cached_tokens`。这些数字在请求结束后才拿得到，不能用来预估这次请求能否放得下。
- [tiktoken-go/tokenizer v0.8.1 包文档](https://pkg.go.dev/github.com/tiktoken-go/tokenizer@v0.8.1)，2026-12-03 阅读。查看了 `Codec.Count`、`Get`、`ForModel`，以及 `o200k_base`、`cl100k_base` 和内嵌词表。当时还在选型，尚未验证模块下载和运行。

## 第 6 章 · 外部写入的恢复

- [AWS Builders’ Library：如何用幂等 API 安全重试](https://aws.amazon.com/builders-library/making-retries-safe-with-idempotent-APIs/)，2026-12-18 阅读了这篇官方工程文章的部分内容。重点是客户端提供请求标识、服务端以原子方式记录标识并执行数据变更，以及“同一客户端请求 ID，不同意图”一节。服务端负责去重，不能因为标识相同就接受不同参数。没有研究特定版本的源码。
- [Stripe API：幂等请求](https://docs.stripe.com/api/idempotent_requests)，2026-12-18 阅读。按当时的官方文档，API v1 保存首次执行的状态码和响应正文，重复使用键时比较参数。键至少保留 24 小时后可能被清理。API v2 的重试语义不同。这些保证只适用于对应的服务和版本。Tiny Agent 用本地持久化的模拟服务做实验，没有请求 Stripe。


## 第 8 章 · 技能与学习

- [Agent Skills 概览](https://agentskills.io/home)，2026-12-22 阅读。参考了目录格式、元数据和按需提供详细说明的方式。资料只涉及格式，无法据此推断某个 Harness 的具体实现。Tiny Agent 只支持文件头元数据中的少数字段和写法。

## 第 9 章 · 子 Agent 与任务委派

- 2026-12-22 阅读 Tiny Agent 开发版本 `fb961722ee51868282781145b21e52524cc5c2e2` 的源码，重点是[委派工具](../../internal/tool/delegate.go)、[子循环与预算结算](../../internal/agent/delegate.go)、[批量委派测试](../../internal/agent/delegate_batch_test.go)和[分词器的并发同步](../../internal/llm/tokenizer.go)。这些代码说明本项目怎样实现委派，未与外部框架做对比。
- [第 9 章真实运行记录与作者报告的 Go 验证结果](research/09-subagents-delegation.md)。记录了首次同步委派偏离预期的情况、加入结构化证据后的复测，以及两个子任务的批量执行。没有做延迟或 token 成本对比。
