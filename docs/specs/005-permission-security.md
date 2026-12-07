# Part 5 — Permission & Security

Status: Phase 5A CI and observed live experiment passed; Phase 5B implementation, validation pending.

- The model proposes a tool call; Runtime authorizes it before invoking its registered handler.
- Phase 5A Policy is an immutable tool-name allowlist. Every unlisted name is denied; only explicit Allow permits dispatch. NewRestrictedRuntime requires a non-nil policy. Unknown tools return UNKNOWN_TOOL without invoking a handler.
- NewRuntime maintains historical registered-tool compatibility by constructing an explicit allowlist. Agent.Permission nil selects that compatibility path; a non-nil policy selects restricted dispatch. The CLI always supplies an explicit policy: demo (the two existing read tools), incident-only, incident-42-only, or deny-all. Unknown CLI policy modes fail.
- Definitions are not filtered by the policy. Discovery is not authorization.
- Denied operations return PERMISSION_DENIED through the existing tool-failure observation format. Agent retains call correlation and the normal model-call budget. The handler is never invoked for a denied call. Both Runtime.Execute and ExecuteWithFormat share the same gate.
- Policy is controlled by trusted host code, never by user-message interpretation or model-generated fields. Phase 5A demonstrates tool-name enforcement; Phase 5B adds exact resource authorization below.
- No ASK, grants, runtime policy mutation, side-effect tools, persistent state, or sandbox yet. Enforcement applies to Runtime dispatch, not arbitrary Go code or direct handler calls.

Validation: explicit allow/deny, empty policy, missing restricted policy, both result formats and execution methods, unchanged definitions, correlated denial and repeated model retries.

## Phase 5B: exact operations

- An Operation consists of Tool, Action, Resource. NewResourcePolicy allows only exact listed operations. The incident-42-only CLI mode grants read_incident/read/incident/demo-42, and no metric or other incident.
- For tools with resource rules and without a whole-tool grant, Runtime resolves the operation using a trusted registered resolver before executing. An absent resolver, mismatched tool name, incomplete operation or unlisted operation cannot authorize dispatch. Resolver errors become failure observations without invoking the handler. A wholly unlisted tool is denied without parsing its arguments.
- Existing whole-tool policies preserve their semantics. The two demo read tools derive the exact resource from a strict single-field JSON parser also used by their handlers. Duplicate keys (including equivalent escaped keys), extra fields, trailing values, non-string and empty arguments are rejected. Authorization and execution use the same immutable raw argument string and parser; trusted resolvers must match handler semantics. This does not sandbox arbitrary handlers.
- Demo-42 behavior is unchanged. Demo-43 is a second synthetic incident with distinct text and the same related metric. Tool schemas remain unchanged. No real external effects.
- Validation: resource allow/deny, fixture existence under broader policy, malformed and ambiguous argument rejection, missing/mismatched resolver, retries and call correlation, historical regressions.
