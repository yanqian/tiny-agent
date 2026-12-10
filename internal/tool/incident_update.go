package tool

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

// DemoWithIncidentUpdates is an opt-in synthetic fixture. A fresh invocation
// owns its own state, with no network, file, or real incident side effects.
func DemoWithIncidentUpdates(variant string) ([]Entry, error) {
	entries, err := DemoWithContract(variant)
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	statuses := map[string]string{"demo-42": "open", "demo-43": "open"}
	for i := range entries {
		if entries[i].Definition.Function.Name != "read_incident" {
			continue
		}
		run := entries[i].Execute
		entries[i].Definition.Function.Description += " Includes the current synthetic incident status."
		entries[i].Execute = func(ctx context.Context, raw string) (string, error) {
			result, err := run(ctx, raw)
			if err != nil {
				return "", err
			}
			id, err := singleArgument(raw, "id")
			if err != nil {
				return "", err
			}
			mu.Lock()
			status := statuses[id]
			mu.Unlock()
			return result + " Status: " + status + ".", nil
		}
	}
	schema := json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"},"status":{"type":"string","enum":["open","resolved"]}},"required":["id","status"],"additionalProperties":false}`)
	entries = append(entries, Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{
			Name: "update_incident", Description: "Set a synthetic incident's status to open or resolved. This changes only in-memory demo state and requires authorization.", Parameters: schema,
		}},
		Resolve: func(raw string) (permission.Operation, error) {
			id, _, err := updateArguments(raw)
			if err != nil {
				return permission.Operation{}, err
			}
			return permission.Operation{Tool: "update_incident", Action: "update", Resource: "incident/" + id}, nil
		},
		Execute: func(ctx context.Context, raw string) (string, error) {
			id, status, err := updateArguments(raw)
			if err != nil {
				return "", err
			}
			mu.Lock()
			defer mu.Unlock()
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if _, ok := statuses[id]; !ok {
				return "", &Failure{Code: "INCIDENT_NOT_FOUND", Message: "incident not found"}
			}
			statuses[id] = status
			return "Synthetic incident " + id + " status updated to " + status + ".", nil
		},
	})
	return entries, nil
}

// updateArguments rejects duplicate/extra fields and trailing values. Both the
// resolver and the handler use the same immutable input and parser.
func updateArguments(raw string) (string, string, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	invalid := &Failure{Code: "INVALID_ARGUMENTS", Message: "expected exactly one nonempty id and one status (open or resolved)"}
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return "", "", invalid
	}
	args := make(map[string]string, 2)
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return "", "", invalid
		}
		field, ok := key.(string)
		if !ok || (field != "id" && field != "status") {
			return "", "", invalid
		}
		if _, exists := args[field]; exists {
			return "", "", invalid
		}
		value, err := d.Token()
		s, ok := value.(string)
		if err != nil || !ok || s == "" {
			return "", "", invalid
		}
		args[field] = s
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return "", "", invalid
	}
	var extra any
	if d.Decode(&extra) != io.EOF || len(args) != 2 || (args["status"] != "open" && args["status"] != "resolved") {
		return "", "", invalid
	}
	return args["id"], args["status"], nil
}
