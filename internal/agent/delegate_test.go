package agent

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/memory"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/session"
	"tiny-agent/internal/tool"
)

func TestDelegateIsolationAndBudget(t *testing.T) {
	mem, err := memory.Load(filepath.Join(t.TempDir(), "memory.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mem.Add("PRIVATE-MEMORY", memory.UserRequested); err != nil {
		t.Fatal(err)
	}
	s := &session.Session{ID: "parent", History: []llm.Message{
		{Role: "user", Content: "PRIVATE-HISTORY"},
		{Role: "assistant", Content: "Earlier answer"},
	}}
	catalog := testSkillCatalog(t)
	entries := append(tool.Demo(), tool.LoadSkill(catalog), tool.SaveMemory(mem))
	calls := 0
	var incidentObservation, metricObservation string
	var returned RunState
	a := Agent{
		Tools:    entries,
		Delegate: true,
		MaxSteps: 8,
		Session:  s,
		Memory:   mem,
		Skills:   catalog,
		Checkpoint: func(state RunState) error {
			if state.Phase == PhaseToolReturned {
				returned = state
			}
			return nil
		},
		Model: fake(func(_ context.Context, h []llm.Message, defs []llm.Tool) (llm.Message, error) {
			calls++
			switch calls {
			case 1:
				if !strings.Contains(h[0].Content, "PRIVATE-MEMORY") || len(h) != 4 {
					t.Fatalf("unexpected parent history: %+v", h)
				}
				if len(defs) < 2 || defs[len(defs)-2].Function.Name != tool.DelegateTaskName || defs[len(defs)-1].Function.Name != tool.DelegateTasksName {
					t.Fatal("delegation tools not advertised")
				}
				return request("parent-delegate", tool.DelegateTaskName, `{"task":"Read demo-42 and its metric"}`), nil
			case 2, 3, 4:
				if h[0].Content != baselinePrompt || h[1].Content != "Read demo-42 and its metric" {
					t.Fatalf("child context leaked: %+v", h)
				}
				if len(defs) != 2 || defs[0].Function.Name != "read_incident" || defs[1].Function.Name != "read_metric" {
					t.Fatalf("unexpected child capabilities: %+v", defs)
				}
				switch calls {
				case 2:
					if len(h) != 2 {
						t.Fatal("child inherited history", h)
					}
					return request("child-incident", "read_incident", `{"id":"demo-42"}`), nil
				case 3:
					if h[len(h)-1].ToolCallID != "child-incident" {
						t.Fatal(h)
					}
					incidentObservation = h[len(h)-1].Content
					return request("child-metric", "read_metric", `{"name":"checkout_errors"}`), nil
				default:
					if h[len(h)-1].ToolCallID != "child-metric" {
						t.Fatal(h)
					}
					metricObservation = h[len(h)-1].Content
					return llm.Message{Role: "assistant", Content: "Checkout errors, user count unknown."}, nil
				}
			case 5:
				if len(h) != 6 || h[5].ToolCallID != "parent-delegate" {
					t.Fatalf("unexpected parent observation: %+v", h)
				}
				var result delegationResult
				if err := json.Unmarshal([]byte(h[5].Content), &result); err != nil {
					t.Fatal(err)
				}
				if result.Answer != "Checkout errors, user count unknown." || len(result.Evidence) != 2 ||
					result.Evidence[0] != (delegationEvidence{Tool: "read_incident", Arguments: `{"id":"demo-42"}`, Observation: incidentObservation}) ||
					result.Evidence[1] != (delegationEvidence{Tool: "read_metric", Arguments: `{"name":"checkout_errors"}`, Observation: metricObservation}) {
					t.Fatalf("evidence was not preserved: %+v", result)
				}
				return llm.Message{Role: "assistant", Content: "PARENT-FINAL"}, nil
			default:
				t.Fatal("unexpected model call")
				return llm.Message{}, nil
			}
		}),
	}
	answer, state, err := a.RunWithState(context.Background(), "PARENT-TASK")
	if err != nil || answer != "PARENT-FINAL" || calls != 5 || state.CurrentTask.ModelCalls != 5 || state.CurrentTask.Step != 2 {
		t.Fatalf("answer=%q calls=%d task=%+v err=%v", answer, calls, state.CurrentTask, err)
	}
	if returned.CurrentTask.ModelCalls != 4 || returned.ToolCallID != "parent-delegate" || len(s.History) != 6 {
		t.Fatalf("checkpoint=%+v session=%+v", returned, s.History)
	}
	for _, m := range state.History {
		if m.ToolCallID == "child-incident" || m.ToolCallID == "child-metric" {
			t.Fatal("child observation leaked into parent")
		}
	}
}

func TestDelegateBudgetAndFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps int
		code  string
		child bool
	}{
		{"no room", 2, "DELEGATE_BUDGET", false},
		{"child exhausts budget", 3, "DELEGATE_BUDGET", true},
		{"child model failure", 4, "DELEGATE_FAILED", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			entries := tool.Demo()
			entries[0].Execute = func(context.Context, string) (string, error) {
				t.Fatal("child should not execute a tool without a follow-up model call")
				return "", nil
			}
			a := Agent{
				Delegate:     true,
				MaxSteps:     tc.steps,
				ResultFormat: tool.StructuredResult,
				Tools:        entries,
				Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
					calls++
					if calls == 1 {
						return request("delegate", tool.DelegateTaskName, `{"task":"child"}`), nil
					}
					if calls == 2 && tc.child {
						if tc.code == "DELEGATE_FAILED" {
							return llm.Message{}, errors.New("provider error")
						}
						return request("incident", "read_incident", `{"id":"demo-42"}`), nil
					}
					if !strings.Contains(h[len(h)-1].Content, tc.code) {
						t.Fatalf("missing failure observation: %+v", h)
					}
					return llm.Message{Role: "assistant", Content: "parent handled failure"}, nil
				}),
			}
			_, state, err := a.RunWithState(context.Background(), "parent")
			want := 2
			if tc.child {
				want++
			}
			if err != nil || calls != want || state.CurrentTask.ModelCalls != want {
				t.Fatalf("calls=%d state=%+v err=%v", calls, state.CurrentTask, err)
			}
		})
	}
}

