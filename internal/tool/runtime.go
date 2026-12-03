package tool

import (
	"context"
	"errors"

	"tiny-agent/internal/llm"
)

// Runtime owns registration and dispatch for one agent run.
// The agent still controls call order and observation history.
type Runtime struct {
	handlers    map[string]Handler
	definitions []llm.Tool
}

func NewRuntime(entries []Entry) (*Runtime, error) {
	r := &Runtime{handlers: make(map[string]Handler), definitions: make([]llm.Tool, 0, len(entries))}
	for _, entry := range entries {
		name := entry.Definition.Function.Name
		if name == "" || entry.Execute == nil || r.handlers[name] != nil {
			return nil, errors.New("invalid or duplicate tool")
		}
		r.handlers[name] = entry.Execute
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
	if err := ctx.Err(); err != nil {
		return "", err
	}
	handler := r.handlers[call.Function.Name]
	if handler == nil {
		return "error: unknown tool", nil
	}
	result, err := handler(ctx, call.Function.Arguments)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "error: " + err.Error(), nil
	}
	return result, nil
}
