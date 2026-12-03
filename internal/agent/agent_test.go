package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
)

type fake func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error)

func (f fake) Generate(ctx context.Context, h []llm.Message, t []llm.Tool) (llm.Response, error) {
	message, err := f(ctx, h, t)
	return llm.Response{Message: message}, err
}

func request(id, name, args string) llm.Message {
	return llm.Message{Role: "assistant", ToolCalls: []llm.Call{{ID: id, Type: "function", Function: llm.Function{Name: name, Arguments: args}}}}
}

func TestLoop(t *testing.T) {
	n := 0
	a := Agent{MaxSteps: 3, Tools: tool.Demo(), Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		n++
		switch n {
		case 1:
			return request("a", "read_incident", `{"id":"demo-42"}`), nil
		case 2:
			if h[len(h)-1].ToolCallID != "a" || !strings.Contains(h[len(h)-1].Content, "checkout_errors") {
				t.Fatal(h)
			}
			return request("b", "read_metric", `{"name":"checkout_errors"}`), nil
		default:
			if h[len(h)-1].ToolCallID != "b" || !strings.Contains(h[len(h)-1].Content, "120") {
				t.Fatal(h)
			}
			return llm.Message{Role: "assistant", Content: "120 failed requests; user count unknown."}, nil
		}
	})}
	got, err := a.Run(context.Background(), "Investigate demo-42")
	if err != nil || n != 3 || !strings.Contains(got, "unknown") {
		t.Fatalf("%q %v %d", got, err, n)
	}
}

func TestBudgetSkipsFinalTool(t *testing.T) {
	called := false
	entries := tool.Demo()
	entries[0].Execute = func(context.Context, string) (string, error) { called = true; return "", nil }
	a := Agent{MaxSteps: 1, Tools: entries, Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
		return request("a", "read_incident", "{}"), nil
	})}
	_, err := a.Run(context.Background(), "test")
	if !errors.Is(err, ErrBudget) || called {
		t.Fatalf("%v called=%v", err, called)
	}
}

func TestDirect(t *testing.T) {
	a := Agent{MaxSteps: 1, Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
		return llm.Message{Role: "assistant", Content: "hello"}, nil
	})}
	got, err := a.Run(context.Background(), "hello")
	if err != nil || got != "hello" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestToolFailure(t *testing.T) {
	n := 0
	a := Agent{MaxSteps: 2, Tools: tool.Demo(), Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		n++
		if n == 1 {
			return request("a", "read_incident", `{"id":"missing"}`), nil
		}
		if h[len(h)-1].ToolCallID != "a" || !strings.Contains(h[len(h)-1].Content, "not found") {
			t.Fatal(h)
		}
		return llm.Message{Role: "assistant", Content: "Record unavailable"}, nil
	})}
	if _, err := a.Run(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}
}

func TestCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := Agent{MaxSteps: 1, Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
		t.Fatal("unexpected call")
		return llm.Message{}, nil
	})}
	if _, err := a.Run(ctx, "test"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestModelFailure(t *testing.T) {
	want := errors.New("model failed")
	a := Agent{MaxSteps: 1, Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) { return llm.Message{}, want })}
	if _, err := a.Run(context.Background(), "test"); !errors.Is(err, want) {
		t.Fatal(err)
	}
}

func TestTraceUsageUnavailable(t *testing.T) {
	var logs []string
	a := Agent{
		MaxSteps:   1,
		TraceUsage: true,
		Trace:      func(s string) { logs = append(logs, s) },
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			return llm.Message{Role: "assistant", Content: "done"}, nil
		}),
	}
	if _, err := a.Run(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(logs, "\n"), "usage unavailable") {
		t.Fatal(logs)
	}
}
