package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
	"tiny-agent/internal/trace"
)

func TestSteeringSkipsRemainingBatch(t *testing.T) {
	q := &SteeringQueue{}
	entries := tool.Demo()
	executed := 0
	entries[0].Execute = func(context.Context, string) (string, error) {
		executed++
		if err := q.Submit("Do not call more tools."); err != nil {
			t.Fatal(err)
		}
		return "observed", nil
	}
	entries[1].Execute = func(context.Context, string) (string, error) {
		t.Fatal("stale tool executed")
		return "", nil
	}
	calls := 0
	a := Agent{MaxSteps: 3, Tools: entries, Steering: q, Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		calls++
		if calls == 1 {
			reply := request("a", "read_incident", "{}")
			reply.ToolCalls = append(reply.ToolCalls, request("b", "read_metric", "{}").ToolCalls...)
			return reply, nil
		}
		if len(h) != 6 || h[3].ToolCallID != "a" || h[3].Content != "observed" ||
			h[4].ToolCallID != "b" || !strings.Contains(h[4].Content, "USER_STEERING") ||
			h[5].Role != "user" || h[5].Content != "Do not call more tools." {
			t.Fatalf("unexpected history: %+v", h)
		}
		return llm.Message{Role: "assistant", Content: "done"}, nil
	})}
	var events []trace.Event
	a.Events = func(event trace.Event) { events = append(events, event) }
	got, err := a.Run(context.Background(), "goal")
	if err != nil || got != "done" || executed != 1 || calls != 2 {
		t.Fatalf("answer=%q executed=%d calls=%d err=%v", got, executed, calls, err)
	}
	assertTracePairs(t, events)
	skips := 0
	for _, event := range events {
		if event.ToolCallID == "b" {
			if event.Event != "tool_skipped" || event.ErrorCode != "USER_STEERING" {
				t.Fatal(event)
			}
			skips++
		}
	}
	if skips != 1 {
		t.Fatalf("skips=%d", skips)
	}
	if !errors.Is(q.Submit("late"), ErrSteeringClosed) {
		t.Fatal("closed queue accepted input")
	}
}

func TestSteeringDuringInference(t *testing.T) {
	q := &SteeringQueue{}
	entries := tool.Demo()
	entries[0].Execute = func(context.Context, string) (string, error) {
		t.Fatal("stale tool executed")
		return "", nil
	}
	calls := 0
	a := Agent{MaxSteps: 3, Tools: entries, Steering: q, Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		calls++
		if calls == 1 {
			if err := q.Submit("Stop reading."); err != nil {
				t.Fatal(err)
			}
			return request("a", "read_incident", "{}"), nil
		}
		if len(h) != 5 || h[3].ToolCallID != "a" || !strings.Contains(h[3].Content, "skipped") || h[4].Content != "Stop reading." {
			t.Fatal(h)
		}
		return llm.Message{Role: "assistant", Content: "done"}, nil
	})}
	if _, err := a.Run(context.Background(), "goal"); err != nil || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestSteeringSupersedesFinalAnswer(t *testing.T) {
	q := &SteeringQueue{}
	calls := 0
	a := Agent{MaxSteps: 2, Steering: q, Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		calls++
		if calls == 1 {
			if err := q.Submit("Answer in one sentence."); err != nil {
				t.Fatal(err)
			}
			return llm.Message{Role: "assistant", Content: "old answer"}, nil
		}
		if h[len(h)-1].Role != "user" || h[len(h)-1].Content != "Answer in one sentence." {
			t.Fatal(h)
		}
		return llm.Message{Role: "assistant", Content: "new answer"}, nil
	})}
	got, err := a.Run(context.Background(), "goal")
	if err != nil || got != "new answer" || calls != 2 {
		t.Fatalf("answer=%q calls=%d err=%v", got, calls, err)
	}
}

func TestSteeringWithBoundedContext(t *testing.T) {
	q := &SteeringQueue{}
	calls := 0
	a := Agent{
		MaxSteps: 3,
		Steering: q,
		Context:  &contextmanager.Manager{InputBudget: 3, Estimator: messageEstimator{}},
		Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			calls++
			if calls == 1 {
				if err := q.Submit("Answer in one sentence."); err != nil {
					t.Fatal(err)
				}
				return llm.Message{Role: "assistant", Content: "old answer"}, nil
			}
			if len(h) != 3 || h[1].Content != "goal" || h[2].Role != "user" || h[2].Content != "Answer in one sentence." {
				t.Fatal(h)
			}
			return llm.Message{Role: "assistant", Content: "new answer"}, nil
		}),
	}
	got, err := a.Run(context.Background(), "goal")
	if err != nil || got != "new answer" || calls != 2 {
		t.Fatalf("answer=%q calls=%d err=%v", got, calls, err)
	}
}

func TestSteeringQueueFIFO(t *testing.T) {
	q := &SteeringQueue{}
	if err := q.Submit(" "); err == nil {
		t.Fatal("empty message accepted")
	}
	for _, message := range []string{"first", "second"} {
		if err := q.Submit(message); err != nil {
			t.Fatal(err)
		}
	}
	got := q.drain()
	if strings.Join(got, ",") != "first,second" {
		t.Fatal(got)
	}
	if len(q.finish()) != 0 || !errors.Is(q.Submit("late"), ErrSteeringClosed) {
		t.Fatal("queue did not close")
	}
}
