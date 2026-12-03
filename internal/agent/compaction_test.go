package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
)

func TestCompactionCountsAgainstModelBudget(t *testing.T) {
	for _, limit := range []int{3, 4} {
		calls := 0
		a := Agent{
			MaxSteps: limit,
			Tools:    tool.Demo(),
			Context:  &contextmanager.Manager{InputBudget: 7, Estimator: messageEstimator{}},
			Compact:  true,
			Model: fake(func(_ context.Context, h []llm.Message, tools []llm.Tool) (llm.Message, error) {
				calls++
				switch calls {
				case 1:
					return request("a", "read_incident", `{"id":"demo-42"}`), nil
				case 2:
					return request("b", "read_metric", `{"name":"checkout_errors"}`), nil
				case 3:
					if len(tools) != 0 || !strings.Contains(h[1].Content, "checkout_errors") {
						t.Fatal("invalid compaction request")
					}
					return llm.Message{Role: "assistant", Content: "Checkout failures; users unknown."}, nil
				default:
					if len(h) != 5 || !strings.Contains(h[2].Content, "users unknown") || h[4].ToolCallID != "b" {
						t.Fatal("invalid compacted context")
					}
					return llm.Message{Role: "assistant", Content: "done"}, nil
				}
			}),
		}
		_, err := a.Run(context.Background(), "goal")
		if limit == 3 {
			if !errors.Is(err, ErrBudget) || calls != 2 {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		} else if err != nil || calls != 4 {
			t.Fatalf("calls=%d err=%v", calls, err)
		}
	}
}
