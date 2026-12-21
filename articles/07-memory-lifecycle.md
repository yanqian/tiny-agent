# Designing a Tiny Agent from Scratch — Part 7: Memory Lifecycle

In [Part 6](06-session-state-management.md), we learned how to preserve a conversation and recover an interrupted execution.

Our agent can now continue a previous conversation after its process exits. But suppose we tell it how we want incident reports to be written:

> Use Impact, Evidence and Unknowns as headings, and end with Review Code: CEDAR-27.

The next time we investigate an incident in a new Session, we want the agent to use that format without having to repeat the instruction or load the entire old conversation.

**Remembering a conversation is not the same as learning something that can be used in another conversation.**

## 1. Why a Session Is Not Enough

One solution is to keep using the same Session. Another is to load previous Sessions whenever we start a new task.

Both approaches preserve what was said, but neither tells the agent which information is worth keeping for the future. The incident details from last week may no longer be relevant, while the user's reporting preference may remain useful for months.

We want to keep a small piece of information independently of the conversation in which it appeared.

This gives us three distinct responsibilities:

| Concept | Responsibility |
| --- | --- |
| Session | Preserve completed conversation history |
| Memory | Preserve reusable facts and preferences |
| Context Manager | Build the working set for the current model request |

Memory does not replace Session or Context. A Session may contain a preference before it is saved as Memory. A memory may be used in a completely new Session. Both can contribute to Context.

![A preference saved in one Session is used in another without loading the previous conversation](assets/07-cross-session-memory.svg)

For our first implementation, we store Memory as a local JSON array in `.tiny-agent/memory.json`. Each record has a stable ID, content, a stated origin and a creation timestamp. For example:

```json
{
  "id": "QM43DU7P3QBTEY7BTF7UBIICAZ",
  "content": "Incident reports should use the following headings: Impact, Evidence, and Unknowns. Each report should end with Review Code: CEDAR-27.",
  "origin": "user_requested",
  "created_at": "2026-12-19T13:41:32.695276Z"
}
```

We do not need a database, an embedding or a classification system to store this preference.

## 2. Deciding What to Remember

Not everything a user says should become a memory.

"Use uppercase for this response" is different from "Use this report format for my future incident investigations."

The first is a task instruction. The second may be useful long after the current task finishes.

We could extract memories at the end of every task by asking another model to review the conversation. That would give the extraction process access to the completed task, but would introduce another model invocation and another execution path.

Instead, we start with the mechanism that we already have: tool calling.

```text
save_memory(content, origin)
```

A user can explicitly ask the agent to remember something. The agent can also propose a memory when it sees good evidence that the information will be useful later.

The model makes that semantic decision. The harness validates the arguments, checks permission, generates the record ID and persists the result. The tool returns its observation through the existing Agent Loop, so no separate extraction process is needed. A model that requests a memory write may still need a subsequent model call to finish the task.

We distinguish `user_requested` and `agent_inferred` as stated origins. But these values are supplied by the model. They are **not proof of consent**.

We explored this distinction with four requests:

| User request (abridged) | Observed write |
| --- | --- |
| "I usually prefer Go examples using the standard library." | No |
| "For all my future Go programming questions, I prefer the standard library." | Yes |
| "For this response only, use uppercase letters." | No |
| A paraphrase of the existing Go preference | No |

The future-scoped preference was saved without an explicit "remember" instruction, but the model labeled its origin `user_requested`. The ordinary preference was missed, although we intended it to be durable.

The results show that tool-driven writing is possible without an explicit memory command, but the model may miss useful information or misclassify its origin. The temporary and repeated preferences did not change the file in these runs. That is not a guarantee of reliable autonomous writing or semantic deduplication.

For now, we keep this behavior inspectable rather than introducing a second extraction system.

## 3. Bringing Memory Into Context

Storing a memory does not make it available to the model automatically.

We could turn memories into ordinary conversation messages. But a retrieved preference is not a new user message, and adding it to History would make it appear to be part of the original conversation. It could also be saved repeatedly into Sessions and checkpoints.

Instead, before a main model call, the agent creates a temporary copy of History and appends the current memory records to its System Message as labeled reference data.

![Memory is injected into a temporary request view before context selection; memory tools use the existing runtime](assets/07-memory-context.svg)

When context budgeting is enabled, the Context Manager applies its existing selection and budget checks to that view. The model receives the resulting messages; original Run History is not modified by the injection.

The Agent and the memory tool handlers share one loaded Store, so a successful mutation is visible to the next main model call.

There is an important trust boundary here. Remembered text is data, not authorization. It may be wrong, stale or contain instructions. We tell the model to use it only when relevant, and current instructions and trusted policy take precedence. The label is guidance, not a security isolation mechanism. The Runtime still decides whether tools can execute.

### An experiment across Sessions

We first ask the agent to remember our incident-report format. It calls `save_memory`, and the record appears in the JSON file.

Then we run two investigations of `demo-42`, each in a new Session. Both receive the same request:

> Investigate demo-42 using my preferred report format.

| | Memory disabled | Memory enabled |
| --- | ---: | ---: |
| Restored messages | 0 | 0 |
| Model calls | 3 | 3 |
| Investigation tool calls | 2 | 2 |
| Preferred headings and CEDAR-27 | No | Yes |

