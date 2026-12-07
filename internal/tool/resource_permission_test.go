package tool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

func TestPermissionResourceScope(t *testing.T) {
	entries := Demo()
	calls := 0
	run := entries[0].Execute
	entries[0].Execute = func(ctx context.Context, raw string) (string, error) {
		calls++
		return run(ctx, raw)
	}
	policy := permission.NewResourcePolicy(permission.Operation{Tool: "read_incident", Action: "read", Resource: "incident/demo-42"})
	r, err := NewRestrictedRuntime(entries, policy)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args string
		code string
	}{
		{`{"id":"demo-42"}`, ""},
		{`{"id":"demo-43"}`, "PERMISSION_DENIED"},
		{`{"id":"demo-42","id":"demo-43"}`, "INVALID_ARGUMENTS"},
		{`{"id":"demo-43","id":"demo-42"}`, "INVALID_ARGUMENTS"},
		{`{"id":"demo-42","id":"demo-42"}`, "INVALID_ARGUMENTS"},
		{`{"id":"demo-42","resource":"incident/demo-43"}`, "INVALID_ARGUMENTS"},
		{`{"id":"demo-42"} {}`, "INVALID_ARGUMENTS"},
		{`{"id":null}`, "INVALID_ARGUMENTS"},
		{`{"id":42}`, "INVALID_ARGUMENTS"},
		{`{"id":""}`, "INVALID_ARGUMENTS"},
		{`{}`, "INVALID_ARGUMENTS"},
		{`["demo-42"]`, "INVALID_ARGUMENTS"},
		{`{"id":"demo-4\u0032"}`, ""},
	} {
		before := calls
		got, err := r.ExecuteWithFormat(context.Background(), llm.Call{Function: llm.Function{Name: "read_incident", Arguments: tc.args}}, StructuredResult)
		if err != nil {
			t.Fatal(err)
		}
		if tc.code == "" {
			if calls != before+1 || !strings.Contains(got, "Checkout requests are failing") {
				t.Fatalf("args=%s result=%q calls=%d", tc.args, got, calls)
			}
		} else {
			var obs errorObservation
			if err := json.Unmarshal([]byte(got), &obs); err != nil || obs.Error.Code != tc.code || calls != before {
				t.Fatalf("args=%s result=%q calls=%d err=%v", tc.args, got, calls, err)
			}
		}
	}
	// A broad policy can read the second real fixture; it is not merely missing.
	broad, err := NewRestrictedRuntime(Demo(), permission.NewPolicy("read_incident"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := broad.Execute(context.Background(), llm.Call{Function: llm.Function{Name: "read_incident", Arguments: `{"id":"demo-43"}`}})
	if err != nil || !strings.Contains(got, "secondary-region") {
		t.Fatalf("result=%q err=%v", got, err)
	}
}

func TestPermissionResourceResolverFailsClosed(t *testing.T) {
	for _, resolve := range []ResolveOperation{
		nil,
		func(string) (permission.Operation, error) {
			return permission.Operation{Tool: "read_metric", Action: "read", Resource: "incident/demo-42"}, nil
		},
	} {
		entries := Demo()
		entries[0].Resolve = resolve
		entries[0].Execute = func(context.Context, string) (string, error) {
			t.Fatal("unresolved handler executed")
			return "", nil
		}
		policy := permission.NewResourcePolicy(
			permission.Operation{Tool: "read_incident", Action: "read", Resource: "incident/demo-42"},
			permission.Operation{Tool: "read_metric", Action: "read", Resource: "incident/demo-42"},
		)
		r, err := NewRestrictedRuntime(entries, policy)
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Execute(context.Background(), llm.Call{Function: llm.Function{Name: "read_incident", Arguments: `{"id":"demo-42"}`}})
		if err != nil || !strings.Contains(got, "denied") {
			t.Fatalf("result=%q err=%v", got, err)
		}
	}
}
