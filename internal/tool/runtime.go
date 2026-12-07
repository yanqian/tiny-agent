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
	handlers    map[string]Handler
	resolvers   map[string]ResolveOperation
	definitions []llm.Tool
	policy      *permission.Policy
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
	if policy == nil {
		return nil, errors.New("permission policy required")
	}
	r := &Runtime{
		handlers:    make(map[string]Handler),
		resolvers:   make(map[string]ResolveOperation),
		definitions: make([]llm.Tool, 0, len(entries)),
		policy:      policy,
	}
	for _, entry := range entries {
		name := entry.Definition.Function.Name
		if name == "" || entry.Execute == nil || r.handlers[name] != nil {
			return nil, errors.New("invalid or duplicate tool")
		}
		r.handlers[name] = entry.Execute
		r.resolvers[name] = entry.Resolve
		r.definitions = append(r.definitions, entry.Definition)
	}
	return r, nil
}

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
	if format != "" && format != TextResult && format != StructuredResult {
		return "", errors.New("invalid tool result format")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	handler := r.handlers[call.Function.Name]
	if handler == nil {
		return formatFailure(format, call, &Failure{Code: "UNKNOWN_TOOL", Message: "unknown tool"})
	}
	name := call.Function.Name
	decision := r.policy.Decide(name)
	if decision != permission.Allow && r.policy.HasResourceRules(name) {
		if resolve := r.resolvers[name]; resolve != nil {
			op, err := resolve(call.Function.Arguments)
			if err != nil {
				return formatFailure(format, call, err)
			}
			// Reject an inconsistent operation rather than authorize a
			// different tool's grant.
			if op.Tool == name && op.Action != "" && op.Resource != "" {
				decision = r.policy.DecideOperation(op)
			}
		}
	}
	if decision != permission.Allow {
		return formatFailure(format, call, &Failure{Code: "PERMISSION_DENIED", Message: "tool execution denied by policy"})
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	result, err := handler(ctx, call.Function.Arguments)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return formatFailure(format, call, err)
	}
	return result, nil
}
