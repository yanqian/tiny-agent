package contextmanager

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
)

func TestBuildCompact(t *testing.T) {
	h := fixture()
	before, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	m := Manager{InputBudget: 5, Estimator: estimatorFunc(func(h []llm.Message, _ []llm.Tool) (int, error) {
		return len(h), nil
	})}
	calls := 0
	summarize := func(_ context.Context, request []llm.Message) (string, error) {
		calls++
		if calls == 1 && !strings.Contains(request[1].Content, "first") {
			t.Fatal("missing older observations")
		}
		if calls == 2 && (!strings.Contains(request[1].Content, "summary-one") || strings.Contains(request[1].Content, "first") || !strings.Contains(request[1].Content, "latest")) {
			t.Fatal("incorrect incremental compaction input")
		}
		if calls == 1 {
			return "summary-one", nil
		}
		return "summary-two", nil
	}
	got, state, err := m.BuildCompact(context.Background(), h, nil, CompactionState{}, summarize)
	if err != nil || len(got) != 5 || state.Through != 5 || calls != 1 || got[4].ToolCallID != "c" {
		t.Fatalf("messages=%v state=%+v calls=%d err=%v", got, state, calls, err)
	}
	if _, _, err := m.BuildCompact(context.Background(), h, nil, state, summarize); err != nil || calls != 1 {
		t.Fatalf("unexpected repeat compaction: %v calls=%d", err, calls)
	}
	after, err := json.Marshal(h)
	if err != nil || string(before) != string(after) {
		t.Fatal("history mutated")
	}
	h = append(h, llm.Message{Role: "assistant", ToolCalls: []llm.Call{{ID: "d", Type: "function"}}},
		llm.Message{Role: "tool", ToolCallID: "d", Content: "new"})
	got, state, err = m.BuildCompact(context.Background(), h, nil, state, summarize)
	if err != nil || state.Through != 7 || state.Summary != "summary-two" || calls != 2 || got[len(got)-1].ToolCallID != "d" {
		t.Fatalf("state=%+v calls=%d err=%v", state, calls, err)
	}
}

func TestBuildCompactBudgetFailure(t *testing.T) {
	m := Manager{InputBudget: 4, Estimator: estimatorFunc(func(h []llm.Message, _ []llm.Tool) (int, error) {
		return len(h), nil
	})}
	calls := 0
	_, state, err := m.BuildCompact(context.Background(), fixture(), nil, CompactionState{}, func(context.Context, []llm.Message) (string, error) {
		calls++
		return "summary", nil
	})
	if !errors.Is(err, ErrBudget) || calls != 1 || state.Summary != "" {
		t.Fatalf("state=%+v calls=%d err=%v", state, calls, err)
	}
	m.InputBudget = 3
	_, _, err = m.BuildCompact(context.Background(), fixture(), nil, CompactionState{}, func(context.Context, []llm.Message) (string, error) {
		t.Fatal("unexpected summarizer call")
		return "", nil
	})
	if !errors.Is(err, ErrBudget) {
		t.Fatal(err)
	}
}
