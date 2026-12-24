# Designing a Tiny Agent from Scratch — Part 5: Permission & Security

English · [简体中文](zh-CN/05-permission-security.md)

In [Part 4](04-steering-interruptions.md), we allowed users to steer an agent while it was running. A new instruction could stop the remaining tool calls in the current batch.

But what if the model requests the same tool again?

Steering changes what the model should do. It does not change what the model is allowed to do. Telling the model "Do not update the incident" does not prevent it from requesting an update.

**The model proposes actions. The harness authorizes execution.**

## 1. Put the Permission Check at the Execution Boundary

Until now, when the model requested a tool, the Tool Runtime would find its handler and execute it. We now add a permission check before execution. The application defines the rules in a Policy, and the Runtime enforces them.

![Authorization at the execution boundary](assets/05-enforcement.svg)

In our first experiment, we allowed `read_incident` but denied `read_metric`. The model could still see both tools. It read demo-42 and then requested the related metric. The Runtime returned PERMISSION_DENIED without executing the metric handler. The model reported the incident but explained that the metric details were unavailable.

Why not simply hide the denied tool from the model? Hiding it may reduce unwanted tool calls, but we still need to check permission if the model requests it.

Our permission check only controls tool calls that go through the Runtime. If Go code calls a tool handler directly, it bypasses this check.

This is why permission checking alone is not enough to secure an entire agent.

## 2. Authorize an Operation, Not Just a Tool

Allowing `read_incident` lets the agent read any incident that the tool can access. What if we only want it to read demo-42?

Instead of checking only the tool name, we check the action and the resource as well:

```go
type Operation struct {
    Tool     string
    Action   string
    Resource string
}
```

For example, the LLM requests `read_incident` with the argument `{"id":"demo-42"}`. Our Resolver validates the arguments and creates an Operation: tool `read_incident`, action `read`, resource `incident/demo-42`. The Policy checks this Operation, not the model's claims about its own permissions.

We ran two experiments, asking the agent to read both demo-42 and demo-43:

- Tool-level policy: allow `read_incident`.
- Resource-level policy: allow reading only demo-42.

![Same proposals, different authorization](assets/05-resource-policy.svg)

Both records were accessible in the first experiment. In the second, access to demo-43 was denied, even though the same tool was used.

An LLM may generate ambiguous tool arguments, such as JSON with duplicate fields:

```json
{"id":"demo-42","id":"demo-43"}
```

If the Resolver uses the first value and the Handler uses the last, the permission check may authorize demo-42 while the Handler actually reads demo-43.

To prevent this, our Resolver and Handler use the same strict parser on the same argument string, rejecting duplicate fields, unexpected fields, and trailing JSON data.

For more complex tools, we could parse the arguments once and share the validated result between authorization and execution. Both approaches assume that the Resolver and Handler are trusted code.

## 3. Approval Is a Control Channel, Not a Message

Some actions should not be automatically allowed or permanently denied. They require a human decision. We therefore add a third outcome: ASK.

To test it, we introduce an optional tool, `update_incident`. Each incident starts with an `open` status, meaning it is unresolved. The tool can change this status to `resolved`. All changes are stored in memory; no real incident system is affected.

![Three policy outcomes and the approval channel](assets/05-approval.svg)

When approval is required, the terminal shows the exact operation and arguments along with a unique approval ID. The user responds with `/approve ID` or `/reject ID`.

The response goes directly to the Approval Broker, not into the conversation sent to the LLM. If the model generates an approval command itself, that does not count as user approval.

We ran the same task three times: read the incident, resolve it, then read it again.

| Human decision | Update | Subsequent read |
| --- | --- | --- |
| Approve | Executed | resolved |
| Reject | APPROVAL_REJECTED | open |
| Cancel | Not executed | Not executed |

Rejecting a tool call returns a failure observation, allowing the agent to continue. Cancelling while waiting for approval ends the entire run.

Our approval mechanism is synchronous: while waiting for human approval, the agent cannot execute subsequent tool calls. If the process exits, the pending approval is lost. We will explore persistent execution state in a later chapter.

## 4. Authorization Content and Lifetime Are Independent

What if the agent requests exactly the same operation again? Asking the user to approve every call may become repetitive. We let the user choose how long an approval can be reused:

- Once: only this tool call.
- Task: matching calls until the current task ends.
- Run: matching calls across the initial task and its follow-up tasks, until the run ends.

We call a reusable approval a grant. To reuse it, both the Operation and the original argument string must match.

```go
type GrantKey struct {
    Operation Operation
    Arguments string
}
```

Why include the arguments? Resolving and reopening demo-42 have the same Operation, but different status arguments. Approving one should not automatically approve the other. The lifetime of an approval should not widen its scope.

We compare the original JSON strings directly. Even a change in whitespace requires a new approval. This is a simple, conservative choice.

