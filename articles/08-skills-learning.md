# Designing a Tiny Agent from Scratch — Part 8: Skills & Learning

English · [简体中文](zh-CN/08-skills-learning.md)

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

The **description** helps the model decide whether to load the skill. The **instructions** give it a method to adapt to the task. For example, if the user supplies the full incident record, the agent may be able to skip the first lookup.

## 2. Discover First, Load on Demand

A code review procedure rarely helps with an incident. To keep unrelated instructions out of the model's context, we reuse the Tool System from [Part 2](02-tool-system.md).

At startup, the harness reads the selected directory into a read-only Catalog. Before each main model call, it adds the skill names and descriptions to a temporary copy of the System Message. The full instructions stay in the local Catalog until the model requests them.

When the model calls `load_skill(name)`, the Runtime checks permission. The handler looks up the exact name in the Catalog and returns the instructions as a tool observation. The next model call receives them through History.

![Skill discovery and on-demand activation through an ordinary tool observation](assets/08-skill-loading.svg)

This is progressive disclosure. In the debug log, `skills: available=1` tells us the catalog contains one skill. To see whether the model requested its instructions, look for `load_skill` and its observation.

Advertising the catalog leaves the original History unchanged. Loaded instructions enter History as a tool observation. The Context Manager may later trim or summarize that observation, and Sessions and Checkpoints may retain it.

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

So far, a person has written each skill. Can the agent turn something it just did into a method it can use again?

In the original [Part 8 experiment](../docs/research/08-skills-learning.md#observed-8c-live-results-2026-12-22), we started with an empty skill directory and asked the agent to read `checkout_errors`. We also asked it to save the method as `metric-evidence-review` and include the line `Evidence Check: UNIQUE_USERS_UNKNOWN` whenever the evidence left the user count unknown.

```text
read_metric("checkout_errors")
    → save_skill("metric-evidence-review", ...)
    → final answer
```

The metric showed 120 failed requests in five minutes. One customer could have tried several times. The metric alone could not tell us how many customers were affected.

With `-learn-skills` enabled, the model can propose `save_skill(name, description, instructions)` on its own or at the user's request. Here we asked explicitly. The model generated all three arguments on the second of three model calls in the ordinary Agent Loop. The Runtime checked permission, and the handler created a new `SKILL.md`. It refuses to overwrite an existing file.

The current Catalog stays unchanged. The next process using the same directory will discover the saved file on startup.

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

The model left the number 120 out of the method. But what should “begin with the metric data” mean when the user has already supplied a request count?

## 5. Does the Learned Skill Transfer?

We started a new process with learning disabled and no previous Session. We gave it the same skill directory and asked a question without naming the skill.

> Review this claim: 80 failed payment requests means 80 affected customers.

![The original 8C run saves a checkout analysis method. A fresh process loads it for a payment claim and makes an extra lookup that fails.](assets/08-skill-learning.svg)

The model loaded `metric-evidence-review`, then tried `read_metric("failed_payment_requests")`. The lookup returned `METRIC_NOT_FOUND`. On its third call, the model correctly explained that one customer could make several requests. It put the marker in a bullet and added a period.

The agent could have skipped the lookup. **Checking a claim and finding the actual count require different evidence.** If one customer tried twice and 78 others tried once, we'd have 80 failures from 79 customers. That example is enough to challenge the claim. To find the actual count, we'd need data that distinguishes customers.

### What changed when we supplied several examples?

After v0.10.0, we revisited the payment claim on the `experiment-skill-quality` branch. With skills disabled, the model answered correctly in one call. With one generated skill, it asked us for a metric name or incident ID even after we told it to adapt the method to the task.

We tried a writing template that asked the model to specify the goal, decision rules and completion criteria. The resulting skill required a time window. The agent again tried an unnecessary lookup, which failed.

We kept the template and asked the model to compare three runs before saving a skill. We supplied the summaries ourselves in a single prompt.

| Task | What the agent did | What it concluded |
| --- | --- | --- |
| Read a checkout metric | Looked up `checkout_errors` | 120 requests failed. The user count was unknown. |
| Review the payment claim | Tried a lookup that failed | 80 failures did not establish 80 customers. |
| Review the same claim | Answered without tools | Reached the same conclusion. |

The new file dropped the time-window requirement. It also changed “Since unique-user counts are not given” to “If the unique-user count is unknown”. All three examples left the count unknown, yet the new method covered both cases. It told the agent to report a known count and use the marker only when the count was unknown.

What if the user gives us enough data to calculate the count? The skill didn't explain how to do that.

### A new task with enough evidence

We gave the agent a complete list of user IDs for six failed password resets.

```text
U7, U2, U7, U2, U9, U7
```

A teammate claimed six users were affected. We asked the agent to check the claim twice, each time in a fresh process with the same skill available.

| Prompt | Model calls | Tool calls | Answer |
| --- | ---: | --- | --- |
| Let the model choose | 1 | None | 3 users |
| Ask it to load the skill first | 2 | One `load_skill` | 3 users |

Both answers identified U7, U2 and U9. Neither run queried a metric, asked for a time window or printed the unknown-count marker.

**Did the skill help?** The model got the right count after seeing only the name and description. Explicitly loading the instructions took one more model call and produced the same count. The second run confirms that the model received the method. We still don't know whether it improved the answer or how this skill would handle a new task with only a request total.

The [experiment notes](../docs/research/skill-generation-quality.md#learning-from-three-run-summaries) include the prompts, generated files and unsuccessful trials.

## 6. Skills Are Guidance, Not Authority

A skill may tell the model to call `update_incident`, but it cannot authorize that operation. The existing Runtime still checks permission, as in [Part 5](05-permission-security.md).

Skill creation is opt-in and create-only. Like Memory, a saved skill survives a later Run failure independently of Session commit. A pending `save_skill` call is not safe to replay under the recovery mechanism from [Part 6](06-session-state-management.md).

For now, we keep skill management simple:

| Operation | How it works |
| --- | --- |
| Create | `save_skill` with learning enabled |
| Inspect | Read the SKILL.md file |
| Update or delete | Manually edit or remove the file |
| Version control | Git, if the files are tracked |
| Discover changes | Restart the process |

The handler validates the supplied fields. It cannot tell whether the proposed method will help on the next task. Removing a file also leaves any earlier copies of its instructions in Session history or Checkpoints. See the [research notes](../docs/research/08-skills-learning.md) for further limitations.

## 7. The Current Architecture

![Tiny Agent Part 8: existing execution and persistence with a read-only Skill Catalog and create-only skill files](assets/08-current-architecture.svg)

We have added a small Catalog and two tools. The model still proposes the next action, the Agent Loop coordinates execution, and the Runtime decides whether a tool can run. The existing Context Manager handles the temporary metadata and ordinary observations.

The [workshop](../workshops/08-skills-learning.md) uses v0.8.0 for the original exercise. The later experiment reused the same two tools. Tiny Agent does not automatically collect or review past runs.

So far, one Agent Loop has handled the entire task. In [Part 9](09-subagents-delegation.md), we explore what happens when it delegates some of the work.

---

Implementation: [skill catalog](../internal/skill/catalog.go) · [skill loading](../internal/tool/skill.go) · [skill creation](../internal/tool/save_skill.go) · [context injection](../internal/agent/skill.go) · [workshop](../workshops/08-skills-learning.md) · [research notes](../docs/research/08-skills-learning.md) · [specification](../docs/specs/008-skills-learning.md) · [design decisions](../docs/decisions/008-skills-learning.md)