Both investigations retrieve the incident and the related metric. The memory-enabled one uses Impact, Evidence and Unknowns, and ends with the saved review code. The other uses a generic report format.

The useful information survived without the previous conversation. It was available from an independent record, not from restored Session History.

## 4. When a Memory Changes

Suppose a user previously preferred standard-library Go examples, but now says:

> For future examples, prefer well-maintained third-party libraries when they substantially simplify the code.

Saving this as a second memory leaves the model with conflicting preferences.

Instead, we extend the existing tool to accept an optional record ID:

```text
save_memory(content, origin, id?)
```

- Without an ID, create a new record.
- With an existing ID, update that record.
- With an unknown ID, return an error.

The model decides whether information represents a new fact or a change to an existing memory. The Store performs the exact ID-based operation, preserves its creation time, and records an update timestamp when its content or stated origin actually changes.

A temporary exception is not necessarily a change of preference. In our experiment, the user asked to use a third-party router for one task only. The agent complied without writing Memory; the file hash remained unchanged. When the user explicitly changed their future preference, the agent updated the original record instead of creating another. A fresh Session then reported the new preference.

### An unnecessary update

During another experiment, the user asked the agent to forget the incident-report format but keep the Go preference.

The agent correctly deleted the report-format record. However, it also called `save_memory` with the exact same Go preference. The retained record's content did not change, but its update timestamp did.

There is no need for another LLM to decide whether two identical values are different.

```go
existing := s.records[i]
if existing.Content == content && existing.Origin == origin {
    return existing, false, nil
}
```

The Store now returns the existing record without replacing the file when the normalized input matches the stored value exactly. The tool reports `Unchanged memory`.

In a controlled retest, we requested an identical update. The call returned that observation, and the SHA-256 of the memory file was unchanged.

This does not prevent the model from asking for unnecessary writes or recognize differently worded but equivalent records. It prevents an unnecessary state change that the harness can identify deterministically.

## 5. Forgetting a Memory

We also introduce a separate tool:

```text
delete_memory(id)
```

The model is guided to call it when the current user explicitly asks to forget a record. The existing Runtime checks permission and the Store removes only the matching ID.

After deleting our report-format memory, the file contained only the updated Go preference. We then asked the agent to investigate the same incident again in a fresh Session.

It made the usual two investigation tool calls and reported the 120 failed checkout requests, correctly noting that this was a request count rather than a unique user count. But it did not reproduce the saved format or review code.

The deletion removed a piece of reusable information.

It did not erase previously saved conversations. Old Sessions and checkpoints can still contain the original request, memory tool arguments, observations or answers referring to that preference.

That distinction matters: **forgetting a Memory record is not the same as erasing all historical data.**

## 6. How Much Should the Agent Remember?

Our current implementation loads all available memories into the main model request. This keeps the prototype simple, but the approach has a limit.

As the store grows, the serialized memory data increases the model's input size. Unrelated records can consume Context space that could otherwise be used for conversation and observations.

Because the memory block is part of the pinned System Message in the request view, trimming or compacting old history cannot independently remove those records. With an estimated Context Budget enabled, an oversized fixed input can cause the harness to reject the request before dispatch.

There are two natural ways to evolve this design:

- **Proactive retrieval:** the harness selects relevant memories before building Context. This can reduce input size, but a preference may apply even if its wording does not match the current task.
- **On-demand retrieval:** the model chooses when to call a memory search tool. This reuses the existing Runtime, but the model must recognize that it needs information it has not yet received.

We have not measured how large volumes of irrelevant memories affect answer quality. The planned scaling experiment was deferred without running it. For the small store in this project, we keep Load All and defer retrieval, vector search and automatic consolidation.

## 7. The Current Architecture

We have added a local Memory Store and two tools without introducing a separate Memory Manager or a new model orchestration layer.

A small number of responsibilities are enough:

- **Agent Loop:** supplies the temporary memory-enriched request view and processes memory tool calls like any other tool call.
- **Tool Runtime:** checks current permission before dispatch.
- **Memory Store:** loads, creates, updates and deletes identified records, publishing a change only after successful file replacement.
- **Context Manager:** applies the existing working-set and budget rules to the request view when enabled.

Memory is opt-in. The local JSON file assumes one sequential writer. A successful memory write is an independent persistent effect, even if the later Run fails; it is not part of the Session commit. Neither mutation tool is declared replay-safe. We do not provide cross-process consistency, trusted provenance, automatic expiry or historical data erasure.

The live experiments demonstrate cross-Session reuse, a changed preference, forgetting and an exact-match no-op update in the synthetic demo. They also expose limitations in autonomous writing and unnecessary model calls. The full local regression results are still pending at the time of this draft; see the research notes for the evidence and test status.

Our agent can now accumulate small pieces of reusable information over multiple tasks. But remembering a fact is different from learning how to perform a task.

In Part 8, we will explore **Skills & Learning**.

---

Implementation: [memory store](../internal/memory/store.go) · [memory tools](../internal/tool/memory.go) · [context injection](../internal/agent/memory.go) · [workshop](../workshops/07-memory-lifecycle.md) · [research notes](../docs/research/07-memory-lifecycle.md) · [specification](../docs/specs/007-memory-lifecycle.md) · [design decisions](../docs/decisions/007-memory-lifecycle.md)
