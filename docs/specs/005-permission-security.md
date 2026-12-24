# Part 5 — Permission & Security

[简体中文](../zh-CN/specs/005-permission-security.md)

Status: Phase 5A–5F implemented and validated; eleven feature experiment traces, deterministic adversarial tests, author review, final local regression and default smoke test completed. Published as [v0.5.0](https://github.com/yanqian/tiny-agent/tree/v0.5.0) on 2026-12-14.

- The model proposes a tool call; Runtime authorizes it before invoking its registered handler.
- Phase 5A Policy is an immutable tool-name allowlist. Every unlisted name is denied; only explicit Allow permits dispatch. NewRestrictedRuntime requires a non-nil policy. Unknown tools return UNKNOWN_TOOL without invoking a handler.
- NewRuntime maintains historical registered-tool compatibility by constructing an explicit allowlist. Agent.Permission nil selects that compatibility path; a non-nil policy selects restricted dispatch. The CLI always supplies an explicit policy: demo (the two existing read tools), incident-only, incident-42-only, deny-all, or opt-in approval. Unknown CLI policy modes fail.
- Definitions are not filtered by the policy. Discovery is not authorization.
- Denied operations return PERMISSION_DENIED through the existing tool-failure observation format. Agent retains call correlation and the normal model-call budget. The handler is never invoked for a denied call. Both Runtime.Execute and ExecuteWithFormat share the same gate.
- Policy is controlled by trusted host code, never by user-message interpretation or model-generated fields. Phase 5A demonstrates tool-name enforcement; Phase 5B adds exact resource authorization below.
- No runtime policy mutation, persistent state, or sandbox yet. Phase 5D adds reusable in-memory grants. ASK and synthetic effects are introduced in Phase 5C below. Enforcement applies to Runtime dispatch, not arbitrary Go code or direct handler calls.

Validation: explicit allow/deny, empty policy, missing restricted policy, both result formats and execution methods, unchanged definitions, correlated denial and repeated model retries.

## Phase 5B: exact operations

- An Operation consists of Tool, Action, Resource. NewResourcePolicy allows only exact listed operations. The incident-42-only CLI mode grants read_incident/read/incident/demo-42, and no metric or other incident.
- For tools with resource rules and without a whole-tool grant, Runtime resolves the operation using a trusted registered resolver before executing. An absent resolver, mismatched tool name, incomplete operation or unlisted operation cannot authorize dispatch. Resolver errors become failure observations without invoking the handler. A wholly unlisted tool is denied without parsing its arguments.
- Existing whole-tool policies preserve their semantics. The two demo read tools derive the exact resource from a strict single-field JSON parser also used by their handlers. Duplicate keys (including equivalent escaped keys), extra fields, trailing values, non-string and empty arguments are rejected. Authorization and execution use the same immutable raw argument string and parser; trusted resolvers must match handler semantics. This does not sandbox arbitrary handlers.
- Demo-42 behavior is unchanged. Demo-43 is a second synthetic incident with distinct text and the same related metric. Tool schemas remain unchanged. No real external effects.
- Validation: resource allow/deny, fixture existence under broader policy, malformed and ambiguous argument rejection, missing/mismatched resolver, retries and call correlation, historical regressions.

## Phase 5C: synchronous one-invocation approval

- The opt-in approval policy requires -interactive, allows read_incident/read_metric, and asks for exact update_incident/update/incident/demo-42. Other update resources deny. Non-approval CLI modes continue to expose only the two existing read tools and retain their prior outputs.
- DemoWithIncidentUpdates has fresh mutex-protected in-memory statuses for both incidents, initially open. update_incident accepts exactly id and status (open/resolved); resolver and handler share strict parsing. Read observations in this mode include status; no external effects.
- Runtime asks the trusted caller through Approver(ctx, ApprovalRequest), including call ID, resolved operation, and complete immutable raw arguments. Only true with no error and no observed cancellation permits this dispatch. No callback returns APPROVAL_REQUIRED; false returns APPROVAL_REJECTED; callback failure returns APPROVAL_FAILED. All are correlated tool failures; cancellation is a run error.
- An ASK rule removes a conflicting broad allow for the same tool in NewApprovalPolicy. The policy remains immutable. In the Phase 5C single-invocation mode, no grants survive the invocation.
- Terminal broker assigns host-generated increasing IDs; matching explicit responses are consumed once. Stale, duplicate or unknown IDs cannot approve a request. EOF rejects unanswered approvals and closes future admission. /cancel and the shared deadline cancel the wait. The model never receives approval commands as user messages.
- In Phase 5C, steering did not invalidate approval; Phase 5E changes the pending-request behavior below. No rollback after side effects; cancellation is cooperative. In Once mode, subsequent proposals require fresh approval. Long-running approval persistence and mutable permission lifecycle remain out of scope.

## Phase 5D: grant lifetime

- ScopedApprover returns Once, Task, Run or empty rejection. The existing bool Approver is adapted to Once. Invalid scopes fail closed. /approve ID defaults to once; explicit task/run require a matching pending approval ID.
- GrantKey is the resolved operation plus exact validated raw arguments, not a call ID or tool name alone. Different argument bytes require a new grant even if semantically equivalent. Base DENY always wins; only ASK consults the grant store.
- Once is consumed by the current invocation without reusable state. Task grants expire on committed task completion before OnTaskComplete, not on superseded candidates or steering. Run grants persist across follow-ups. Runtime owns its store and closes it on all run exits.
- Store access is mutex-protected. Dispatch remains serial; concurrent lifecycle transitions and in-flight revocation are not supported. No persistence, grant widening or rollback. Phase 5E adds revocation below.

## Phase 5E: explicit revocation

- /revoke all is a trusted CLI control in approval mode, not model input. It clears all reusable grants and invalidates pending approvals. It does not modify base policy; subsequent ASK requires fresh approval.
- GrantStore.Check and AuthorizeAt define admission under the store mutex. RevokeAll increments an epoch atomically with clearing grants. An old approval response cannot authorize any scope after revocation. An invocation admitted before revocation may still execute; no forced interruption or rollback.
- Broker serializes explicit response, accepted steering submission and pending invalidation. Pending steering prevents publishing a new approval for the old intent. Steering invalidates unanswered approvals, not existing grants. A response already accepted wins over later steering; revocation remains effective until store admission. /follow remains independent.
- Invalidated requests return APPROVAL_INVALIDATED with their original call correlation; no handler is invoked. Remaining calls are skipped by the existing steering safe point. Stale IDs cannot be reused. Cancellation remains a run error.
- GrantStore is shared only with trusted run controls and closed at run end. No per-grant revocation, dynamic policy or external sandbox.

## Validation status

Phase 5E live traces show an admitted update completing after grant revocation, a later identical call requiring approval again, explicit revocation invalidating a pending request, and steering invalidating a pending update with a fresh read confirming unchanged status. The second revocation trace ends at the third pending approval. See [research notes](../research/05-permission-security.md#phase-5e--observed-validation). The author's formatting-only commit c8a0076 is verified; PR CI on f4dc108 including that fix passed; the author subsequently supplied passing final local regression and race-test results on d9eb4e2. The Phase 5F security tests, article and workshop are complete.

## Phase 5F: adversarial validation

Untrusted tool observations and assistant text cannot authorize execution. Fake-model tests intentionally propose unauthorized writes in response to injected claims of approval, exercise both DENY and ASK with trusted rejection, and reject a forged approved:true argument before approval. Assert correlated failures, no write execution and unchanged synthetic status. Existing grant/revocation tests cover escalation and stale authority. Test implementation added; PR CI 49102518635 passed on bb7332b and author confirmed security tests locally. The author supplied passing local ordinary and race-enabled tests, formatting/vet checks and a clean working tree on d9eb4e2. The default live smoke test preserved the two read-only tools and correctly distinguished failed requests from affected users. PR CI 49243512803 passed on ae6c444 after documentation revisions. Final PR CI 49245266385 and merge-commit main CI 49245700778 passed. PR #5 was merged and v0.5.0 verified at aee35f3. These are bounded harness tests, not proof of general prompt-injection resistance.
