package agent

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/session"
	"tiny-agent/internal/tool"
	"tiny-agent/internal/trace"
)

func TestResumeBudgetExhausted(t *testing.T) {
	ctx := context.Background()
	entries := tool.Demo()
	var incidentCalls, metricCalls, modelCalls int
	readIncident, readMetric := entries[0].Execute, entries[1].Execute
	entries[0].Execute = func(ctx context.Context, args string) (string, error) {
		incidentCalls++
		return readIncident(ctx, args)
	}
	entries[1].Execute = func(ctx context.Context, args string) (string, error) {
		metricCalls++
		return readMetric(ctx, args)
	}
	s := &session.Session{ID: "checkpoint-budget"}
	var last RunState
	a := Agent{
		Tools: entries, Session: s, MaxSteps: 2,
		Checkpoint: func(state RunState) error { last = state; return nil },
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			modelCalls++
			if modelCalls == 1 {
				return request("a", "read_incident", `{"id":"demo-42"}`), nil
			}
			return request("b", "read_metric", `{"name":"checkout_errors"}`), nil
		}),
	}
	_, failed, err := a.RunWithState(ctx, "investigate")
	if !errors.Is(err, ErrBudget) || incidentCalls != 1 || metricCalls != 0 || len(s.History) != 0 {
		t.Fatalf("unexpected failure: %+v, err=%v, incidents=%d, metrics=%d", failed, err, incidentCalls, metricCalls)
	}
	if _, _, err := a.Resume(ctx, failed, 0); !errors.Is(err, ErrBudget) {
		t.Fatalf("expected explicit budget extension, got %v", err)
	}
	a.Model = fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		modelCalls++
		if h[len(h)-1].ToolCallID != "b" || !strings.Contains(h[len(h)-1].Content, "120") {
			t.Fatal("missing recovered observation", h)
		}
		return llm.Message{Role: "assistant", Content: "120 failed requests"}, nil
	})
	var events []trace.Event
	a.Events = func(event trace.Event) { events = append(events, event) }
	answer, completed, err := a.Resume(ctx, failed, 2)
	if err != nil || answer != "120 failed requests" || incidentCalls != 1 || metricCalls != 1 || modelCalls != 3 {
		t.Fatalf("answer=%q err=%v incidents=%d metrics=%d models=%d", answer, err, incidentCalls, metricCalls, modelCalls)
	}
	assertTracePairs(t, events)
	if len(events) != 6 || !events[0].Resumed || events[0].RunID != failed.ID ||
		events[0].TaskModelCalls != 2 || events[1].Event != "tool_started" || events[1].ToolCallID != "b" ||
		events[3].Event != "model_started" || events[5].TaskModelCalls != 3 || !events[5].Resumed {
		t.Fatal("unexpected resumed trace", events)
	}
	if completed.ID != failed.ID || completed.CurrentTask.ID != failed.CurrentTask.ID ||
		completed.CurrentTask.Step != failed.CurrentTask.Step+1 ||
		completed.CurrentTask.ModelCalls != 3 || completed.CurrentTask.MaxModelCalls != 4 ||
		completed.Status != StatusCompleted || !reflect.DeepEqual(completed, last) {
		t.Fatalf("unexpected recovered state: %+v", completed)
	}
	if !reflect.DeepEqual(failed.History, completed.History[:len(failed.History)]) ||
		!reflect.DeepEqual(s.History, completed.History[1:]) {
		t.Fatal("restored history was replaced or not committed")
	}
	if _, _, err := a.Resume(ctx, completed, 2); err == nil {
		t.Fatal("resumed a completed run")
	}
}

func TestResumeInterruptedBatch(t *testing.T) {
	// Produce a real ToolExecuting checkpoint with the first observation saved.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entries := tool.Demo()
	incidentCalls, metricCalls := 0, 0
	entries[0].Execute = func(context.Context, string) (string, error) {
		incidentCalls++
		return "incident already read", nil
	}
	entries[1].Execute = func(context.Context, string) (string, error) {
		metricCalls++
		cancel()
		return "", context.Canceled
	}
	var last RunState
	a := Agent{
		MaxSteps: 2, Tools: entries,
		Checkpoint: func(state RunState) error { last = state; return nil },
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			reply := request("a", "read_incident", `{"id":"demo-42"}`)
			reply.ToolCalls = append(reply.ToolCalls, request("b", "read_metric", `{"name":"checkout_errors"}`).ToolCalls...)
			return reply, nil
		}),
	}
	_, failed, err := a.RunWithState(ctx, "investigate")
	if !errors.Is(err, context.Canceled) || last.Phase != PhaseToolExecuting || last.ToolCallID != "b" {
		t.Fatalf("last=%+v err=%v", last, err)
	}
	entries[1].Execute = func(context.Context, string) (string, error) {
		metricCalls++
		return "metric read", nil
	}
	a.Model = fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		if h[len(h)-2].ToolCallID != "a" || h[len(h)-1].ToolCallID != "b" {
			t.Fatal("unexpected history", h)
		}
		return llm.Message{Role: "assistant", Content: "done"}, nil
	})
	_, completed, err := a.Resume(context.Background(), failed, 0)
	if err != nil || incidentCalls != 1 || metricCalls != 2 ||
		completed.ID != failed.ID || completed.CurrentTask.ID != failed.CurrentTask.ID ||
		completed.CurrentTask.ModelCalls != 2 || completed.Status != StatusCompleted {
		t.Fatalf("state=%+v err=%v incidents=%d metrics=%d", completed, err, incidentCalls, metricCalls)
	}
}

