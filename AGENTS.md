# 项目开发与写作约定

## 定位与协作

Tiny Agent 是 Go 工程实验室及配套技术文章系列。用户负责提出问题、思考架构和做出设计决策；AI 辅助调研、验证、实现与表达。重要设计取舍先呈现依据，不能把 AI 的建议写成已经确认的决策。

## 开始工作

- 阅读 README.md、ROADMAP.md、docs/handoff.md 以及本次任务相关的文章和研究笔记。
- 检查 Git 状态，保留已有工作。
- 本项目暂不采用 ai-agent-harness 工作流，不自动引入其脚本或状态文件。

## 实现原则

- 使用 Go，不依赖现成的 Agent Framework。
- 初期采用 CLI、LLM API、Go interface + map 工具注册和 `[]Message` 上下文；具体接口随设计确认。
- 暂不引入持久化、向量数据库或复杂工作流引擎。
- 只实现当前文章需要的功能，不提前建立 memory、permission、steering 等模块。
- 保持代码直接、可读；在实际需求出现后再抽象。
- 优先使用确定性代码解决工程问题，仅在需要语义理解和推理时引入 LLM。LLM 的决策不能绕过 Harness 的控制和权限边界。
- 凭据从本地配置或环境变量读取，不写入源码、文章或 Git。
- 对已实现行为做有意义的验证，优先使用 Go 标准 testing；不为占位目录添加测试。
- 所有 Go 源码统一使用标准 `gofmt` 格式；保留 VS Code 的保存时格式化，不手工维护对齐方式。
- 每次修改 Go 文件后、提交前，必须实际运行 `go fmt ./...`，将格式化结果纳入同一次提交，并运行 `go test ./...` 与 `go vet ./...`。用 `gofmt -l` 确认没有未格式化的 Go 文件；无法执行时明确报告，不声称已验证。
- GitHub Actions 检查格式、测试与静态分析；CI 不自动改写历史或版本标签。

## 研究与写作

- 按 Question → Research → Design → Implementation → Writing → Publish 推进。
- 在 docs/questions.md 记录真实疑问；在 docs/references.md 记录来源、版本和证据位置。
- 区分已验证事实、推断、设计建议和开放问题。未读过的资料不能标为已调研。
- 需要长期保留的设计取舍记入 docs/decisions/，包含问题、选项、决定、原因与后果。
- 在 docs/research/ 整理讨论、来源、假设和验证计划；具体行为规格放在 docs/specs/。未经讨论确认，不把研究倾向写成已采纳决策。
- 重要架构决策先与用户讨论，再记录和实现，不直接跳到完整实现。
- 文章用 Markdown，解释问题、约束与取舍，不只是罗列代码。尽量采用 Problem、Naive Implementation、Limitations、Design Alternatives、Implementation、Experiments & Tests、Trade-offs、References 结构。
- 不将未提供的历史讨论写成事实；需要时先收集原始笔记。

## 版本与外部操作

- 每个文章阶段共享同一份演进代码，通过 Git Tag 对应可运行版本。
- 初始化不创建发布标签，也不声称已有可运行 Agent。
- 只有用户明确要求后才创建提交或标签；推送 GitHub、创建远端仓库、发布文章需要明确授权。
