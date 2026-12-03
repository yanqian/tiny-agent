package agent

import (
	"context"
	"encoding/json"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
)

func TestStructuredObservationCorrelation(t *testing.T) {
	n := 0
	a := Agent{MaxSteps: 2, Tools: tool.Demo(), ResultFormat: tool.StructuredResult, Model: fake(func(_ context.Context, history []llm.Message, _ []llm.Tool) (llm.Message, error) {
		n++
		if n == 1 {
			return request("metric-call", "read_metric", `{"name":"demo-42"}`), nil
		}
		last := history[len(history)-1]
		var observation struct {
			Status string `json:"status"`
			Error  struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(last.Content), &observation); err != nil {
			t.Fatal(err)
		}
		if last.Role != "tool" || last.ToolCallID != "metric-call" || observation.Status != "error" || observation.Error.Code != "METRIC_NOT_FOUND" {
			t.Fatalf("unexpected observation: %+v", last)
		}
		return llm.Message{Role: "assistant", Content: "Metric lookup failed."}, nil
	})}
	if _, err := a.Run(context.Background(), "test"); err != nil || n != 2 {
		t.Fatalf("calls=%d err=%v", n, err)
	}
}
