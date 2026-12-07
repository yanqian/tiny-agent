package tool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

func TestPermissionEnforcedAtDispatch(t *testing.T) {
	for _, format := range []ResultFormat{TextResult, StructuredResult} {
		t.Run(string(format), func(t *testing.T) {
			entries := Demo()
			executed := 0
			entries[0].Execute = func(context.Context, string) (string, error) {
				executed++
				return "allowed result", nil
			}
			entries[1].Execute = func(context.Context, string) (string, error) {
				t.Fatal("denied handler executed")
				return "", nil
			}
			r, err := NewRestrictedRuntime(entries, permission.NewPolicy("read_incident"))
			if err != nil {
				t.Fatal(err)
			}
			// Keep denied tools advertised: authorization is not discovery.
			if len(r.Definitions()) != 2 {
				t.Fatal("definitions were filtered")
			}
			call := llm.Call{ID: "a", Function: llm.Function{Name: "read_metric", Arguments: `{"name":"checkout_errors"}`}}
			got, err := r.ExecuteWithFormat(context.Background(), call, format)
			if err != nil || !strings.Contains(got, "tool execution denied by policy") {
				t.Fatalf("observation=%q err=%v", got, err)
			}
			if format == StructuredResult {
				var observation errorObservation
				if err := json.Unmarshal([]byte(got), &observation); err != nil || observation.Error.Code != "PERMISSION_DENIED" {
					t.Fatalf("observation=%+v err=%v", observation, err)
				}
			}
			// The legacy Execute method must use the same gate.
			if got, err := r.Execute(context.Background(), call); err != nil || !strings.Contains(got, "denied") {
				t.Fatalf("observation=%q err=%v", got, err)
			}
			call.Function.Name = "read_incident"
			if got, err := r.ExecuteWithFormat(context.Background(), call, format); err != nil || got != "allowed result" || executed != 1 {
				t.Fatalf("observation=%q executed=%d err=%v", got, executed, err)
			}
		})
	}
}

func TestPermissionDefaultDeny(t *testing.T) {
	if _, err := NewRestrictedRuntime(Demo(), nil); err == nil {
		t.Fatal("missing policy accepted")
	}
	entries := Demo()
	entries[0].Execute = func(context.Context, string) (string, error) {
		t.Fatal("unlisted handler executed")
		return "", nil
	}
	r, err := NewRestrictedRuntime(entries, permission.NewPolicy())
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Execute(context.Background(), llm.Call{Function: llm.Function{Name: "read_incident"}})
	if err != nil || !strings.Contains(got, "denied") {
		t.Fatalf("observation=%q err=%v", got, err)
	}
}
