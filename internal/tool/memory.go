package tool

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/memory"
	"tiny-agent/internal/permission"
)

// SaveMemory creates a durable record. Unlike read-only tools, it is not
// replay safe; a repeated invocation could add a duplicate record.
func SaveMemory(store *memory.Store) Entry {
	return Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{
			Name: "save_memory", Description: "Save a concise, durable fact or preference for future conversations when the user asks you to remember it or you have good evidence it will be useful later. Do not save secrets, temporary task instructions, transient external state, or duplicate memories. Origin describes whether the user requested saving or you inferred it. This adds a new record; it does not update or delete existing memories.",
			Parameters: json.RawMessage(`{"type":"object","properties":{"content":{"type":"string"},"origin":{"type":"string","enum":["user_requested","agent_inferred"]}},"required":["content","origin"],"additionalProperties":false}`),
		}},
		Resolve: func(raw string) (permission.Operation, error) {
			if _, _, err := memoryArguments(raw); err != nil {
				return permission.Operation{}, err
			}
			return permission.Operation{Tool: "save_memory", Action: "create", Resource: "memory/local"}, nil
		},
		Execute: func(ctx context.Context, raw string) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			content, origin, err := memoryArguments(raw)
			if err != nil {
				return "", err
			}
			record, err := store.Add(content, origin)
			if err != nil {
				return "", err
			}
			return "Saved memory " + record.ID, nil
		},
	}
}

// memoryArguments rejects unknown and duplicate fields, and trailing values.
func memoryArguments(raw string) (string, memory.Origin, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	invalid := &Failure{Code: "INVALID_ARGUMENTS", Message: "expected nonempty content and origin (user_requested or agent_inferred)"}
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return "", "", invalid
	}
	args := make(map[string]string, 2)
	for d.More() {
		key, err := d.Token()
		field, ok := key.(string)
		if err != nil || !ok || (field != "content" && field != "origin") {
			return "", "", invalid
		}
		if _, exists := args[field]; exists {
			return "", "", invalid
		}
		value, err := d.Token()
		s, ok := value.(string)
		if err != nil || !ok || strings.TrimSpace(s) == "" {
			return "", "", invalid
		}
		args[field] = s
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return "", "", invalid
	}
	var extra any
	origin := memory.Origin(args["origin"])
	if d.Decode(&extra) != io.EOF || len(args) != 2 || !origin.Valid() {
		return "", "", invalid
	}
	return args["content"], origin, nil
}
