package agent

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/session"
	"tiny-agent/internal/tool"
)

func TestSessionContinuesAcrossRuns(t *testing.T) {
	store := session.Store{Dir: t.TempDir()}
	first, err := store.Load("demo")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	a := Agent{Session: first, MaxSteps: 2, Tools: tool.Demo(), Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		n++
		if n == 1 {
			return request("metric", "read_metric", `{"name":"checkout_errors"}`), nil
		}
		if !strings.Contains(h[len(h)-1].Content, "120") {
			t.Fatal(h)
		}
		return llm.Message{Role: "assistant", Content: "120 failed requests"}, nil
	})}
	if _, err := a.Run(context.Background(), "Investigate checkout errors."); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(*first); err != nil {
		t.Fatal(err)
	}
	restored, err := store.Load("demo")
	if err != nil {
		t.Fatal(err)
	}
	// A new Agent has only one model call available, independently of the first run.
	b := Agent{Session: restored, MaxSteps: 1, RecoveryPolicy: GuidedRecovery, Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		prompt, _ := GuidedRecovery.systemPrompt()
		if len(h) != 6 || h[0].Content != prompt || h[0].Role != "system" {
			t.Fatal(h)
		}
		if h[2].ToolCalls[0].ID != "metric" || h[3].ToolCallID != "metric" || !strings.Contains(h[3].Content, "120") {
			t.Fatal(h)
		}
		if h[4].Content != "120 failed requests" || h[5].Content != "How many requests failed?" {
			t.Fatal(h)
		}
		return llm.Message{Role: "assistant", Content: "120"}, nil
	})}
	answer, err := b.Run(context.Background(), "How many requests failed?")
	if err != nil || answer != "120" || len(restored.History) != 6 {
		t.Fatalf("answer=%q history=%+v err=%v", answer, restored.History, err)
	}
	other, err := store.Load("other")
	if err != nil {
		t.Fatal(err)
	}
	b.Model = fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
		if len(h) != 2 || h[1].Content != "How many requests failed?" {
			t.Fatal(h)
		}
		return llm.Message{Role: "assistant", Content: "I do not know"}, nil
	})
	for _, current := range []*session.Session{other, nil} {
		b.Session = current
		if _, err := b.Run(context.Background(), "How many requests failed?"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSessionFailureDoesNotChangeHistory(t *testing.T) {
	current := &session.Session{ID: "demo", History: []llm.Message{
		{Role: "user", Content: "First"},
		{Role: "assistant", Content: "Done"},
	}}
	before := append([]llm.Message(nil), current.History...)
	a := Agent{Session: current, MaxSteps: 1, Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
		return request("a", "read_metric", "{}"), nil
	})}
	if _, err := a.Run(context.Background(), "Second"); !errors.Is(err, ErrBudget) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(current.History, before) {
		t.Fatalf("failed run changed history: %+v", current.History)
	}
}
