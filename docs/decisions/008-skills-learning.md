# 008 — Start with on-demand skill observations

[简体中文](../zh-CN/decisions/008-skills-learning.md)

Status: confirmed by the user on 2026-12-22; implementation complete, two planned live trials met their criteria, and local Go validation was confirmed by the author. See [research results](../research/08-skills-learning.md#observed-live-results-2026-12-22).

## Question

How can the agent reuse task methods without placing every procedure into every request or redesigning the loop?

## Options and decision

- Put all procedure text in the System Prompt or Memory Store: simple, but eagerly sends irrelevant instructions.
- Explicit user selection or harness-side task classification: feasible, but either requires the user to know the catalog or introduces a matching mechanism.
- Advertise a structured catalog (name and description) and let the model call a read-only `load_skill(name)` tool: reuse the existing loop, runtime and context management. This is the selected starting design.

Use local `SKILL.md` files rather than adding a new persistent state mechanism to Memory. Return the requested instructions as an ordinary tool observation rather than maintaining a separate Active Skills collection. Memory and skills are both reusable knowledge, but this phase distinguishes durable facts/preferences from task procedures and separates discovery metadata from the procedure.

## Consequences

A skill load can consume another model call. Metadata counts against the existing context budget; the loaded instructions can be retained, summarized or discarded by ordinary history management. They can appear in Sessions and Checkpoints. A skill never grants permission. No scripts, autonomous writes, skill version snapshots, retrieval index, or separate active-skill lifecycle in this phase.

The implementation uses a process-local read-only snapshot of the explicitly selected directory; only metadata is sent initially. Resume uses the catalog supplied for that invocation, not a historical skill version. Further complexity requires evidence from experiments.

## 8C — Create-only learning extension (2026-12-22)

The user confirmed the simplest extension: let the model propose a new procedure through an ordinary `save_skill` tool in the loop. Considered extracting with a separate task-end model call or background consolidation; deferred because the current loop and execution permission already support explicit writes. The demo opts into writing via `-learn-skills` with the selected directory. This is not individual human approval, and no candidate or verification lifecycle is introduced. Create-only avoids overwriting existing authored procedures. Preserve the current process-local catalog; discover new skills on the next process. Skill writes are non-replay-safe and independent of task/session completion. The first live test is user-directed extraction; reliable autonomous judgment, provenance, verification and updates remain open. The two live trials demonstrated persistence, discovery and transfer with execution and formatting deviations; the author confirmed local Go checks passed on 2026-12-22. See [8C results](../research/08-skills-learning.md#observed-8c-live-results-2026-12-22).

## 8D — Keep management manual (2026-12-22)

The user agreed not to add another lifecycle subsystem or require further paid trials. Keep files inspectable and editable by people, retain create-only behavior in the tool and rediscover changes on startup. Automatic candidate review, updates, deletion, provenance and semantic validation remain open. This does not erase historical observations, guarantee skill quality or solve write recovery.
