# Designing a Tiny Agent from Scratch — Part 8: Skills & Learning

In [Part 7](07-memory-lifecycle.md), we gave the agent a way to remember reusable information. It can recall a user's preferred report format without loading an earlier conversation.

But suppose we have developed a reliable method for investigating an incident:

1. Read the incident.
2. Retrieve the related metric.
3. Separate failed requests from affected users.
4. Report what is known and what remains unknown.

We want the agent to reuse that method the next time it investigates an incident. A memory can describe it, but loading every procedure into every model request would waste Context on unrelated tasks.

**How can an agent discover, use and accumulate reusable methods without changing its execution engine?**

## 1. From Memory to Skills

A Skill is a piece of reusable procedural knowledge.

| Concept | Question it answers | Example |
| --- | --- | --- |
| Tool | What can I do? | Read a metric |
| Memory | What do I know? | The user prefers concise reports |
| Skill | How should I perform this task? | A method for investigating incidents |

A skill can be stored as text, just like a memory. We distinguish the two to make their use and management clearer, not because they require fundamentally different storage technology.

For Tiny Agent, a skill has a name, a short description of when it is useful, and its instructions. We use a small subset of the open [Agent Skills format](https://agentskills.io/home), with one `SKILL.md` per directory.

Example: `skills/incident-investigation/SKILL.md` (abridged)

```markdown
---
name: incident-investigation
description: Investigate an incident using the incident record and its related metrics.
---
# Incident investigation

1. Read the incident using read_incident.
2. Query the related metric.
3. Distinguish failed request counts from unique affected users.
4. Report known facts and unknowns.
```

The description tells the model **when** to use the skill. The instructions tell it **how** to perform the task. Separating those fields allows us to load the instructions only when needed.

## 2. Discover First, Load on Demand

We could put the entire skill library in the System Prompt, but a code-review procedure does not help answer every incident question.

Another option is to ask the user to select a skill explicitly. Or we could build a matching component that classifies each task before starting the loop.

Instead, we reuse the Tool System from [Part 2](02-tool-system.md).

At process startup, the harness reads the selected skill directory into a small, read-only Catalog. Before each main model call, it appends only the available skill names and descriptions to the temporary System Message. The procedure text is already in the local Catalog, but it is not yet sent to the model.

When a description is relevant, the model calls:

```text
load_skill(name)
```

The existing Runtime checks permission. The handler looks up the exact name in the Catalog, not an arbitrary file path. It returns the full instructions as an ordinary tool observation. The next main model call receives the observation through History.

![Skill discovery and on-demand activation through an ordinary tool observation](assets/08-skill-loading.svg)

This is progressive disclosure at the model Context boundary. We don't need a separate matching-model request, a Skill Executor or an execution-state machine.

There is a trade-off: an ordinary observation may later be trimmed or summarized by the Context Manager, and may be saved into Sessions and Checkpoints. The catalog metadata itself is request-only, just like the Memory block in Part 7.

## 3. Does the Agent Load the Right Skill?

We provide two skills: incident investigation and code review. We add a distinctive output marker to the investigation procedure to see whether its full instructions actually reach the model.

Then we run two fresh tasks with skills enabled:

| | Investigate demo-42 | Explain HTTP 503 in one sentence |
| --- | ---: | ---: |
| Available skills | 2 | 2 |
| Model calls | 4 | 1 |
| Skill loads | 1 | 0 |
| Other tool calls | 2 | 0 |

The investigation follows this sequence:

```text
load_skill("incident-investigation")
    → read_incident("demo-42")
    → read_metric("checkout_errors")
    → final answer
```

The answer reports 120 failed checkout requests in five minutes, not 120 affected users. It ends with `Evidence Status: REQUESTS_ONLY`, a marker present in the instructions but not the skill description or user request.

The unrelated HTTP question is answered directly. No skill or other tool is called.

These two trials show that the model can select a relevant skill and leave an unrelated one unloaded. They do not establish reliable selection across arbitrary tasks.

The previously observed investigation without skills took three model calls. This skill-enabled run took four. Loading on demand can save unnecessary instruction input, but it may add a tool call and another model call. We have not measured net token savings or latency.

## 4. Learning a New Skill

So far, the skills have been written by a person. Can the agent preserve a useful method from its own work?

A user can explicitly ask for a reusable procedure, or a model can infer that an experience is worth saving. We do not need to train the model or run an independent extraction process.

We introduce a second tool:

```text
save_skill(name, description, instructions)
```

The model produces the three fields in the normal Agent Loop. The Runtime checks permission, and the handler creates a new `SKILL.md` file. We require an explicit `-learn-skills` flag to enable the tool, and reject overwriting an existing name.

The new skill is not added to the current process's Catalog. It becomes available when a later process loads the same directory.

### An experiment: learning from metric evidence

We start with an empty skill directory and ask the agent to read `checkout_errors`, explain the evidence and save the reusable analysis method as `metric-evidence-review`.

```text
read_metric("checkout_errors")
    → save_skill("metric-evidence-review", ...)
    → final answer
```

The run takes three model calls. The metric contains 120 failed requests in a five-minute window and does not establish the number of distinct users.

The model saves the following instructions, rather than the original metric value:

```markdown
---
name: metric-evidence-review
description: Use when reviewing metrics with unclear unique-user counts.
---
1. Begin with the metric data to analyze.
2. If the data provides a request count without mentioning unique user counts, note that we cannot determine the unique users.
3. Clearly state the request count.
4. Conclude with 'Evidence Check: UNIQUE_USERS_UNKNOWN'.
5. If any unique-user counts are determined, summarize those findings instead.
```

The instructions are not perfect: the relationship between the fourth and fifth steps could be more precise. But the file contains a reusable method, not the number 120 or the original incident.

## 5. Does the Learned Skill Transfer?

We start a new process with the saved skill directory. We do not enable learning, restore a Session or mention the new skill's name.

We ask:

> Review this claim: 80 failed payment requests means 80 affected customers.

![A procedure learned in one process is discovered and applied to a different claim in another](assets/08-skill-learning.svg)

The agent discovers and loads `metric-evidence-review`. It then makes an extra call to `read_metric("failed_payment_requests")`, which returns `METRIC_NOT_FOUND` in our synthetic demo. The model acknowledges the failed lookup and still correctly explains why the supplied request count cannot establish the number of affected customers.

| | Learning run | Transfer run |
| --- | ---: | ---: |
| Skills at startup | 0 | 1 |
| Model calls | 3 | 3 |
| Saved skills | 1 | 0 |
| Loaded skills | 0 | 1 |
| Failed tool calls | 0 | 1 |

Both answers include the unique-users-unknown marker, but with a trailing period; the transfer answer also uses a bullet rather than the exact requested line.

The transfer demonstrates more than repeating a saved answer: the request count, business scenario and conversation all changed. It also exposes a limitation. The generated procedure may have encouraged an unnecessary metric lookup, and the model did not follow the exact output format. The explanation for the extra lookup is plausible, not independently established.

We therefore keep the original generated file and record the deviation. This is evidence of **user-directed extraction and cross-task reuse**, not reliable autonomous learning or improved execution efficiency.

## 6. Skills Are Guidance, Not Authority

A skill may tell the model to execute a tool, but it cannot authorize that tool.

If a procedure asks the agent to call `update_incident`, the operation must still pass the current Runtime's permission checks. The label in the skill observation is guidance for the model, not a security boundary.

Skill creation is disabled by default. Even with learning enabled, this prototype only permits creation under the caller-selected directory. A successful write survives a later Run failure independently of Session commit; it is not declared replay-safe. There is no automatic validation of the procedure, individual approval, or recovery of incomplete files after a process crash.

For now, a person can inspect, edit, version or remove a skill file manually. Changes are discovered on the next process startup. Previously loaded instructions can remain in Session History or Checkpoints, so deleting a file is not historical erasure.

We defer automatic updates, deletion tools, version pinning, candidate approval and background learning. The two learning trials do not justify those mechanisms yet.

## 7. The Current Architecture

![Tiny Agent Part 8: existing execution and persistence with a read-only Skill Catalog and create-only skill files](assets/08-current-architecture.svg)

We have added a small Catalog and two tools. The model still proposes the next action, the Agent Loop coordinates execution, and the Runtime decides whether a tool can run. The existing Context Manager handles the temporary metadata and ordinary observations.

The final local Go checks were confirmed by the author; the live trials and their deviations are recorded in the research notes. No additional paid scaling or autonomous-extraction experiments were run.

Our agent can now reuse both durable information and procedural knowledge across tasks. The next question is whether a single Agent Loop should perform all the work itself.

The next planned topic is **Subagents & Delegation**.

---

Implementation: [skill catalog](../internal/skill/catalog.go) · [skill loading](../internal/tool/skill.go) · [skill creation](../internal/tool/save_skill.go) · [context injection](../internal/agent/skill.go) · [workshop](../workshops/08-skills-learning.md) · [research notes](../docs/research/08-skills-learning.md) · [specification](../docs/specs/008-skills-learning.md) · [design decisions](../docs/decisions/008-skills-learning.md)
