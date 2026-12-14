package tool

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

func TestApprovalExactInvocation(t *testing.T) {
	entries, err := DemoWithIncidentUpdates("documented")
	if err != nil {
		t.Fatal(err)
	}
	op := permission.Operation{Tool: "update_incident", Action: "update", Resource: "incident/demo-42"}
	p := permission.NewApprovalPolicy([]string{"read_incident", "read_metric"}, op)
	var requests []permission.ApprovalRequest
	r, err := NewRuntimeWithApproval(entries, p, func(_ context.Context, request permission.ApprovalRequest) (bool, error) {
		requests = append(requests, request)
		return len(requests) == 2, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	read := llm.Call{Function: llm.Function{Name: "read_incident", Arguments: `{"id":"demo-42"}`}}
	update := llm.Call{ID: "first", Function: llm.Function{Name: "update_incident", Arguments: `{"id":"demo-42","status":"resolved"}`}}
	check := func(call llm.Call, want string) {
		t.Helper()
		got, err := r.ExecuteWithFormat(ctx, call, StructuredResult)
		if err != nil || !strings.Contains(got, want) {
			t.Fatalf("got=%q err=%v want=%q", got, err, want)
		}
	}
	check(read, "Status: open.")
	check(update, "APPROVAL_REJECTED")
	check(read, "Status: open.")
	update.ID = "second"
	check(update, "status updated to resolved")
	check(read, "Status: resolved.")
	update.ID = "third"
	update.Function.Arguments = `{"id":"demo-42","status":"open"}`
	check(update, "APPROVAL_REJECTED")
	check(read, "Status: resolved.")
	if len(requests) != 3 || requests[0].Operation != op || requests[1].CallID != "second" ||
		requests[2].Arguments != update.Function.Arguments || requests[0].Arguments != `{"id":"demo-42","status":"resolved"}` {
		t.Fatalf("requests=%+v", requests)
	}
	update.Function.Arguments = `{"id":"demo-43","status":"resolved"}`
	check(update, "PERMISSION_DENIED")
	update.Function.Arguments = `{"id":"demo-42","status":"resolved","status":"open"}`
	check(update, "INVALID_ARGUMENTS")
	if len(requests) != 3 {
		t.Fatal("denied or invalid call prompted approval")
	}
}

func TestApprovalMissingOrCanceled(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
		ask  func(context.CancelFunc) permission.Approver
	}{
		{"missing", "APPROVAL_REQUIRED", func(context.CancelFunc) permission.Approver { return nil }},
		{"error", "APPROVAL_FAILED", func(context.CancelFunc) permission.Approver {
			return func(context.Context, permission.ApprovalRequest) (bool, error) { return true, errors.New("failed") }
		}},
		{"cancel", "", func(cancel context.CancelFunc) permission.Approver {
			return func(context.Context, permission.ApprovalRequest) (bool, error) { cancel(); return true, nil }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries, err := DemoWithIncidentUpdates("baseline")
			if err != nil {
				t.Fatal(err)
			}
			entries[2].Execute = func(context.Context, string) (string, error) {
				t.Fatal("unapproved handler executed")
				return "", nil
			}
			p := permission.NewApprovalPolicy(nil, permission.Operation{Tool: "update_incident", Action: "update", Resource: "incident/demo-42"})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r, err := NewRuntimeWithApproval(entries, p, tc.ask(cancel))
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.ExecuteWithFormat(ctx, llm.Call{Function: llm.Function{Name: "update_incident", Arguments: `{"id":"demo-42","status":"resolved"}`}}, StructuredResult)
			if tc.name == "cancel" {
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			} else if err != nil || !strings.Contains(got, tc.want) {
				t.Fatalf("got=%q err=%v", got, err)
			}
		})
	}
}

func TestApprovalInvalidArguments(t *testing.T) {
	for _, raw := range []string{
		`{"id":"demo-42","id":"demo-43","status":"resolved"}`,
		`{"id":"demo-42","status":"resolved","extra":"x"}`,
		`{"id":"demo-42","status":null}`,
		`{"id":"demo-42","status":"invalid"}`,
		`{"id":"demo-42","status":"resolved"} {}`,
		`{"status":"resolved"}`,
		`{"id":"demo-42"}`,
	} {
		if _, _, err := updateArguments(raw); err == nil {
			t.Fatalf("invalid input accepted: %s", raw)
		}
	}
}
