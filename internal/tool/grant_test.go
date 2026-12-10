package tool

import (
	"context"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

func TestGrantRuntimeScopes(t *testing.T) {
	for _, scope := range []permission.Scope{permission.Once, permission.Task, permission.Run} {
		t.Run(string(scope), func(t *testing.T) {
			entries, err := DemoWithIncidentUpdates("documented")
			if err != nil {
				t.Fatal(err)
			}
			op := permission.Operation{Tool: "update_incident", Action: "update", Resource: "incident/demo-42"}
			p := permission.NewApprovalPolicy(nil, op)
			asked := 0
			r, err := NewRuntimeWithGrants(entries, p, func(_ context.Context, request permission.ApprovalRequest) (permission.Scope, error) {
				asked++
				if request.Operation != op {
					t.Fatal(request)
				}
				return scope, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			call := llm.Call{Function: llm.Function{Name: "update_incident", Arguments: `{"id":"demo-42","status":"resolved"}`}}
			check := func(want string, count int) {
				t.Helper()
				got, err := r.ExecuteWithFormat(context.Background(), call, StructuredResult)
				if err != nil || !strings.Contains(got, want) || asked != count {
					t.Fatalf("got=%q asked=%d want=%q count=%d err=%v", got, asked, want, count, err)
				}
			}
			check("status updated to resolved", 1)
			count := 1
			if scope == permission.Once {
				count++
			}
			check("status updated to resolved", count)
			r.EndTask()
			if scope != permission.Run {
				count++
			}
			check("status updated to resolved", count)
			call.Function.Arguments = `{"id":"demo-42","status":"open"}`
			count++
			check("status updated to open", count)
			call.Function.Arguments = `{"id":"demo-43","status":"resolved"}`
			check("PERMISSION_DENIED", count)
			call.Function.Arguments = `{"id":"demo-42","status":"resolved","status":"open"}`
			check("INVALID_ARGUMENTS", count)
			call.Function.Arguments = `{ "id":"demo-42","status":"resolved" }`
			count++
			check("status updated to resolved", count)
		})
	}
}

func TestGrantInvalidScopeFailsClosed(t *testing.T) {
	entries, err := DemoWithIncidentUpdates("baseline")
	if err != nil {
		t.Fatal(err)
	}
	entries[2].Execute = func(context.Context, string) (string, error) {
		t.Fatal("invalid grant reached handler")
		return "", nil
	}
	p := permission.NewApprovalPolicy(nil, permission.Operation{Tool: "update_incident", Action: "update", Resource: "incident/demo-42"})
	r, err := NewRuntimeWithGrants(entries, p, func(context.Context, permission.ApprovalRequest) (permission.Scope, error) {
		return "persistent", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ExecuteWithFormat(context.Background(), llm.Call{Function: llm.Function{Name: "update_incident", Arguments: `{"id":"demo-42","status":"resolved"}`}}, StructuredResult)
	if err != nil || !strings.Contains(got, "APPROVAL_FAILED") {
		t.Fatalf("got=%q err=%v", got, err)
	}
}
