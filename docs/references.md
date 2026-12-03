# 研究资料

此文件记录实际阅读过的来源及其证据。当前尚未完成源码调研。

## 待调研线索

| 项目 | 关注方向 | 状态 |
| --- | --- | --- |
| Pi | Agent Loop、消息投递与中断 | 待确认准确仓库与版本，未阅读 |
| OpenClaw | Memory 生命周期、权限边界 | 待确认准确仓库与版本，未阅读 |
| Hermes | Memory、Skills 与会话管理 | 待确认准确仓库与版本，未阅读 |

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

- [Project Context Handoff](handoff.md)：用户于 2026-12-01 提供的历史讨论交接。用于恢复研究背景，不作为 Hermes、OpenClaw 或 Pi 的实现证据。
- [技术讨论整理](research/README.md)：按主题标记假设、设计倾向与待验证项。

交接称此前有过框架研究；原始官方链接、版本和源码证据尚未导入本仓库。上表的“未阅读”指本仓库尚未记录可核查的阅读证据，不否定用户此前的研究经历。

## Part 2 — Function calling

- [OpenAI Function calling guide](https://developers.openai.com/api/docs/guides/function-calling#parallel-function-calling)，官方文档，2026-12-03 阅读；Parallel function calling 章节说明 `parallel_tool_calls=false` 将单轮函数调用限制为零或一个。用于 Phase 2E 的 API 请求约束。文档不代表所有兼容供应商均支持此参数，实际模型行为仍需实验验证。

## Part 3 — Context management

- [OpenAI Chat Completions API reference](https://developers.openai.com/api/reference/python/resources/chat/subresources/completions/methods/create), read 2026-12-03; response examples include model, usage.prompt_tokens, usage.completion_tokens and usage.prompt_tokens_details.cached_tokens. Provider usage is observed after the request; it is not a preflight estimate.
- [tiktoken-go/tokenizer package documentation, v0.8.1](https://pkg.go.dev/github.com/tiktoken-go/tokenizer@v0.8.1), read 2026-12-03; Codec.Count, Get and ForModel, o200k_base and cl100k_base, embedded vocabulary. Candidate only; no module download or execution verified.
