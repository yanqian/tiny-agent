package tool

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

type Handler func(context.Context, string) (string, error)

// IdempotentHandler must honor the supplied key for the same request and
// external service scope. The key is trusted harness metadata, not LLM input.
type IdempotentHandler func(ctx context.Context, args, key string) (string, error)

// ResolveOperation validates the arguments without executing the handler.
// It must identify exactly the resource the registered handler will use.
type ResolveOperation func(string) (permission.Operation, error)

type Entry struct {
	Definition     llm.Tool
	Execute        Handler
	Resolve        ResolveOperation
	ReplaySafe     bool // explicitly read-only; false by default
	ExecuteWithKey IdempotentHandler
}

func Demo() []Entry {
	incident := entry("read_incident", "Read a synthetic incident record by incident ID.", "id", "incident", func(id string) (string, error) {
		switch id {
		case "demo-42":
			return "Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors.", nil
		case "demo-43":
			return "Synthetic secondary-region incident: checkout retries are increasing. Affected user count is unknown. Related metric: checkout_errors.", nil
		default:
			return "", &Failure{Code: "INCIDENT_NOT_FOUND", Message: "incident not found"}
		}
	})
	incident.ReplaySafe = true
	metric := entry("read_metric", "Read a synthetic metric by name.", "name", "metric", func(name string) (string, error) {
		if name != "checkout_errors" {
			return "", &Failure{Code: "METRIC_NOT_FOUND", Message: "metric not found"}
		}
		return "120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count.", nil
	})
	metric.ReplaySafe = true
	return []Entry{incident, metric}
}

func entry(name, description, field, resourceType string, run func(string) (string, error)) Entry {
	schema, _ := json.Marshal(map[string]any{
		"type":                 "object",
		"properties":           map[string]any{field: map[string]string{"type": "string"}},
		"required":             []string{field},
		"additionalProperties": false,
	})
	return Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{Name: name, Description: description, Parameters: schema}},
		Resolve: func(raw string) (permission.Operation, error) {
			value, err := singleArgument(raw, field)
			if err != nil {
				return permission.Operation{}, err
			}
			return permission.Operation{Tool: name, Action: "read", Resource: resourceType + "/" + value}, nil
		},
		Execute: func(ctx context.Context, raw string) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			value, err := singleArgument(raw, field)
			if err != nil {
				return "", err
			}
			return run(value)
		},
	}
}

// singleArgument accepts exactly one named nonempty string in a JSON object.
// A token-based parser rejects duplicate keys, even if both values match.
// Both authorization and the demo handlers use this same parser.
func singleArgument(raw, field string) (string, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	invalid := &Failure{Code: "INVALID_ARGUMENTS", Message: "invalid arguments"}
	expected := &Failure{Code: "INVALID_ARGUMENTS", Message: "expected exactly one nonempty " + field}
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return "", invalid
	}
	key, err := d.Token()
	if err != nil || key != field {
		return "", expected
	}
	value, err := d.Token()
	if err != nil {
		return "", invalid
	}
	s, ok := value.(string)
	if !ok {
		return "", invalid
	}
	if s == "" || d.More() {
		return "", expected
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return "", invalid
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return "", expected
	}
	return s, nil
}
