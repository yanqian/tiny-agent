package tool

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"tiny-agent/internal/llm"
)

func TestStructuredFailure(t *testing.T) {
	r, err := NewRuntime(Demo())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, args, code, message string
	}{
		{"read_metric", `{"name":"demo-42"}`, "METRIC_NOT_FOUND", "metric not found"},
		{"read_incident", `{"id":"missing"}`, "INCIDENT_NOT_FOUND", "incident not found"},
		{"read_metric", "not-json", "INVALID_ARGUMENTS", "invalid arguments"},
		{"missing", "{}", "UNKNOWN_TOOL", "unknown tool"},
	} {
		call := llm.Call{Function: llm.Function{Name: tc.name, Arguments: tc.args}}
		got, err := r.ExecuteWithFormat(context.Background(), call, StructuredResult)
		if err != nil {
			t.Fatal(err)
		}
		var observation errorObservation
		if err := json.Unmarshal([]byte(got), &observation); err != nil {
			t.Fatal(err)
		}
		if observation.Status != "error" || observation.Tool != tc.name || observation.Arguments != tc.args || observation.Error.Code != tc.code || observation.Error.Message != tc.message {
			t.Fatalf("unexpected observation: %s", got)
		}
		plain, err := r.Execute(context.Background(), call)
		if err != nil || plain != "error: "+tc.message {
			t.Fatalf("text observation changed: %q, %v", plain, err)
		}
	}
}

func TestStructuredSuccessAndCancellation(t *testing.T) {
	r, err := NewRuntime(Demo())
	if err != nil {
		t.Fatal(err)
	}
	call := llm.Call{Function: llm.Function{Name: "read_metric", Arguments: `{"name":"checkout_errors"}`}}
	plain, err := r.Execute(context.Background(), call)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ExecuteWithFormat(context.Background(), call, StructuredResult)
	if err != nil || got != plain {
		t.Fatalf("success observation changed: %q, %v", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.ExecuteWithFormat(ctx, call, StructuredResult); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestParseResultFormat(t *testing.T) {
	for _, value := range []string{"text", "structured"} {
		if got, err := ParseResultFormat(value); err != nil || string(got) != value {
			t.Fatalf("%q: %v", got, err)
		}
	}
	if _, err := ParseResultFormat("unknown"); err == nil {
		t.Fatal("expected invalid format to fail")
	}
}
