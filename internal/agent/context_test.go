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

type messageEstimator struct{}

func (messageEstimator) Estimate(messages []llm.Message, tools []llm.Tool) (int, error) {
	return len(messages) + len(tools), nil
}

func TestContextSelectionInLoop(t *testing.T) {
	for _, tc := range []struct {
		name string
		want []int
		mgr  *contextmanager.Manager
	}{
		{"unbounded", []int{2, 4, 6, 8}, nil},
		{"bounded", []int{2, 4, 4, 4}, &contextmanager.Manager{InputBudget: 6, Estimator: messageEstimator{}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var counts []int
			var logs []string
			a := Agent{
				MaxSteps: 4,
				Tools:    tool.Demo(),
				Context:  tc.mgr,
				Trace:    func(s string) { logs = append(logs, s) },
				Model: fake(func(_ context.Context, h []llm.Message, definitions []llm.Tool) (llm.Message, error) {
					counts = append(counts, len(h))
					if len(definitions) != 2 || h[0].Role != "system" || h[1].Content != "goal" {
						t.Fatal("fixed input changed")
					}
					if _, err := contextmanager.Groups(h); err != nil {
						t.Fatal(err)
					}
					n := len(counts)
					if n > 1 {
						wantID := []string{"a", "b", "c"}[n-2]
						if h[len(h)-1].ToolCallID != wantID {
							t.Fatal("latest result missing")
						}
					}
					if n == 4 {
						return llm.Message{Role: "assistant", Content: "done"}, nil
					}
					return request([]string{"a", "b", "c"}[n-1], "read_incident", `{"id":"demo-42"}`), nil
				}),
			}
			got, err := a.Run(context.Background(), "goal")
			if err != nil || got != "done" || !reflect.DeepEqual(counts, tc.want) {
				t.Fatalf("answer=%q counts=%v err=%v", got, counts, err)
			}
			if tc.mgr != nil && !strings.Contains(strings.Join(logs, "\n"), "history_messages=8 selected_messages=4 dropped_messages=4") {
				t.Fatal(logs)
			}
		})
	}
}

func TestContextBudgetStopsBeforeModel(t *testing.T) {
	for _, tc := range []struct {
		name   string
		budget int
		calls  int
	}{
		{"fixed input", 3, 0},
		{"latest interaction", 4, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			a := Agent{
				MaxSteps: 3,
				Tools:    tool.Demo(),
				Context:  &contextmanager.Manager{InputBudget: tc.budget, Estimator: messageEstimator{}},
				Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
					calls++
					return request("a", "read_incident", `{"id":"demo-42"}`), nil
				}),
			}
			_, err := a.Run(context.Background(), "goal")
			if !errors.Is(err, contextmanager.ErrBudget) || calls != tc.calls {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}