func TestDelegateChecksCurrentPolicyAndNoRecursion(t *testing.T) {
	entries := tool.Demo()
	entries[1].Execute = func(context.Context, string) (string, error) {
		t.Fatal("unauthorized metric executed")
		return "", nil
	}
	calls := 0
	a := Agent{
		Delegate:     true,
		MaxSteps:     6,
		ResultFormat: tool.StructuredResult,
		Tools:        entries,
		Permission:   permission.NewPolicy(tool.DelegateTaskName, "read_incident"),
		Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			calls++
			switch calls {
			case 1:
				return request("delegate", tool.DelegateTaskName, `{"task":"child"}`), nil
			case 2:
				return request("metric", "read_metric", `{"name":"checkout_errors"}`), nil
			case 3:
				if !strings.Contains(h[len(h)-1].Content, "PERMISSION_DENIED") {
					t.Fatal(h)
				}
				return request("recurse", tool.DelegateTaskName, `{"task":"another child"}`), nil
			case 4:
				if !strings.Contains(h[len(h)-1].Content, "UNKNOWN_TOOL") {
					t.Fatal(h)
				}
				return llm.Message{Role: "assistant", Content: "restricted"}, nil
			case 5:
				var result delegationResult
				if err := json.Unmarshal([]byte(h[len(h)-1].Content), &result); err != nil {
					t.Fatal(err)
				}
				if result.Answer != "restricted" || len(result.Evidence) != 2 ||
					!strings.Contains(result.Evidence[0].Observation, "PERMISSION_DENIED") ||
					!strings.Contains(result.Evidence[1].Observation, "UNKNOWN_TOOL") {
					t.Fatalf("failed observations lost: %+v", result)
				}
				return llm.Message{Role: "assistant", Content: "done"}, nil
			default:
				t.Fatal("unexpected model call")
				return llm.Message{}, nil
			}
		}),
	}
	_, state, err := a.RunWithState(context.Background(), "parent")
	if err != nil || calls != 5 || state.CurrentTask.ModelCalls != 5 {
		t.Fatalf("calls=%d state=%+v err=%v", calls, state.CurrentTask, err)
	}
}

