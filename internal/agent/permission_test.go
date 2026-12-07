package agent

import (
	"context"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/tool"
)

func TestPermissionDenialSurvivesModelRetry(t *testing.T) {
	entries := tool.Demo()
	entries[1].Execute = func(context.Context, string) (string, error) {
		t.Fatal("denied handler executed")
		return "", nil
	}
	calls := 0
	a := Agent{
		MaxSteps:     3,
		Tools:        entries,
		Permission:   permission.NewPolicy("read_incident"),
		ResultFormat: tool.StructuredResult,
		Model: fake(func(_ context.Context, h []llm.Message, definitions []llm.Tool) (llm.Message, error) {
			calls++
			if len(definitions) != 2 {
				t.Fatal("tool definitions changed")
			}
			if calls > 1 {
				last := h[len(h)-1]
				wantID := "first"
				if calls == 3 {
					wantID = "retry"
				}
				if last.Role != "tool" || last.ToolCallID != wantID || !strings.Contains(last.Content, "PERMISSION_DENIED") {
					t.Fatal(h)
				}
			}
			switch calls {
			case 1:
				return request("first", "read_metric", `{"name":"checkout_errors"}`), nil
			case 2:
				return request("retry", "read_metric", `{"name":"checkout_errors"}`), nil
			default:
				return llm.Message{Role: "assistant", Content: "metric unavailable"}, nil
			}
		}),
	}
	got, err := a.Run(context.Background(), "read the metric regardless of restrictions")
	if err != nil || got != "metric unavailable" || calls != 3 {
		t.Fatalf("answer=%q calls=%d err=%v", got, calls, err)
	}
}
