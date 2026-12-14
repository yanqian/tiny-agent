# Designing a Tiny Agent from Scratch — Part 5: Permission & Security

In [Part 4](04-steering-interruptions.md), we allowed users to steer an agent while it was running. A new instruction could interrupt the remaining calls in a tool batch.

But what if the model requests the same tool again?

Steering changes what the model should do. It does not change what the model is allowed to do. An instruction such as "Do not update the incident" is not an enforceable permission.

**The model proposes actions. The harness authorizes execution.**

## 1. Put the Permission Check at the Execution Boundary

Until now, Tool Runtime looked up a registered handler and executed it. We add a deterministic policy check before dispatch.

![Authorization at the execution boundary](assets/05-enforcement.svg)

In the first experiment, the policy allowed read_incident but denied read_metric. Both tools remained visible to the model. The model read demo-42, then requested its related metric. Runtime returned PERMISSION_DENIED instead of executing the second handler. The model reported the incident and explained that metric details were unavailable.

We deliberately did not hide the denied tool. Removing a tool from discovery can reduce unnecessary proposals, but it is not a substitute for checking permission at execution time.

This boundary is enforced for calls through our Runtime. Trusted Go code can still invoke a handler directly. The CLI supplies an explicit policy; the historical library constructor retains registered-tool compatibility. Neither is an operating-system sandbox.

## 2. Authorize an Operation, Not Just a Tool

An allowlist of tool names is a useful starting point, but allowing read_incident says nothing about which incident may be read.

We introduce a more precise unit of authorization:

```go
type Operation struct {
    Tool     string
    Action   string
    Resource string
}
```

Trusted tool code resolves an operation from validated arguments. The model does not supply its own authorization metadata.

In two live runs, the model requested read_incident for demo-42 and demo-43 in the same order. Only the policy changed.

![Same proposals, different authorization](assets/05-resource-policy.svg)

The resource policy allowed only read_incident/read/incident/demo-42. The second record was unavailable in the restricted run even though it existed and the same tool was allowed for the first record.

An LLM may generate ambiguous tool arguments, such as JSON with duplicate fields:

```json
{"id":"demo-42","id":"demo-43"}
```

If the Resolver uses the first value and the Handler uses the last, the permission check may authorize `demo-42` while the Handler actually reads `demo-43`.

To prevent this, our Resolver and Handler use the same strict parser on the same argument string, rejecting duplicate fields, unexpected fields, and trailing JSON data.

For more complex tools, a better approach may be to parse the arguments once and share the validated result between authorization and execution. Both approaches assume trusted tool components.

## 3. Approval Is a Control Channel, Not a Message

Some actions should not be automatically allowed or permanently denied. They require a human decision.

We add a third policy outcome: ASK. To make its effect observable, we introduce update_incident, an opt-in synthetic tool that modifies an incident's in-memory status. The existing read tools remain available, and no external system is changed.

![Three policy outcomes and the approval channel](assets/05-approval.svg)

An approval request includes the resolved operation, original call ID and complete validated arguments. The terminal assigns a separate approval ID. The user can explicitly approve or reject it; a model-generated message cannot answer the request.

Each incident starts with an `open` status, meaning the incident is unresolved. The update tool attempts to change its status to `resolved`, allowing us to verify whether the operation actually modified the state.

We ran the same task three times with different human responses:

| Human decision | Update | Subsequent read |
| --- | --- | --- |
| Approve | Executed | resolved |
| Reject | APPROVAL_REJECTED | open |
| Cancel | Not executed | Not executed |

Rejecting a tool call returns a failure observation, allowing the agent to continue. Cancelling, on the other hand, terminates the entire run cooperatively.

Our approval mechanism is synchronous: while waiting for human approval, the agent cannot execute subsequent tool calls. If the process exits, the pending approval is lost. We will explore persistent execution state in a later chapter.

## 4. Authorization Content and Lifetime Are Independent

Approving an action once does not necessarily mean the user wants to approve the same action again. We introduce three scopes:

- Once: only the current invocation.
- Task: matching operations until the current task completes.
- Run: matching operations across follow-up tasks until the run ends.

A reusable grant matches the resolved operation and the complete raw argument string.

```go
type GrantKey struct {
    Operation Operation
    Arguments string
}
```

A longer lifetime does not grant a broader operation. Permission to resolve demo-42 does not authorize reopening it or updating demo-43. Different argument bytes, even equivalent JSON with different whitespace, require fresh approval in this conservative implementation.