func TestDelegateCancelAndRejectResume(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	a := Agent{
		Delegate:   true,
		MaxSteps:   5,
		Tools:      tool.Demo(),
		Checkpoint: func(RunState) error { return nil },
		Model: fake(func(childCtx context.Context, _ []llm.Message, _ []llm.Tool) (llm.Message, error) {
			calls++
			if calls == 1 {
				return request("delegate", tool.DelegateTaskName, `{"task":"child"}`), nil
			}
			if calls == 2 {
				cancel()
				return llm.Message{}, childCtx.Err()
			}
			t.Fatal("unexpected model call")
			return llm.Message{}, nil
		}),
	}
	_, state, err := a.RunWithState(ctx, "parent")
	if !errors.Is(err, context.Canceled) || state.Status != StatusCancelled ||
		state.Phase != PhaseToolExecuting || state.CurrentTask.ModelCalls != 2 || calls != 2 {
		t.Fatalf("calls=%d task=%+v phase=%s err=%v", calls, state.CurrentTask, state.Phase, err)
	}
	if _, _, err := a.Resume(context.Background(), state, 0); err == nil || !strings.Contains(err.Error(), "not replay safe") {
		t.Fatalf("unexpected resume result: %v", err)
	}
}

func TestDelegateDisabledOrDenied(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		calls := 0
		a := Agent{
			Delegate:     enabled,
			MaxSteps:     4,
			ResultFormat: tool.StructuredResult,
			Tools:        tool.Demo(),
			Permission:   permission.NewPolicy("read_incident", "read_metric"),
			Model: fake(func(_ context.Context, h []llm.Message, defs []llm.Tool) (llm.Message, error) {
				calls++
				if calls == 1 {
					want := 2
					if enabled {
						want += 2
					}
					if len(defs) != want {
						t.Fatalf("definitions=%+v", defs)
					}
					return request("delegate", tool.DelegateTaskName, `{"task":"child"}`), nil
				}
				code := "UNKNOWN_TOOL"
				if enabled {
					code = "PERMISSION_DENIED"
				}
				if !strings.Contains(h[len(h)-1].Content, code) {
					t.Fatal(h)
				}
				return llm.Message{Role: "assistant", Content: "done"}, nil
			}),
		}
		if _, state, err := a.RunWithState(context.Background(), "parent"); err != nil || calls != 2 || state.CurrentTask.ModelCalls != 2 {
			t.Fatalf("enabled=%v calls=%d state=%+v err=%v", enabled, calls, state.CurrentTask, err)
		}
	}
}

func TestDelegateObservationCorrelatesOriginalToolExchanges(t *testing.T) {
	first := request("same-id", "read_incident", `{"id":"demo-42"}`)
	first.Content = "intermediate assistant text"
	second := request("same-id", "read_metric", `{"name":"checkout_errors"`)
	history := []llm.Message{
		{Role: "system", Content: "system marker"},
		{Role: "user", Content: "task marker"},
		first,
		{Role: "tool", ToolCallID: "same-id", Content: "incident observation"},
		second,
		{Role: "tool", ToolCallID: "same-id", Content: "error: invalid arguments"},
		{Role: "assistant", Content: "final"},
	}
	raw, err := delegateObservation("final", history)
	if err != nil {
		t.Fatal(err)
	}
	var result delegationResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	if result.Answer != "final" || len(result.Evidence) != 2 ||
		result.Evidence[0] != (delegationEvidence{Tool: "read_incident", Arguments: first.ToolCalls[0].Function.Arguments, Observation: "incident observation"}) ||
		result.Evidence[1] != (delegationEvidence{Tool: "read_metric", Arguments: second.ToolCalls[0].Function.Arguments, Observation: "error: invalid arguments"}) {
		t.Fatalf("unexpected evidence: %+v", result)
	}
	for _, marker := range []string{"system marker", "task marker", "intermediate assistant text", "same-id"} {
		if strings.Contains(raw, marker) {
			t.Fatalf("unnecessary child history included: %s", raw)
		}
	}
	// A direct child answer has no tool evidence, not a fabricated source.
	raw, err = delegateObservation("direct", history[:2])
	if err != nil || raw != `{"answer":"direct","evidence":[]}` {
		t.Fatalf("raw=%s err=%v", raw, err)
	}
}
