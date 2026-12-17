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

func TestRunStateCompletedAndSessionIsolation(t *testing.T) {
	s := &session.Session{ID: "demo"}
	a := Agent{
		Session:  s,
		MaxSteps: 2,
		Tools:    tool.Demo(),
	}
	calls := 0
	a.Model = fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
		calls++
		if calls == 1 {
			return request("a", "read_incident", `{"id":"demo-42"}`), nil
		}
		return llm.Message{Role: "assistant", Content: "done"}, nil
	})
	answer, state, err := a.RunWithState(context.Background(), "first")
	if err != nil || answer != "done" || state.ID == "" || state.SessionID != s.ID || state.Status != StatusCompleted {
		t.Fatalf("answer=%q state=%+v err=%v", answer, state, err)
	}
	want := TaskState{ID: 1, Status: StatusCompleted, MaxModelCalls: 2, ModelCalls: 2, Step: 2}
	if state.CurrentTask != want || len(state.History) != 5 || !reflect.DeepEqual(state.History[1:], s.History) {
		t.Fatalf("unexpected state=%+v session=%+v", state, s)
	}
	// Returned state must not mutate the committed session, including nested calls.
	state.History[2].ToolCalls[0].ID = "changed"
	state.History[1].Content = "changed"
	if s.History[1].ToolCalls[0].ID != "a" || s.History[0].Content != "first" {
		t.Fatal("returned state aliases committed session")
	}
}

func TestRunStateBudgetFailure(t *testing.T) {
	s := &session.Session{ID: "demo", History: []llm.Message{
		{Role: "user", Content: "first"},
		{Role: "assistant", Content: "done"},
	}}
	before := cloneHistory(s.History)
	entries := tool.Demo()
	entries[1].Execute = func(context.Context, string) (string, error) {
		t.Fatal("pending tool must not run after budget exhaustion")
		return "", nil
	}
	calls := 0
	a := Agent{Session: s, MaxSteps: 2, Tools: entries, Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
		calls++
		if calls == 1 {
			return request("a", "read_incident", `{"id":"demo-42"}`), nil
		}
		return request("b", "read_metric", `{"name":"checkout_errors"}`), nil
	})}
	_, state, err := a.RunWithState(context.Background(), "investigate")
	if !errors.Is(err, ErrBudget) || state.Status != StatusFailed || state.CurrentTask != (TaskState{ID: 1, Status: StatusFailed, MaxModelCalls: 2, ModelCalls: 2, Step: 2}) {
		t.Fatalf("state=%+v err=%v", state, err)
	}
	h := state.History
	if len(h) != 7 || h[5].Role != "tool" || h[5].ToolCallID != "a" || len(h[6].ToolCalls) != 1 || h[6].ToolCalls[0].ID != "b" {
		t.Fatalf("incomplete history was not retained: %+v", h)
	}
	h[1].Content = "changed"
	if !reflect.DeepEqual(s.History, before) {
		t.Fatalf("failed run changed the session: %+v", s)
	}
}

func TestRunStateFollowUpResetsTask(t *testing.T) {
	q := &FollowUpQueue{}
	if err := q.Submit("second"); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("second task failed")
	calls := 0
	a := Agent{MaxSteps: 1, FollowUp: q, Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
		calls++
		if calls == 1 {
			return llm.Message{Role: "assistant", Content: "first done"}, nil
		}
		return llm.Message{}, fail
	})}
	_, state, err := a.RunWithState(context.Background(), "first")
	if !errors.Is(err, fail) || calls != 2 || state.Status != StatusFailed || state.CurrentTask != (TaskState{ID: 2, Status: StatusFailed, MaxModelCalls: 1, ModelCalls: 1, Step: 1}) {
		t.Fatalf("state=%+v err=%v calls=%d", state, err, calls)
	}
	if len(state.History) != 4 || state.History[2].Content != "first done" || state.History[3].Content != "second" {
		t.Fatal(state.History)
	}
}

func TestRunStateCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := Agent{MaxSteps: 2, Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
		cancel()
		return llm.Message{}, context.Canceled
	})}
	_, state, err := a.RunWithState(ctx, "test")
	if !errors.Is(err, context.Canceled) || state.Status != StatusCancelled || state.CurrentTask.Status != StatusCancelled || state.CurrentTask.ModelCalls != 1 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}

func TestRunStateInvalidConfiguration(t *testing.T) {
	_, state, err := (Agent{}).RunWithState(context.Background(), "test")
	if err == nil || state.Status != StatusFailed || state.CurrentTask.ID != 0 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}
