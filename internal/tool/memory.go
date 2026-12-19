package tool

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/memory"
	"tiny-agent/internal/permission"
)

// SaveMemory creates or updates a durable record. Memory writes are not
// replay safe; the existing recovery restrictions still apply.
func SaveMemory(store *memory.Store) Entry {
	return Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{
			Name: "save_memory", Description: "Save a concise, durable fact or preference when the user asks you to remember it or there is good evidence it will be useful later. Do not save secrets, temporary task instructions, transient external state, or duplicate memories. For a changed long-term preference, supply the existing memory ID to update that record instead of creating a conflicting one. Omit id only for genuinely new information. Origin describes whether the user requested saving or you inferred it.",
			Parameters: json.RawMessage(`{"type":"object","properties":{"id":{"type":"string","description":"Existing memory ID for an update; omit for a new record"},"content":{"type":"string"},"origin":{"type":"string","enum":["user_requested","agent_inferred"]}},"required":["content","origin"],"additionalProperties":false}`),
		}},
		Resolve: func(raw string) (permission.Operation, error) {
			id, _, _, err := memoryArguments(raw)
			if err != nil {
				return permission.Operation{}, err
			}
			if id != "" {
				return permission.Operation{Tool: "save_memory", Action: "update", Resource: "memory/" + id}, nil
			}
			return permission.Operation{Tool: "save_memory", Action: "create", Resource: "memory/local"}, nil
		},
		Execute: func(ctx context.Context, raw string) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			id, content, origin, err := memoryArguments(raw)
			if err != nil {
				return "", err
			}
			if id != "" {
				record, changed, err := store.Update(id, content, origin)
				if err != nil {
					return "", memoryFailure(err)
				}
				if !changed {
					return "Unchanged memory " + record.ID, nil
				}
				return "Updated memory " + record.ID, nil
			}
			record, err := store.Add(content, origin)
			if err != nil {
				return "", err
			}
			return "Saved memory " + record.ID, nil
		},
	}
}

// DeleteMemory removes one identified record. Deletion requires current
// permission and is not declared replay safe.
func DeleteMemory(store *memory.Store) Entry {
	return Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{
			Name: "delete_memory", Description: "Delete one existing memory by its exact ID only when the current user explicitly asks to forget or remove it. Do not delete other memories. This does not erase past conversation history.",
			Parameters: json.RawMessage(`{"type":"object","properties":{"id":{"type":"string"}},"required":["id"],"additionalProperties":false}`),
		}},
		Resolve: func(raw string) (permission.Operation, error) {
			id, err := singleArgument(raw, "id")
			if err != nil {
				return permission.Operation{}, err
			}
			return permission.Operation{Tool: "delete_memory", Action: "delete", Resource: "memory/" + id}, nil
		},
		Execute: func(ctx context.Context, raw string) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			id, err := singleArgument(raw, "id")
			if err != nil {
				return "", err
			}
			if err := store.Delete(id); err != nil {
				return "", memoryFailure(err)
			}
			return "Deleted memory " + id, nil
		},
	}
}

func memoryFailure(err error) error {
	if errors.Is(err, memory.ErrNotFound) {
		return &Failure{Code: "MEMORY_NOT_FOUND", Message: "memory ID not found"}
	}
	return err
}

// memoryArguments rejects unknown and duplicate fields, and trailing values.
// If id is present it must be nonempty; only omission means create.
func memoryArguments(raw string) (string, string, memory.Origin, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	invalid := &Failure{Code: "INVALID_ARGUMENTS", Message: "expected nonempty content and origin (user_requested or agent_inferred), with optional nonempty id"}
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return "", "", "", invalid
	}
	args := make(map[string]string, 3)
	for d.More() {
		key, err := d.Token()
		field, ok := key.(string)
		if err != nil || !ok || (field != "id" && field != "content" && field != "origin") {
			return "", "", "", invalid
		}
		if _, exists := args[field]; exists {
			return "", "", "", invalid
		}
		value, err := d.Token()
		s, ok := value.(string)
		if err != nil || !ok || strings.TrimSpace(s) == "" {
			return "", "", "", invalid
		}
		args[field] = s
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return "", "", "", invalid
	}
	var extra any
	origin := memory.Origin(args["origin"])
	if d.Decode(&extra) != io.EOF || args["content"] == "" || !origin.Valid() {
		return "", "", "", invalid
	}
	return args["id"], args["content"], origin, nil
}