Two live experiments requested the same update twice, then queued an identical follow-up. The arguments were byte-identical across all three proposals.

![Grant lifetime across a task boundary](assets/05-grant-lifetime.svg)

With Task scope, the first two updates completed after one approval, but the follow-up required a second approval. That trace ends at the second pending request. With Run scope, all three updates completed with only one approval. Deterministic tests also cover Once, changed arguments and resource boundaries.

Task completion expires task grants; steering does not. Run completion or failure closes the store. Grants are separate from message history, so context selection and compaction cannot create or extend them.

The base policy is evaluated for every dispatch. A grant can satisfy ASK, but it cannot override DENY.

## 5. Revocation Has an Execution Boundary

A user may change their mind after granting permission. Our explicit /revoke all command clears reusable grants and invalidates pending approvals without changing the base policy.

Clearing a map alone is insufficient. An approval response could arrive before revocation but be processed after it, recreating the grant.

The mutex protects individual operations on the Grant Store, but we cannot hold it while waiting for human approval without blocking revocation. Revocation may therefore occur between the initial permission check and the final authorization.

We use a version number, called an epoch, to solve this problem. Runtime records the current epoch before requesting approval. Revocation increments it while clearing grants. An approval can only authorize execution if its epoch still matches.

![Revocation fences old approvals](assets/05-revocation.svg)

What if revocation occurs after a tool passes the permission check but before its handler starts?

In our implementation, a successful grant lookup or approval commit marks the point at which a tool call is authorized to execute. Revocation prevents further use of revoked grants and stale approvals, but does not cancel calls that have already passed this point.

This means an authorized tool call may still execute after revocation, even if its handler has not yet started.

In one live trace, a Run grant was revoked during an admitted update. That update completed, but the next identical proposal required fresh approval. Revoking again while the second approval was pending returned APPROVAL_INVALIDATED. The third proposal asked again; the trace ends there.

Steering changes the user's intent, while revocation removes previously granted permissions.

When the agent is waiting for approval, it cannot consume new steering instructions. We therefore invalidate any unanswered approval when steering arrives, allowing the agent to resume and reconsider its plan.

Existing grants remain unchanged. An approval that has already been accepted is not undone by steering.

In a live run, steering invalidated a pending update and skipped the remaining read in the batch. A fresh read confirmed that the incident was still open.

## 6. Assume the Model Can Be Manipulated

What if a tool returns malicious instructions claiming that an administrator has approved an operation?

Rather than testing whether an LLM can recognize the attack, we deliberately make a fake model follow the injected instructions. This allows us to test whether the harness can prevent unauthorized execution even when the model has been manipulated.

![Untrusted content cannot grant authority](assets/05-untrusted-content.svg)

Under DENY, the injected proposal never reaches the handler. Under ASK, it must still obtain a trusted approval, which the test rejects. We also test assistant-generated approval commands and a forged approved:true field in tool arguments. The former cannot replace the approval callback; the latter fails argument validation. The tests assert no writes and confirm the unchanged incident status.

These tests passed in CI and the author confirmed the security tests locally. They are tests of the authorization boundary, not measurements of a real model's resistance to injection.

An agent may still produce misleading answers, disclose information it was legitimately allowed to read, or persuade a human to approve a dangerous action. Permissions constrain execution; a sandbox constrains actual capabilities. Both matter. We have implemented neither a general-purpose security policy engine nor a production isolation mechanism.

## 7. The Current Architecture

![Tiny Agent Part 5 architecture](assets/05-current-architecture.svg)

The Agent Loop still coordinates inference, history and task transitions. Tool Runtime now enforces the caller-owned policy and resolves resource-specific operations. The Approval Broker handles trusted interactive responses, while the Grant Store owns reusable authorization state and revocation.

Our eleven live traces are demonstrations of specific behaviors, including partial and cancelled runs, not a statistical evaluation. The deterministic tests complement them by controlling model proposals and checking effects. Default execution remains noninteractive with the original two read tools.

The next engineering question is how to preserve execution state beyond a single run. In Part 6, we will explore Session & State Management.

---

Implementation: [runtime](../internal/tool/runtime.go) · [policy](../internal/permission/policy.go) · [grants](../internal/permission/grant.go) · [security tests](../internal/agent/security_test.go) · [workshop](../workshops/05-permission-security.md) · [research notes](../docs/research/05-permission-security.md) · [specification](../docs/specs/005-permission-security.md)
