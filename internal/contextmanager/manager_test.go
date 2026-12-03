package contextmanager

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
)

type estimatorFunc func([]llm.Message, []llm.Tool) (int, error)

func (f estimatorFunc) Estimate(messages []llm.Message, tools []llm.Tool) (int, error) {
	return f(messages, tools)
}

func fixture() []llm.Message {
	return []llm.Message{
		{Role: "system", Content: "system"},
		{Role: "user", Content: "goal"},
		{Role: "assistant", ToolCalls: []llm.Call{{ID: "a", Type: "function"}, {ID: "b", Type: "function"}}},
		{Role: "tool", ToolCallID: "a", Content: "first"},
		{Role: "tool", ToolCallID: "b", Content: "second"},
		{Role: "assistant", ToolCalls: []llm.Call{{ID: "c", Type: "function"}}},
		{Role: "tool", ToolCallID: "c", Content: "latest"},
	}
}

func TestGroups(t *testing.T) {
	h := fixture()
	got, err := Groups(h)
	want := []Group{{Start: 2, End: 5}, {Start: 5, End: 7}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("groups=%v err=%v", got, err)
	}
	h[3], h[4] = h[4], h[3]
	if _, err := Groups(h); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidHistory(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func([]llm.Message) []llm.Message
	}{
		{"missing prefix", func(h []llm.Message) []llm.Message { return h[1:] }},
		{"missing result", func(h []llm.Message) []llm.Message { return h[:6] }},
		{"duplicate result", func(h []llm.Message) []llm.Message { h[4].ToolCallID = "a"; return h }},
		{"unknown result", func(h []llm.Message) []llm.Message { h[3].ToolCallID = "unknown"; return h }},
		{"duplicate call", func(h []llm.Message) []llm.Message { h[2].ToolCalls[1].ID = "a"; return h }},
		{"empty call ID", func(h []llm.Message) []llm.Message { h[2].ToolCalls[0].ID = ""; return h }},
		{"orphan result", func(h []llm.Message) []llm.Message { return append(h, h[6]) }},
		{"unexpected user", func(h []llm.Message) []llm.Message { h[3].Role = "user"; return h }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Groups(tc.change(fixture())); !errors.Is(err, ErrInvalidHistory) {
				t.Fatalf("expected invalid history, got %v", err)
			}
		})
	}
}

func TestBuild(t *testing.T) {
	// Each message costs 10 units; each tool definition costs 5.
	estimator := estimatorFunc(func(h []llm.Message, tools []llm.Tool) (int, error) {
		return 10*len(h) + 5*len(tools), nil
	})
	tools := []llm.Tool{{Type: "function"}}
	for _, tc := range []struct {
		name   string
		budget int
		start  int
		fail   bool
	}{
		{"all fit exactly", 75, 2, false},
		{"drop complete multi-call group", 45, 5, false},
		{"one below full budget", 74, 5, false},
		{"fixed input too large", 24, 0, true},
		{"latest group too large", 44, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := fixture()
			before, err := json.Marshal(h)
			if err != nil {
				t.Fatal(err)
			}
			got, err := (Manager{InputBudget: tc.budget, Estimator: estimator}).Build(h, tools)
			if tc.fail {
				if !errors.Is(err, ErrBudget) {
					t.Fatalf("expected budget error, got %v", err)
				}
				return
			}
			want := append(append([]llm.Message(nil), h[:2]...), h[tc.start:]...)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("context=%+v err=%v", got, err)
			}
			if _, err := Groups(got); err != nil {
				t.Fatal(err)
			}
			got[0].Content = "changed"
			after, err := json.Marshal(h)
			if err != nil || string(before) != string(after) {
				t.Fatalf("history changed: %v", err)
			}
		})
	}
}

func TestBuildPinnedOnly(t *testing.T) {
	h := fixture()[:2]
	m := Manager{InputBudget: 2, Estimator: estimatorFunc(func(h []llm.Message, _ []llm.Tool) (int, error) {
		return len(h), nil
	})}
	got, err := m.Build(h, nil)
	if err != nil || !reflect.DeepEqual(got, h) {
		t.Fatalf("context=%v err=%v", got, err)
	}
}

func TestBuildDoesNotSkipLargeGroup(t *testing.T) {
	h := fixture()
	h = append(h, llm.Message{Role: "assistant", ToolCalls: []llm.Call{{ID: "d", Type: "function"}}},
		llm.Message{Role: "tool", ToolCallID: "d", Content: "end"})
	h[6].Content = strings.Repeat("x", 100)
	m := Manager{InputBudget: 10, Estimator: estimatorFunc(func(h []llm.Message, _ []llm.Tool) (int, error) {
		total := len(h)
		for _, message := range h {
			if len(message.Content) >= 100 {
				total += 100
			}
		}
		return total, nil
	})}
	got, err := m.Build(h, nil)
	want := append(append([]llm.Message(nil), h[:2]...), h[7:]...)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("context=%v err=%v", got, err)
	}
}

func TestBuildEstimatorFailure(t *testing.T) {
	want := errors.New("estimator failed")
	m := Manager{InputBudget: 100, Estimator: estimatorFunc(func([]llm.Message, []llm.Tool) (int, error) {
		return 0, want
	})}
	if _, err := m.Build(fixture(), nil); !errors.Is(err, want) {
		t.Fatal(err)
	}
}
