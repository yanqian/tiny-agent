# 005 — Authorization at the runtime boundary

[简体中文](../zh-CN/decisions/005-permission-security.md)

Status: adopted and published in v0.5.0; release validation and author review completed.

Problem: model proposals, observations and conversational instructions cannot be trusted as authorization.

Decision: enforce immutable host policy at Runtime dispatch. Use exact operation rules with trusted resolvers and strict argument validation. ASK requires a trusted approval callback; terminal IDs bind responses to pending requests. Reusable grants match the operation and full raw arguments, with Once, Task and Run lifetimes. Base DENY wins. Keep grants outside model history. Revoke all clears grants and fences stale approvals using an epoch; steering invalidates unanswered approval, not existing grants.

Alternatives deferred: model-based permission decisions, tool discovery as enforcement, generic canonicalization, persistent approval checkpoints, dynamic policy rules, per-grant revocation, OS sandbox.

Consequences: explicit authorization and concurrency boundaries, at the cost of serial approval waiting and repeated approvals for semantically equivalent JSON. Already admitted operations may complete; no rollback or general injection immunity. Trusted tool components must agree on operation semantics. See [specification](../specs/005-permission-security.md) and [research](../research/05-permission-security.md).

The author explicitly chose not to introduce a Permission Manager refactor before release. Keep Policy, approval callback and the shared run-owned Grant Store in their current arrangement. The Agent Loop owns task/run transitions, Tool Runtime enforces authorization at dispatch, and CLI controls can revoke the shared store. Revisit consolidation only when a concrete later requirement (such as session persistence) justifies it; do not presume a future architecture.
