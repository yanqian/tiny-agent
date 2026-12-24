# 002 — Tool system defaults and boundaries

[简体中文](../zh-CN/decisions/002-tool-system.md)

Status: adopted; combined-default smoke test and code-identical PR CI passed; tag pending.

Use documented contracts and structured error observations by default; retain baseline recovery and multiple tool calls. Single-call generation is opt-in. Keep all comparison variants. The 32 observed tasks support improved documentation and show a workload-dependent call-generation trade-off; they do not establish universal success or prove general reliability. The final combined-default smoke test also completed successfully. Structured failures improve explicit attribution but did not produce recovery. Do not add automatic retry, DAG scheduling or completion enforcement in Part 2. See [research](../research/02-tool-system.md).