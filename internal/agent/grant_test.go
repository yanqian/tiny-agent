package agent

import (
	"context"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/tool"
)

func TestGrantFollowUpBoundary(t *testing.T) {
	for _, scope := range []permission.Scope{permission.Once, permission.Task, permission.Run} {
		t.Run(string(scope), func(t *testing.T) {
			entries, err := tool.DemoWithIncidentUpdates("documented")
			if err != nil {
				t.Fatal(err)
			}
			q := &FollowUpQueue{}
			asked, calls := 0, 0
			a := Agent{
				MaxSteps:   3,
				Tools:      entries,
				FollowUp:   q,
				Permission: permission.NewApprovalPolicy(nil, permission.Operation{Tool: "update_incident", Action: "update", Resource: "incident/demo-42"}),
				ApproveScoped: func(context.Context, permission.ApprovalRequest) (permission.Scope, error) {
					asked++
					return scope, nil
				},
				Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
					calls++
					switch calls {
					case 1, 2, 4:
						return request(string(rune('a'+calls)), "update_incident", `{"id":"demo-42","status":"resolved"}`), nil
					case 3:
						if err := q.Submit("repeat update"); err != nil {
							t.Fatal(err)
						}
						return llm.Message{Role: "assistant", Content: "first done"}, nil
					default:
						if !strings.Contains(h[len(h)-1].Content, "status updated to resolved") {
							t.Fatal(h)
						}
						return llm.Message{Role: "assistant", Content: "second done"}, nil
					}
				}),
			}
			got, err := a.Run(context.Background(), "update twice")
			want := map[permission.Scope]int{permission.Once: 3, permission.Task: 2, permission.Run: 1}[scope]
			if err != nil || got != "second done" || calls != 5 || asked != want {
				t.Fatalf("answer=%q calls=%d asked=%d want=%d err=%v", got, calls, asked, want, err)
			}
		})
	}
}
