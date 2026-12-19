package agent

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/session"
	"tiny-agent/internal/tool"
)

func TestCheckpointMultipleTools(t *testing.T) {
	var saved []RunState
	entries := tool.Demo()
	modelCalls := 0
	toolCalls := 0
	for i := range entries {
		id := []string{"a", "b"}[i]
		entries[i].Execute = func(context.Context, string) (string, error) {
			last := saved[len(saved)-1]
			if last.Phase != PhaseToolExecuting || last.ToolCallID != id {
				t.Fatalf("tool ran before its checkpoint: %+v", last)
			}
			toolCalls++
			return "observation " + id, nil
		}
	}
	a := Agent{
		MaxSteps: 2,
		Tools:    entries,
		Checkpoint: func(state RunState) error {
			saved = append(saved, state)
			return nil
		},
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			modelCalls++
			last := saved[len(saved)-1]
			if last.Phase != PhaseModelCalling || last.ModelKind != "main" || last.CurrentTask.ModelCalls != modelCalls {
				t.Fatalf("model ran before its checkpoint: %+v", last)
			}
			if modelCalls == 1 {
				reply := request("a", "read_incident", `{"id":"demo-42"}`)
				reply.ToolCalls = append(reply.ToolCalls, request("b", "read_metric", `{"name":"checkout_errors"}`).ToolCalls...)
				return reply, nil
			}
			return llm.Message{Role: "assistant", Content: "done"}, nil
		}),
	}
	_, state, err := a.RunWithState(context.Background(), "investigate")
	if err != nil || state.Status != StatusCompleted || modelCalls != 2 || toolCalls != 2 {
		t.Fatalf("state=%+v err=%v models=%d tools=%d", state, err, modelCalls, toolCalls)
	}
	var phases []ExecutionPhase
	for _, snapshot := range saved {
		phases = append(phases, snapshot.Phase)
	}
	want := []ExecutionPhase{PhaseReady, PhaseModelCalling, PhaseModelReturned, PhaseToolExecuting, PhaseToolReturned, PhaseToolExecuting, PhaseToolReturned, PhaseModelCalling, PhaseModelReturned, PhaseModelReturned, PhaseModelReturned}
	if !reflect.DeepEqual(phases, want) {
		t.Fatalf("phases=%v want=%v", phases, want)
	}
	if saved[4].History[len(saved[4].History)-1].ToolCallID != "a" ||
		saved[6].History[len(saved[6].History)-1].ToolCallID != "b" ||
		saved[len(saved)-1].Status != StatusCompleted {
		t.Fatal("missing tool observations or terminal checkpoint")
	}
}

func TestCheckpointWriteFailureStopsExecution(t *testing.T) {
	for _, phase := range []ExecutionPhase{PhaseReady, PhaseModelCalling, PhaseModelReturned, PhaseToolExecuting, PhaseToolReturned} {
		t.Run(string(phase), func(t *testing.T) {
			s := &session.Session{ID: "demo"}
			fail := errors.New("disk full")
			modelCalls, toolCalls, failedWrites := 0, 0, 0
			entries := tool.Demo()
			entries[0].Execute = func(context.Context, string) (string, error) {
				toolCalls++
				return "observation", nil
			}
			a := Agent{
				Session:  s,
				MaxSteps: 2,
				Tools:    entries,
				Checkpoint: func(state RunState) error {
					if state.Phase == phase {
						failedWrites++
						return fail
					}
					return nil
				},
				Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
					modelCalls++
					return request("a", "read_incident", `{"id":"demo-42"}`), nil
				}),
			}
			_, state, err := a.RunWithState(context.Background(), "investigate")
			wantModels, wantTools := 1, 0
			if phase == PhaseReady || phase == PhaseModelCalling {
				wantModels = 0
			}
			if phase == PhaseToolReturned {
				wantTools = 1
			}
			if !errors.Is(err, ErrCheckpoint) || !errors.Is(err, fail) || state.Status != StatusFailed ||
				modelCalls != wantModels || toolCalls != wantTools || failedWrites != 1 || len(s.History) != 0 {
				t.Fatalf("state=%+v err=%v models=%d tools=%d failed writes=%d", state, err, modelCalls, toolCalls, failedWrites)
			}
		})
	}
}

func TestCheckpointBudgetExhaustion(t *testing.T) {
	var last RunState
	a := Agent{
		MaxSteps: 1,
		Checkpoint: func(state RunState) error {
			last = state
			return nil
		},
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			return request("pending", "read_incident", `{"id":"demo-42"}`), nil
		}),
	}
	_, _, err := a.RunWithState(context.Background(), "investigate")
	if !errors.Is(err, ErrBudget) || last.Status != StatusFailed || last.Phase != PhaseModelReturned ||
		last.CurrentTask.ModelCalls != 1 || last.ToolCallID != "" || len(last.History) != 3 ||
		last.History[2].ToolCalls[0].ID != "pending" {
		t.Fatalf("last=%+v err=%v", last, err)
	}
}

func TestCheckpointTerminalWriteFailureDoesNotCommitSession(t *testing.T) {
	s := &session.Session{ID: "demo", History: []llm.Message{
		{Role: "user", Content: "first"},
		{Role: "assistant", Content: "done"},
	}}
	before := cloneHistory(s.History)
	a := Agent{
		Session:  s,
		MaxSteps: 1,
		Checkpoint: func(state RunState) error {
			if state.Status == StatusCompleted {
				return errors.New("disk full")
			}
			return nil
		},
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			return llm.Message{Role: "assistant", Content: "second done"}, nil
		}),
	}
	_, state, err := a.RunWithState(context.Background(), "second")
	if !errors.Is(err, ErrCheckpoint) || state.Status != StatusFailed || !reflect.DeepEqual(s.History, before) {
		t.Fatalf("state=%+v session=%+v err=%v", state, s, err)
	}
}

func TestCheckpointSteeringBeforeToolDispatch(t *testing.T) {
	q := &SteeringQueue{}
	entries := tool.Demo()
	entries[0].Execute = func(context.Context, string) (string, error) {
		t.Fatal("superseded tool was dispatched")
		return "", nil
	}
	calls := 0
	a := Agent{
		MaxSteps: 2,
		Steering: q,
		Tools:    entries,
		Checkpoint: func(state RunState) error {
			if state.Phase == PhaseToolExecuting {
				return q.Submit("stop tool")
			}
			return nil
		},
		Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			calls++
			if calls == 1 {
				return request("a", "read_incident", `{"id":"demo-42"}`), nil
			}
			if h[len(h)-1].Content != "stop tool" || h[len(h)-2].ToolCallID != "a" {
				t.Fatal(h)
			}
			return llm.Message{Role: "assistant", Content: "done"}, nil
		}),
	}
	_, state, err := a.RunWithState(context.Background(), "investigate")
	if err != nil || calls != 2 || state.Status != StatusCompleted {
		t.Fatalf("state=%+v calls=%d err=%v", state, calls, err)
	}
}
