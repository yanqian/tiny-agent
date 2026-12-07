# Part 5 — Permission & Security

Status: Phase 5A initial implementation; validation pending.

- The model proposes a tool call; Runtime authorizes it before invoking its registered handler.
- Initial Policy is an immutable tool-name allowlist. Every unlisted name is denied; only explicit Allow permits dispatch. NewRestrictedRuntime requires a non-nil policy. Unknown tools return UNKNOWN_TOOL without invoking a handler.
- NewRuntime maintains historical registered-tool compatibility by constructing an explicit allowlist. Agent.Permission nil selects that compatibility path; a non-nil policy selects restricted dispatch. The CLI always supplies an explicit policy: demo (the two existing read tools), incident-only, or deny-all. Unknown CLI policy modes fail.
- Definitions are not filtered by the policy. Discovery is not authorization.
- Denied operations return PERMISSION_DENIED through the existing tool-failure observation format. Agent retains call correlation and the normal model-call budget. The handler is never invoked for a denied call. Both Runtime.Execute and ExecuteWithFormat share the same gate.
- Policy is controlled by trusted host code, never by user-message interpretation or model-generated fields. This is a tool-name-only experiment, not a resource or argument authorization mechanism.
- No ASK, grants, runtime policy mutation, side-effect tools, persistent state, or sandbox yet. Enforcement applies to Runtime dispatch, not arbitrary Go code or direct handler calls.

Validation: explicit allow/deny, empty policy, missing restricted policy, both result formats and execution methods, unchanged definitions, correlated denial and repeated model retries.
