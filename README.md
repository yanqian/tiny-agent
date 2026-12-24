# Tiny Agent

**Designing a Tiny Agent from Scratch**

[![Go checks](https://github.com/yanqian/tiny-agent/actions/workflows/go-checks.yml/badge.svg?branch=main)](https://github.com/yanqian/tiny-agent/actions/workflows/go-checks.yml)
[![Go 1.26.1+](https://img.shields.io/badge/Go-1.26.1%2B-00ADD8?logo=go&logoColor=white)](go.mod)
[![Latest version — v0.10.0](https://img.shields.io/badge/Latest%20version-v0.10.0-blue)](https://github.com/yanqian/tiny-agent/tree/v0.10.0)

> Building an AI agent is not just an AI problem. It is a systems engineering problem.

A hands-on exploration of how AI agent harnesses work, built from scratch in Go, one engineering problem at a time.

[简体中文](README.zh-CN.md) · [中文全十章](articles/zh-CN/README.md)

## What is Tiny Agent?

Tiny Agent is a learning project, not a production-ready agent framework. Rather than starting with an existing agent framework, we build a minimal implementation, observe its behavior, discover its limitations, and evolve the architecture as new engineering problems arise.

All ten parts are complete. Each includes an article, runnable source code, a hands-on workshop, and a Git tag that preserves the corresponding implementation.

Part 1 starts with a single model invocation and evolves it into a bounded agent loop with tool calling, an in-memory message history, cancellation, and deterministic tests. Two real API experiments demonstrate why a working loop alone does not guarantee task completion.

Part 2 treats tools as APIs for an LLM, separates tool definitions from execution, and introduces a concrete runtime and typed errors. The core article focuses on the contract comparison; detailed research preserves 32 exploratory API tasks.

Part 3 separates original history from model context, adds a configurable input estimate budget, and explores sliding window and rolling compaction. The validated implementation includes both successful and unsuccessful live traces.

Part 4 adds explicit steering and follow-up queues, safe-point interruption, task lifecycle transitions and an interactive CLI. Six live demonstrations illustrate the behavior and limitations, including steering with compaction and a dynamic budget conflict.

Part 5 adds tool- and operation-level permission checks, human approval, scoped grants and revocation. Eleven live experiments and deterministic security tests demonstrate the enforcement boundary and its limitations.

Part 6 separates completed conversation history from execution state, adds operation-level checkpoints and bounded resume, and demonstrates invocation-level idempotent recovery using a synthetic ticket store. Actual local JSON records and live recovery traces are archived as research evidence.

Part 7 adds a small local Memory Store for cross-Session recall, update and explicit deletion through existing tools. Exact-match no-op updates avoid unnecessary writes. Retrieval is deferred; real experiments and final regression and CI results are archived as research evidence.

Part 8 introduces on-demand skill instructions and opt-in creation of reusable procedures through the existing Tool Runtime. Four exploratory live runs are recorded, including an unnecessary metric lookup and output-format deviations. Skill lifecycle management remains manual.

Part 9 reuses the Agent Loop for isolated synchronous and bounded concurrent delegation. Child calls consume the parent task's shared budget, and results preserve exact tool evidence. The initial redundant lookup and the successful retest and batch experiment are recorded. Released as v0.9.0.

Part 10 adds opt-in structured execution traces, tests two persistence failure boundaries, and evaluates past tasks using correctness, instruction following and efficiency. The main workshop requires no paid model calls. Released as v0.10.0.

![The latest released architecture of Tiny Agent (Part 10)](articles/assets/10-current-architecture.svg)

## The series

| Part | Topic | Article | Workshop | Version |
| --- | --- | --- | --- | --- |
| 01 | Agent Loop | [Read](articles/01-agent-loop.md) | [Run](workshops/01-agent-loop.md) | [v0.1.0](https://github.com/yanqian/tiny-agent/tree/v0.1.0) |
| 02 | Tool System | [Read](articles/02-tool-system.md) | [Run](workshops/02-tool-system.md) | [v0.2.0](https://github.com/yanqian/tiny-agent/tree/v0.2.0) |
| 03 | Context Management | [Read](articles/03-context-management.md) | [Run](workshops/03-context-management.md) | [v0.3.0](https://github.com/yanqian/tiny-agent/tree/v0.3.0) |
| 04 | Steering & Interruptions | [Read](articles/04-steering-interruptions.md) | [Run](workshops/04-steering-interruptions.md) | [v0.4.0](https://github.com/yanqian/tiny-agent/tree/v0.4.0) |
| 05 | Permission & Security | [Read](articles/05-permission-security.md) | [Run](workshops/05-permission-security.md) | [v0.5.0](https://github.com/yanqian/tiny-agent/tree/v0.5.0) |
| 06 | Session & State Management | [Read](articles/06-session-state-management.md) | [Run](workshops/06-session-state-management.md) | [v0.6.0](https://github.com/yanqian/tiny-agent/tree/v0.6.0) |
| 07 | Memory Lifecycle | [Read](articles/07-memory-lifecycle.md) | [Run](workshops/07-memory-lifecycle.md) | [v0.7.0](https://github.com/yanqian/tiny-agent/tree/v0.7.0) |
| 08 | Skills & Learning | [Read](articles/08-skills-learning.md) | [Run](workshops/08-skills-learning.md) | [v0.8.0](https://github.com/yanqian/tiny-agent/tree/v0.8.0) |
| 09 | Subagents & Delegation | [Read](articles/09-subagents-delegation.md) | [Run](workshops/09-subagents-delegation.md) | [v0.9.0](https://github.com/yanqian/tiny-agent/tree/v0.9.0) |
| 10 | Reliability & Observability | [Read](articles/10-reliability-observability.md) | [Run](workshops/10-reliability-observability.md) | [v0.10.0](https://github.com/yanqian/tiny-agent/tree/v0.10.0) |

See the [roadmap](ROADMAP.md) for completed milestones and the [research backlog](docs/questions.md) for open questions. Future work is exploratory, not a commitment to extend the prototype.

## Quick start

Requirements: Git and Go 1.26.1 or newer. Live exercises additionally require an OpenAI API key and access to a model supporting Chat Completions function calling.

Clone the repository and check out the latest completed version:

```bash
git clone https://github.com/yanqian/tiny-agent.git
cd tiny-agent
git switch --detach v0.10.0
```

Run the deterministic tests without an API key:

```bash
go test -v ./...
go vet ./...
```

For a live run, securely supply OPENAI_API_KEY in your environment and set OPENAI_MODEL to an available tool-capable model. See the [workshop](https://github.com/yanqian/tiny-agent/blob/main/workshops/01-agent-loop.md) for setup instructions.

```bash
go run ./cmd/tiny-agent "What does HTTP 500 mean?"
```

Then try an investigation involving tool calls:

```bash
go run ./cmd/tiny-agent -debug \
  "Investigate demo-42. Report the impact and unknowns. Look up its related metric."
```

The demo tools use synthetic incident and metric records. Live model behavior can vary, and API calls may incur charges. The debug flag prints raw tool arguments and observations; use it only with non-sensitive data.

For Part 2, see [Workshop 02](workshops/02-tool-system.md) for experiments and default configuration.

Use `v0.1.0` for Part 1, `v0.2.0` for Part 2, `v0.3.0` for Part 3, `v0.4.0` for Part 4, `v0.5.0` for Part 5, `v0.6.0` for Part 6, `v0.7.0` for Part 7, `v0.8.0` for Part 8, `v0.9.0` for Part 9 and `v0.10.0` for Part 10. The main branch may include later documentation or development changes. See [Workshop 03](workshops/03-context-management.md) for the three context strategies and [Workshop 04](workshops/04-steering-interruptions.md) for interactive execution. [Workshop 05](workshops/05-permission-security.md) covers permission checks, approvals, grants and revocation. [Workshop 06](workshops/06-session-state-management.md) covers session continuity, checkpoint recovery and keyed side-effect recovery. [Workshop 07](workshops/07-memory-lifecycle.md) explores memory persistence, recall and lifecycle. [Workshop 08](workshops/08-skills-learning.md) covers discovery, on-demand loading and create-only learning. [Workshop 09](workshops/09-subagents-delegation.md) covers isolated and bounded concurrent delegation.

## Hands-on workshops

The workshops complement the articles with commands, expected behavior, actual experiment traces, troubleshooting, and questions to explore.

Start with [Workshop 01 — Run and Explore the Agent Loop](workshops/01-agent-loop.md). It covers direct responses, single tool calls, dependent tool calls, execution budgets, timeout, cancellation, and tool failures. [Workshop 02](workshops/02-tool-system.md) explores tool contracts and runtime behavior; its advanced experiments are optional. [Workshop 03](workshops/03-context-management.md) compares full history, sliding window and rolling compaction. [Workshop 04](workshops/04-steering-interruptions.md) explores interactive steering, follow-up and cancellation. [Workshop 05](workshops/05-permission-security.md) compares permission policies and demonstrates human approval and revocation. [Workshop 06](workshops/06-session-state-management.md) demonstrates session continuity, checkpoint recovery and idempotent side-effect recovery. [Workshop 07](workshops/07-memory-lifecycle.md) demonstrates durable Memory across Sessions, with optional update, no-op and deletion exercises. [Workshop 08](workshops/08-skills-learning.md) demonstrates on-demand skill use and learning a reusable procedure across tasks. [Workshop 09](workshops/09-subagents-delegation.md) explores isolated and concurrent delegation. [Workshop 10](workshops/10-reliability-observability.md) inspects archived Trace data, tests recovery and evaluates historical tasks.

## Design principles

- Start with the simplest implementation that demonstrates the problem.
- Introduce abstractions only when a concrete engineering need arises.
- Prefer deterministic code for execution and control; use models for semantic decisions.
- Keep the harness in control of execution limits and tool dispatch.
- Learn from real experiments, including failures.
- Research deeply. Explain simply: keep articles focused and archive detailed experiments in research notes.
- Distinguish harness correctness from agent task quality.

## Project structure

```text
tiny-agent/
├── cmd/tiny-agent/    CLI entry point
├── internal/
│   ├── agent/        Agent loop and tests
│   ├── llm/          Model interface and API adapter
│   ├── tool/         Tool contracts, runtime and handlers
│   ├── contextmanager/  Context selection and rolling compaction
│   ├── permission/   Policy, approval contracts and grant lifecycle
│   ├── session/      Completed conversation JSON store
│   ├── checkpoint/   Run-state JSON checkpoints
│   ├── memory/       Durable local memory records
│   ├── skill/        Skill catalog and create-only file storage
│   └── trace/        Optional structured execution events
├── skills/           Authored example skills
├── articles/         Technical articles and SVG diagrams
├── workshops/        Hands-on exercises
├── docs/             Research notes, specifications, decisions
├── examples/         Reserved for future examples
├── .github/workflows/ CI checks
├── AGENTS.md         Development and collaboration guidelines
└── ROADMAP.md        Series roadmap
```

## Development and testing

Use the main branch or a dedicated development branch for changes, rather than editing a historical tag.

```bash
go fmt ./...
go test ./...
go vet ./...
```

GitHub Actions checks formatting, tests, and static analysis on pushes to main and pull requests. See [AGENTS.md](AGENTS.md) for development conventions.

## Research and references

- [Engineering questions](docs/questions.md)
- [Research notes](docs/research/README.md)
- [Architecture](docs/architecture.md)
- [Specifications](docs/specs/README.md)
- [Design decisions](docs/decisions/README.md)
- [References](docs/references.md)
- [Project background](docs/handoff.md)