func pendingState() RunState {
	return RunState{
		ID: "RUN", Status: StatusFailed, Phase: PhaseModelReturned, ModelKind: "main",
		CurrentTask: TaskState{ID: 1, Status: StatusFailed, Step: 1, ModelCalls: 1, MaxModelCalls: 2},
		History: []llm.Message{
			{Role: "system", Content: "system"},
			{Role: "user", Content: "investigate"},
			request("a", "read_incident", `{"id":"demo-42"}`),
		},
	}
}

func TestResumeRechecksPermission(t *testing.T) {
	entries := tool.Demo()
	entries[0].Execute = func(context.Context, string) (string, error) {
		t.Fatal("permission denied tool must not execute")
		return "", nil
	}
	a := Agent{
		Tools: entries, Permission: permission.NewPolicy(), ResultFormat: tool.StructuredResult,
		Checkpoint: func(RunState) error { return nil },
		Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			if h[len(h)-1].ToolCallID != "a" || !strings.Contains(h[len(h)-1].Content, "PERMISSION_DENIED") {
				t.Fatal("missing permission observation", h)
			}
			return llm.Message{Role: "assistant", Content: "unavailable"}, nil
		}),
	}
	_, state, err := a.Resume(context.Background(), pendingState(), 0)
	if err != nil || state.Status != StatusCompleted {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}

func TestResumeRejectsUnsafeBatch(t *testing.T) {
	entries, err := tool.DemoWithIncidentUpdates("documented")
	if err != nil {
		t.Fatal(err)
	}
	for i := range entries {
		entries[i].Execute = func(context.Context, string) (string, error) {
			t.Fatal("unsafe batch must not execute any tool")
			return "", nil
		}
	}
	a := Agent{
		Tools:      entries,
		Checkpoint: func(RunState) error { t.Fatal("unexpected checkpoint write"); return nil },
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			t.Fatal("unexpected model call")
			return llm.Message{}, nil
		}),
	}
	for _, phase := range []ExecutionPhase{PhaseModelReturned, PhaseToolExecuting} {
		state := pendingState()
		state.History[2].ToolCalls = append(state.History[2].ToolCalls,
			request("b", "update_incident", `{"id":"demo-42","status":"resolved"}`).ToolCalls...)
		state.Phase = phase
		if phase == PhaseToolExecuting {
			state.ModelKind = ""
			state.ToolCallID = "a"
		}
		if _, _, err := a.Resume(context.Background(), state, 0); err == nil {
			t.Fatalf("accepted unsafe batch at %s", phase)
		}
	}
}

func TestValidateRecoveryRejectsInconsistentState(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*RunState)
	}{
		{"completed", func(s *RunState) { s.Status = StatusCompleted; s.CurrentTask.Status = StatusCompleted }},
		{"unsupported phase", func(s *RunState) { s.Phase = PhaseToolReturned }},
		{"compaction return", func(s *RunState) { s.ModelKind = "compaction" }},
		{"wrong in-flight ID", func(s *RunState) { s.Phase = PhaseToolExecuting; s.ModelKind = ""; s.ToolCallID = "unknown" }},
		{"missing history", func(s *RunState) { s.History = nil }},
		{"duplicate call", func(s *RunState) { s.History[2].ToolCalls = append(s.History[2].ToolCalls, s.History[2].ToolCalls[0]) }},
		{"invalid budget", func(s *RunState) { s.CurrentTask.MaxModelCalls = 0 }},
		{"invalid session", func(s *RunState) { s.SessionID = "../escape" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := pendingState()
			tc.edit(&state)
			if err := state.ValidateRecovery(); err == nil {
				t.Fatal("accepted invalid recovery state")
			}
		})
	}
}

func TestResumeRejectsExistingSession(t *testing.T) {
	state := pendingState()
	state.SessionID = "existing"
	a := Agent{
		Session: &session.Session{ID: "existing", History: []llm.Message{
			{Role: "user", Content: "newer conversation"},
			{Role: "assistant", Content: "done"},
		}},
		Tools:      tool.Demo(),
		Checkpoint: func(RunState) error { t.Fatal("unexpected checkpoint write"); return nil },
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			t.Fatal("unexpected model call")
			return llm.Message{}, nil
		}),
	}
	if _, _, err := a.Resume(context.Background(), state, 0); err == nil {
		t.Fatal("accepted a session with newer history")
	}
}
