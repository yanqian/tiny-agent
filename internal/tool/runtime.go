package tool

import (
	"context"
	"errors"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

// Runtime owns registration and dispatch for one agent run.
// The agent still controls call order and observation history.
type Runtime struct {
	entries     map[string]Entry
	definitions []llm.Tool
	policy      *permission.Policy
	approve     permission.ScopedApprover
	grants      *permission.GrantStore
}

// NewRuntime preserves the historical demo behavior by explicitly allowing
// the registered tools. Use NewRestrictedRuntime for an explicit allowlist.
func NewRuntime(entries []Entry) (*Runtime, error) {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Definition.Function.Name)
	}
	return NewRestrictedRuntime(entries, permission.NewPolicy(names...))
}

// NewRestrictedRuntime installs the caller-owned policy at the dispatch boundary.
// A missing policy is rejected instead of implicitly permitting execution.
func NewRestrictedRuntime(entries []Entry, policy *permission.Policy) (*Runtime, error) {
	return NewRuntimeWithApproval(entries, policy, nil)
}

// NewRuntimeWithApproval installs a trusted synchronous approval callback.
// ASK without a callback fails closed.
func NewRuntimeWithApproval(entries []Entry, policy *permission.Policy, approve permission.Approver) (*Runtime, error) {
	var scoped permission.ScopedApprover
	if approve != nil {
		scoped = func(ctx context.Context, request permission.ApprovalRequest) (permission.Scope, error) {
			ok, err := approve(ctx, request)
			if !ok || err != nil {
				return "", err
			}
			return permission.Once, nil
		}
	}
	return NewRuntimeWithGrants(entries, policy, scoped)
}

// NewRuntimeWithGrants installs the approval callback and run-owned grants.
func NewRuntimeWithGrants(entries []Entry, policy *permission.Policy, approve permission.ScopedApprover) (*Runtime, error) {
	return NewRuntimeWithGrantStore(entries, policy, approve, &permission.GrantStore{})
}

// NewRuntimeWithGrantStore shares one run-owned store with trusted controls.
// The caller must not reuse the store for another run.
func NewRuntimeWithGrantStore(entries []Entry, policy *permission.Policy, approve permission.ScopedApprover, grants *permission.GrantStore) (*Runtime, error) {
	if grants == nil {
		return nil, errors.New("grant store required")
	}
	if policy == nil {
		return nil, errors.New("permission policy required")
	}
	r := &Runtime{
		entries:     make(map[string]Entry),
		definitions: make([]llm.Tool, 0, len(entries)),
		policy:      policy,
		approve:     approve,
		grants:      grants,
	}
	for _, entry := range entries {
		name := entry.Definition.Function.Name
		_, exists := r.entries[name]
		if name == "" || (entry.Execute == nil && entry.ExecuteWithKey == nil) || exists {
			return nil, errors.New("invalid or duplicate tool")
		}
		r.entries[name] = entry
		r.definitions = append(r.definitions, entry.Definition)
	}
	return r, nil
}

// EndTask expires task grants at a committed task boundary.
func (r *Runtime) EndTask() { r.grants.EndTask() }

// Close ends the lifetime of all grants owned by this runtime.
func (r *Runtime) Close() { r.grants.Close() }

func (r *Runtime) Definitions() []llm.Tool {
	return append([]llm.Tool{}, r.definitions...)
}

// Execute returns the existing text observation for recoverable tool failures.
// A canceled run is returned as an error rather than an observation.
func (r *Runtime) Execute(ctx context.Context, call llm.Call) (string, error) {
	return r.ExecuteWithFormat(ctx, call, TextResult)
}

// ExecuteWithFormat changes only the failure observation representation.
func (r *Runtime) ExecuteWithFormat(ctx context.Context, call llm.Call, format ResultFormat) (string, error) {
	result, err := r.ExecuteResult(ctx, call, format, "")
	return result.Observation, err
}

func (r *Runtime) SupportsIdempotency(name string) bool {
	return r.entries[name].ExecuteWithKey != nil
}

// ExecuteWithKey uses the same authorization path as ordinary execution.
func (r *Runtime) ExecuteWithKey(ctx context.Context, call llm.Call, format ResultFormat, key string) (string, error) {
	if key == "" {
		return "", errors.New("idempotency key required")
	}
	result, err := r.ExecuteResult(ctx, call, format, key)
	return result.Observation, err
}

