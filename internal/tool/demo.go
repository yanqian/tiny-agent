package tool

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"tiny-agent/internal/llm"
)

type Handler func(context.Context, string) (string, error)

type Entry struct {
	Definition llm.Tool
	Execute    Handler
}

func Demo() []Entry {
	return []Entry{
		entry("read_incident", "Read a synthetic incident record by incident ID.", "id", func(id string) (string, error) {
			if id != "demo-42" {
				return "", &Failure{Code: "INCIDENT_NOT_FOUND", Message: "incident not found"}
			}
			return "Checkout requests are failing for some users. Affected user count is unknown. Related metric: checkout_errors.", nil
		}),
		entry("read_metric", "Read a synthetic metric by name.", "name", func(name string) (string, error) {
			if name != "checkout_errors" {
				return "", &Failure{Code: "METRIC_NOT_FOUND", Message: "metric not found"}
			}
			return "120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count.", nil
		}),
	}
}

func entry(name, description, field string, run func(string) (string, error)) Entry {
	schema, _ := json.Marshal(map[string]any{
		"type":                 "object",
		"properties":           map[string]any{field: map[string]string{"type": "string"}},
		"required":             []string{field},
		"additionalProperties": false,
	})
	return Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{Name: name, Description: description, Parameters: schema}},
		Execute: func(ctx context.Context, raw string) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			var args map[string]string
			d := json.NewDecoder(strings.NewReader(raw))
			if err := d.Decode(&args); err != nil {
				return "", &Failure{Code: "INVALID_ARGUMENTS", Message: "invalid arguments"}
			}
			var extra any
			if d.Decode(&extra) != io.EOF || len(args) != 1 || args[field] == "" {
				return "", &Failure{Code: "INVALID_ARGUMENTS", Message: "expected exactly one nonempty " + field}
			}
			return run(args[field])
		},
	}
}
