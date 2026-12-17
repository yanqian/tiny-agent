package agent

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
)

func TestFollowUpPreservesHistoryAndResetsBudget(t *testing.T) {
	q := &FollowUpQueue{}
	var goals []string
	calls := 0
	a := Agent{MaxSteps: 1, FollowUp: q, Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		calls++
		goals = append(goals, h[len(h)-1].Content)
		if len(h) != calls*2 || h[0].Role != "system" {
			t.Fatal(h)
		}
		if calls == 1 {
			for _, message := range []string{"second", "third"} {
				if err := q.Submit(message); err != nil {
					t.Fatal(err)
				}
			}
		} else if h[len(h)-2].Role != "assistant" || h[len(h)-2].Content != goals[calls-2]+" answer" {
			t.Fatal("prior answer missing", h)
		}
		return llm.Message{Role: "assistant", Content: goals[calls-1] + " answer"}, nil
	})}
	got, err := a.Run(context.Background(), "first")
	if err != nil || got != "third answer" || !reflect.DeepEqual(goals, []string{"first", "second", "third"}) {
		t.Fatalf("answer=%q goals=%v err=%v", got, goals, err)
	}
	if !errors.Is(q.Submit("late"), ErrFollowUpClosed) {
		t.Fatal("closed queue accepted input")
	}
}

func TestFollowUpSteeringPriority(t *testing.T) {
	s := &SteeringQueue{}
	f := &FollowUpQueue{}
	var goals []string
	a := Agent{MaxSteps: 2, Steering: s, FollowUp: f, Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		goals = append(goals, h[len(h)-1].Content)
		if len(goals) == 1 {
			if err := f.Submit("next"); err != nil {
				t.Fatal(err)
			}
			if err := s.Submit("revise"); err != nil {
				t.Fatal(err)
			}
		}
		if len(goals) == 3 && h[len(h)-2].Content != "revise answer" {
			t.Fatal(h)
		}
		return llm.Message{Role: "assistant", Content: goals[len(goals)-1] + " answer"}, nil
	})}
	got, err := a.Run(context.Background(), "first")
	if err != nil || got != "next answer" || !reflect.DeepEqual(goals, []string{"first", "revise", "next"}) {
		t.Fatalf("answer=%q goals=%v err=%v", got, goals, err)
	}
	if !errors.Is(s.Submit("late"), ErrSteeringClosed) || !errors.Is(f.Submit("late"), ErrFollowUpClosed) {
		t.Fatal("admission remained open")
	}
}

func TestFollowUpSharesCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q := &FollowUpQueue{}
	calls := 0
	a := Agent{MaxSteps: 1, FollowUp: q, Model: fake(func(got context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		calls++
		if got != ctx {
			t.Fatal("run context changed")
		}
		if calls == 1 {
			if err := q.Submit("next"); err != nil {
				t.Fatal(err)
			}
			return llm.Message{Role: "assistant", Content: "first done"}, nil
		}
		cancel()
		return llm.Message{Role: "assistant", Content: "cancelled answer"}, nil
	})}
	_, err := a.Run(ctx, "first")
	if !errors.Is(err, context.Canceled) || calls != 2 || !errors.Is(q.Submit("late"), ErrFollowUpClosed) {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestFollowUpKeepsCompactionState(t *testing.T) {
	q := &FollowUpQueue{}
	calls := 0
	aux := 0
	var compactionPhases []ExecutionPhase
	a := Agent{
		Checkpoint: func(state RunState) error {
			if state.ModelKind == "compaction" {
				compactionPhases = append(compactionPhases, state.Phase)
				if state.Phase == PhaseModelReturned && state.Compaction.Summary != "earlier evidence" {
					t.Fatal("compaction result was not saved", state)
				}
			}
			return nil
		},
		MaxSteps: 5,
		FollowUp: q,
		Tools:    tool.Demo(),
		Context:  &contextmanager.Manager{InputBudget: 9, Estimator: messageEstimator{}},
		Compact:  true,
		Model: fake(func(_ context.Context, h []llm.Message, definitions []llm.Tool) (llm.Message, error) {
			if len(definitions) == 0 {
				aux++
				if aux != 1 {
					t.Fatal("unexpected repeated compaction")
				}
				return llm.Message{Role: "assistant", Content: "earlier evidence"}, nil
			}
			calls++
			switch calls {
			case 1:
				return request("a", "read_incident", `{"id":"demo-42"}`), nil
			case 2:
				return request("b", "read_metric", `{"name":"checkout_errors"}`), nil
			case 3:
				return request("c", "read_incident", `{"id":"demo-42"}`), nil
			case 4:
				if err := q.Submit("summarize"); err != nil {
					t.Fatal(err)
				}
				return llm.Message{Role: "assistant", Content: "first done"}, nil
			case 5:
				if len(h) != 7 || !strings.Contains(h[2].Content, "earlier evidence") || h[4].ToolCallID != "c" ||
					h[5].Content != "first done" || h[6].Content != "summarize" {
					t.Fatal(h)
				}
				return llm.Message{Role: "assistant", Content: "summary done"}, nil
			default:
				t.Fatal("unexpected main call", h)
				return llm.Message{}, nil
			}
		}),
	}
	got, state, err := a.RunWithState(context.Background(), "first")
	if err != nil || got != "summary done" || calls != 5 || aux != 1 {
		t.Fatalf("answer=%q calls=%d aux=%d err=%v", got, calls, aux, err)
	}
	if !reflect.DeepEqual(compactionPhases, []ExecutionPhase{PhaseModelCalling, PhaseModelReturned}) {
		t.Fatal("unexpected compaction checkpoints", compactionPhases)
	}
	if state.Status != StatusCompleted || state.CurrentTask != (TaskState{ID: 2, Status: StatusCompleted, MaxModelCalls: 5, ModelCalls: 1, Step: 1}) || state.Compaction.Summary != "earlier evidence" || state.Compaction.Through == 0 {
		t.Fatalf("unexpected final state: %+v", state)
	}
}