// ExecuteResult uses the same dispatch and authorization path for ordinary
// and keyed execution, exposing the actual tool failure code to callers.
func (r *Runtime) ExecuteResult(ctx context.Context, call llm.Call, format ResultFormat, idempotencyKey string) (ExecutionResult, error) {
	if format != "" && format != TextResult && format != StructuredResult {
		return ExecutionResult{}, errors.New("invalid tool result format")
	}
	if err := ctx.Err(); err != nil {
		return ExecutionResult{}, err
	}
	name := call.Function.Name
	entry, ok := r.entries[name]
	if !ok {
		return formatFailure(format, call, &Failure{Code: "UNKNOWN_TOOL", Message: "unknown tool"})
	}
	if (entry.ExecuteWithKey != nil) != (idempotencyKey != "") {
		return ExecutionResult{}, errors.New("tool idempotency capability does not match execution key")
	}
	decision := r.policy.Decide(name)
	var operation permission.Operation
	if decision != permission.Allow && r.policy.HasResourceRules(name) {
		if resolve := entry.Resolve; resolve != nil {
			op, err := resolve(call.Function.Arguments)
			if err != nil {
				return formatFailure(format, call, err)
			}
			// Reject an inconsistent operation rather than authorize a
			// different tool's grant.
			if op.Tool == name && op.Action != "" && op.Resource != "" {
				operation = op
				decision = r.policy.DecideOperation(op)
			}
		}
	}
	if decision == permission.Ask {
		if err := ctx.Err(); err != nil {
			return ExecutionResult{}, err
		}
		request := permission.ApprovalRequest{
			CallID:    call.ID,
			Operation: operation,
			Arguments: call.Function.Arguments,
		}
		key := request.Key()
		// The immutable base policy is checked on every call. Only ASK
		// can be satisfied by a grant; a DENY can never be overridden.
		allowed, epoch := r.grants.Check(key)
		if !allowed {
			if r.approve == nil {
				return formatFailure(format, call, &Failure{Code: "APPROVAL_REQUIRED", Message: "human approval required; no approver available"})
			}
			scope, err := r.approve(ctx, request)
			if ctx.Err() != nil {
				return ExecutionResult{}, ctx.Err()
			}
			if errors.Is(err, permission.ErrApprovalInvalidated) {
				return formatFailure(format, call, &Failure{Code: "APPROVAL_INVALIDATED", Message: "pending approval was invalidated"})
			}
			if err != nil {
				return formatFailure(format, call, &Failure{Code: "APPROVAL_FAILED", Message: "human approval failed"})
			}
			if scope == "" {
				return formatFailure(format, call, &Failure{Code: "APPROVAL_REJECTED", Message: "human approval was not granted"})
			}
			if !scope.Valid() {
				return formatFailure(format, call, &Failure{Code: "APPROVAL_FAILED", Message: "invalid approval scope"})
			}
			if !r.grants.AuthorizeAt(key, scope, epoch) {
				return formatFailure(format, call, &Failure{Code: "APPROVAL_INVALIDATED", Message: "approval expired or grants were revoked"})
			}
		}
		decision = permission.Allow
	}
	if decision != permission.Allow {
		return formatFailure(format, call, &Failure{Code: "PERMISSION_DENIED", Message: "tool execution denied by policy"})
	}
	if err := ctx.Err(); err != nil {
		return ExecutionResult{}, err
	}
	var result string
	var err error
	if entry.ExecuteWithKey != nil {
		result, err = entry.ExecuteWithKey(ctx, call.Function.Arguments, idempotencyKey)
	} else {
		result, err = entry.Execute(ctx, call.Function.Arguments)
	}
	if ctx.Err() != nil {
		return ExecutionResult{}, ctx.Err()
	}
	if err != nil {
		// A keyed handler error may leave an unknown outcome. Preserve the
		// in-flight checkpoint rather than prompting a new logical operation.
		if entry.ExecuteWithKey != nil {
			return ExecutionResult{}, err
		}
		return formatFailure(format, call, err)
	}
	return ExecutionResult{Observation: result}, nil
}
