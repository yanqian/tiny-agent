# 008 — Start with on-demand skill observations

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
