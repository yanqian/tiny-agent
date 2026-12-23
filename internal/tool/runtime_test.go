package tool

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"tiny-agent/internal/llm"
)

func TestRuntimeRegistration(t *testing.T) {
	entries := Demo()
	r, err := NewRuntime(entries)
	if err != nil {
		t.Fatal(err)
	}
	for i, def := range r.Definitions() {
		if !reflect.DeepEqual(def, entries[i].Definition) {
			t.Fatalf("definition %d changed", i)
		}
	}
	if len(r.Definitions()) != len(entries) {
		t.Fatal("missing definitions")
	}
	for _, invalid := range [][]Entry{{entries[0], entries[0]}, {{Definition: entries[0].Definition}}, {{Execute: entries[0].Execute}}} {
		if _, err := NewRuntime(invalid); err == nil {
			t.Fatal("invalid registration accepted")
		}
	}
}

func TestRuntimeDispatch(t *testing.T) {
	r, err := NewRuntime(Demo())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, args, want string }{
		{"read_metric", `{"name":"demo-42"}`, "error: metric not found"},
		{"missing", `{}`, "error: unknown tool"},
		{"read_metric", `{"name":1}`, "error: invalid arguments"},
		{"read_metric", `{"name":"checkout_errors"}`, "120 failed checkout requests in the last 5 minutes; this is a request count, not a unique user count."},
	} {
		got, err := r.Execute(context.Background(), llm.Call{Function: llm.Function{Name: tc.name, Arguments: tc.args}})
		if err != nil || got != tc.want {
			t.Fatalf("%s: got %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestRuntimeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entries := Demo()
	called := false
	entries[0].Execute = func(context.Context, string) (string, error) { called = true; cancel(); return "ignored", nil }
	r, err := NewRuntime(entries)
	if err != nil {
		t.Fatal(err)
	}
	call := llm.Call{Function: llm.Function{Name: "read_incident"}}
	if _, err := r.Execute(ctx, call); !errors.Is(err, context.Canceled) || !called {
		t.Fatalf("called=%v err=%v", called, err)
	}
	called = false
	if _, err := r.Execute(ctx, call); !errors.Is(err, context.Canceled) || called {
		t.Fatalf("called=%v err=%v", called, err)
	}
}

func TestRuntimeExecutionMetadata(t *testing.T) {
	r, err := NewRuntime(Demo())
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []ResultFormat{TextResult, StructuredResult} {
		for _, tc := range []struct{ name, args, code string }{
			{"read_metric", `{"name":"missing"}`, "METRIC_NOT_FOUND"},
			{"read_metric", `{"name":1}`, "INVALID_ARGUMENTS"},
			{"missing", `{}`, "UNKNOWN_TOOL"},
			{"read_metric", `{"name":"checkout_errors"}`, ""},
		} {
			call := llm.Call{Function: llm.Function{Name: tc.name, Arguments: tc.args}}
			result, err := r.ExecuteResult(context.Background(), call, format, "")
			observation, oldErr := r.ExecuteWithFormat(context.Background(), call, format)
			if err != nil || oldErr != nil || result.FailureCode != tc.code || result.Observation != observation {
				t.Fatalf("result=%+v err=%v old=%q oldErr=%v", result, err, observation, oldErr)
			}
		}
	}
}
