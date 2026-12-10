package tool

import (
	"context"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

func TestRevocationReasksAfterAdmittedHandler(t *testing.T) {
	store := &permission.GrantStore{}
	entries, err := DemoWithIncidentUpdates("documented")
	if err != nil {
		t.Fatal(err)
	}
	run := entries[2].Execute
	executed := 0
	entries[2].Execute = func(ctx context.Context, raw string) (string, error) {
		executed++
		if executed == 1 {
			// Already admitted: revocation cannot undo this invocation.
			store.RevokeAll()
		}
		return run(ctx, raw)
	}
	asked := 0
	p := permission.NewApprovalPolicy([]string{"read_incident"}, permission.Operation{Tool: "update_incident", Action: "update", Resource: "incident/demo-42"})
	r, err := NewRuntimeWithGrantStore(entries, p, func(context.Context, permission.ApprovalRequest) (permission.Scope, error) {
		asked++
		return permission.Run, nil
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	call := llm.Call{Function: llm.Function{Name: "update_incident", Arguments: `{"id":"demo-42","status":"resolved"}`}}
	for i := 1; i <= 2; i++ {
		got, err := r.Execute(context.Background(), call)
		if err != nil || !strings.Contains(got, "status updated to resolved") || asked != i || executed != i {
			t.Fatalf("got=%q asked=%d executed=%d err=%v", got, asked, executed, err)
		}
	}
}

func TestRevocationFencesLateApproval(t *testing.T) {
	for _, scope := range []permission.Scope{permission.Once, permission.Task, permission.Run} {
		t.Run(string(scope), func(t *testing.T) {
			store := &permission.GrantStore{}
			entries, err := DemoWithIncidentUpdates("documented")
			if err != nil {
				t.Fatal(err)
			}
			entries[2].Execute = func(context.Context, string) (string, error) {
				t.Fatal("stale approval reached handler")
				return "", nil
			}
			p := permission.NewApprovalPolicy(nil, permission.Operation{Tool: "update_incident", Action: "update", Resource: "incident/demo-42"})
			r, err := NewRuntimeWithGrantStore(entries, p, func(context.Context, permission.ApprovalRequest) (permission.Scope, error) {
				store.RevokeAll()
				return scope, nil
			}, store)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			got, err := r.ExecuteWithFormat(context.Background(), llm.Call{Function: llm.Function{Name: "update_incident", Arguments: `{"id":"demo-42","status":"resolved"}`}}, StructuredResult)
			if err != nil || !strings.Contains(got, "APPROVAL_INVALIDATED") {
				t.Fatalf("got=%q err=%v", got, err)
			}
		})
	}
}
