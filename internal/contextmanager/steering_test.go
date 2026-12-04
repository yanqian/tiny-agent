package contextmanager

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
)

func steeredHistory() []llm.Message {
	h := fixture()
	result := append([]llm.Message(nil), h[:5]...)
	result = append(result, llm.Message{Role: "user", Content: "Do not write files."})
	result = append(result, h[5:]...)
	return append(result, llm.Message{Role: "user", Content: "Answer briefly."})
}

func TestBuildPinsSteering(t *testing.T) {
	h := steeredHistory()
	m := Manager{InputBudget: 6, Estimator: estimatorFunc(func(h []llm.Message, _ []llm.Tool) (int, error) {
		return len(h), nil
	})}
	got, err := m.Build(h, nil)
	want := append(append([]llm.Message(nil), h[:2]...), h[5:]...)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("context=%v err=%v", got, err)
	}
	if _, err := Groups(got); err != nil {
		t.Fatal(err)
	}
	m.InputBudget = 3
	if _, err := m.Build(h, nil); !errors.Is(err, ErrBudget) {
		t.Fatalf("expected pinned-input error: %v", err)
	}
}

func TestBuildCompactPinsSteering(t *testing.T) {
	h := steeredHistory()
	m := Manager{InputBudget: 7, Estimator: estimatorFunc(func(h []llm.Message, _ []llm.Tool) (int, error) {
		return len(h), nil
	})}
	calls := 0
	summarize := func(_ context.Context, request []llm.Message) (string, error) {
		calls++
		if !strings.Contains(request[1].Content, "Do not write files.") || !strings.Contains(request[1].Content, "Answer briefly.") {
			t.Fatal("missing original instructions in compaction input")
		}
		return "Earlier evidence.", nil
	}
	got, state, err := m.BuildCompact(context.Background(), h, nil, CompactionState{}, summarize)
	if err != nil || calls != 1 || state.Through != 6 || len(got) != 7 {
		t.Fatalf("context=%v state=%+v calls=%d err=%v", got, state, calls, err)
	}
	if got[2].Role != "user" || got[2].Content != h[5].Content || got[3].Role != "assistant" ||
		got[5].ToolCallID != "c" || got[6].Role != "user" || got[6].Content != h[8].Content {
		t.Fatal(got)
	}
	if _, _, err := m.BuildCompact(context.Background(), h, nil, state, summarize); err != nil || calls != 1 {
		t.Fatalf("unexpected repeated compression: calls=%d err=%v", calls, err)
	}
	m.InputBudget = 3
	if _, _, err := m.BuildCompact(context.Background(), h, nil, state, summarize); !errors.Is(err, ErrBudget) || calls != 1 {
		t.Fatalf("expected budget failure without compaction: calls=%d err=%v", calls, err)
	}
}

func TestGroupsAcceptSupersededReply(t *testing.T) {
	h := append(fixture()[:2], llm.Message{Role: "assistant", Content: "old"}, llm.Message{Role: "user", Content: "revise"})
	if groups, err := Groups(h); err != nil || len(groups) != 0 {
		t.Fatalf("groups=%v err=%v", groups, err)
	}
}