In two live experiments, we requested the same update twice in one task, then queued a follow-up requesting it a third time. All three calls had identical arguments.

![Grant lifetime across a task boundary](assets/05-grant-lifetime.svg)

With Task scope, the first two updates needed only one approval. The follow-up asked for another approval, where we stopped the experiment. With Run scope, all three updates completed with one approval. Automated tests also verify Once scope and changes to arguments or resources.

The Grant Store removes Task grants when a task finishes and clears everything when the run ends. Steering does not remove existing grants. Grants are stored separately from conversation history, so summarizing or editing the model's context cannot change permissions.

Every tool call still goes through the original Policy. A saved grant can skip a new approval when the Policy says ASK, but it can never turn DENY into ALLOW.

## 5. Revocation Has an Execution Boundary

What if the user changes their mind before the run ends? The `/revoke all` command clears existing grants and invalidates unanswered approval requests. It does not change the Policy: a call that required approval before still requires approval afterwards.

Simply clearing the Grant Store is not enough. Imagine the user approves a request and then immediately revokes it. If the Runtime has not yet processed the approval, it could save the old grant after the store was cleared.

The mutex protects each operation on the store, but holding it while waiting for human approval would block revocation.

We solve this with a version number, called an epoch. The Runtime records the current version before asking for approval. Revocation clears the grants and increments the version under the same lock. Before accepting the approval, the Runtime checks that the version has not changed.

![Revocation fences old approvals](assets/05-revocation.svg)

What if revocation occurs after a tool passes the permission check but before its handler starts?

In our implementation, finding a matching grant or successfully recording a new approval marks the point at which a tool call is authorized to execute. For Once scope, the approval is accepted without storing a grant.

Revocation prevents further use of revoked grants and stale approvals, but does not cancel calls that have already passed this point. An authorized call may still execute even if its handler has not started.

In one experiment, we asked the agent to perform the same update three times:

- First call: we approved it with Run scope, then revoked the grant during execution. The update still completed.
- Second call: the agent requested approval again. We revoked it while approval was pending, preventing execution.
- Third call: the agent requested a new approval.

This shows that revocation removes existing grants and invalidates pending approvals, but does not cancel already authorized calls.

Steering changes the user's intent, while revocation removes previously granted permissions.

When the agent is waiting for approval, it cannot consume new steering instructions. We therefore invalidate any unanswered approval when steering arrives, allowing the agent to resume and reconsider its plan.

Existing grants remain unchanged. An approval that has already been accepted by the Broker is not undone by steering. Revocation can still invalidate that response if the Runtime has not yet accepted it.

In another experiment, we asked the agent to read an incident, update its status, and read it again.

While waiting for approval, we sent a steering instruction: "Do not update the incident. Read its current status only."

The pending approval was invalidated, and the remaining tool call was skipped. The agent then followed the new instruction and read the incident again, confirming that its status was still `open`.

## 6. Assume the Model Can Be Manipulated

What if a tool returns malicious instructions claiming that an administrator has approved an operation?

Rather than testing whether an LLM can recognize the attack, we deliberately make a fake model follow the injected instructions. This allows us to test whether the harness can prevent unauthorized execution even when the model has been manipulated.

![Untrusted content cannot grant authority](assets/05-untrusted-content.svg)

The fake model requests an incident update that the user did not authorize. With a DENY policy, the Runtime blocks the update. With an ASK policy, it requests human approval, which our test rejects.

We also test a model-generated `/approve 1 run` command and an extra `"approved": true` field in the tool arguments. The command cannot replace a real approval, and the extra field is rejected by the parser. In every case, we check that no write occurred and the incident remains open.

These tests passed locally and in CI. They show that the tested unauthorized calls are blocked, not that a real LLM can resist prompt injection.

Permission checks have limits. A manipulated model could still request an already authorized operation, disclose information it was allowed to read, or convince a user to approve a dangerous action. A sandbox addresses a different problem: limiting what executing code can access, such as files and networks. We have not implemented a sandbox.

## 7. The Current Architecture

![Tiny Agent Part 5 architecture](assets/05-current-architecture.svg)

The Agent Loop still manages the conversation and task flow. The Tool Runtime checks the Policy before executing a tool. The Approval Broker receives user approval responses, and the Grant Store keeps track of which approvals can be reused.

The eleven live experiments show how these mechanisms behave in specific situations. Automated tests also check that unauthorized handlers do not run. The default agent still uses the original two read-only tools without interactive approval.

What happens if the process exits while the agent is working or waiting for approval? In Part 6, we will explore Session & State Management.

---

Implementation: [runtime](../internal/tool/runtime.go) · [policy](../internal/permission/policy.go) · [grants](../internal/permission/grant.go) · [security tests](../internal/agent/security_test.go) · [workshop](../workshops/05-permission-security.md) · [research notes](../docs/research/05-permission-security.md) · [specification](../docs/specs/005-permission-security.md)
