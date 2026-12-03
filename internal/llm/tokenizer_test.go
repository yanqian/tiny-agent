package llm

import (
	"encoding/json"
	"testing"
)

func TestTokenizerEstimator(t *testing.T) {
	e, err := NewTokenizerEstimator("gpt-4o-mini-2024-07-18")
	if err != nil {
		t.Fatal(err)
	}
	messages := []Message{{Role: "user", Content: "Investigate demo-42"}}
	base, err := e.Estimate(messages, nil)
	if err != nil || base <= 0 {
		t.Fatalf("base=%d err=%v", base, err)
	}
	tools := []Tool{{Type: "function", Function: Definition{
		Name:        "read_metric",
		Description: "Retrieve a metric by exact name.",
		Parameters:  json.RawMessage(`{"type":"object"}`),
	}}}
	withTools, err := e.Estimate(messages, tools)
	if err != nil || withTools <= base {
		t.Fatalf("base=%d withTools=%d err=%v", base, withTools, err)
	}
	messages = append(messages,
		Message{Role: "assistant", ToolCalls: []Call{{ID: "a", Type: "function", Function: Function{Name: "read_metric", Arguments: `{"name":"checkout_errors"}`}}}},
		Message{Role: "tool", ToolCallID: "a", Content: "120 failed requests"},
	)
	withHistory, err := e.Estimate(messages, tools)
	if err != nil || withHistory <= withTools {
		t.Fatalf("withTools=%d withHistory=%d err=%v", withTools, withHistory, err)
	}
	again, err := e.Estimate(messages, tools)
	if err != nil || again != withHistory {
		t.Fatalf("estimate changed: %d %d %v", withHistory, again, err)
	}
}

func TestTokenizerUnsupportedModel(t *testing.T) {
	if _, err := NewTokenizerEstimator("unknown-model"); err == nil {
		t.Fatal("expected unsupported model error")
	}
}

func TestEstimateFields(t *testing.T) {
	e, err := NewTokenizerEstimator("gpt-4o-mini")
	if err != nil {
		t.Fatal(err)
	}
	messages := []Message{{Role: "user", Content: "Investigate demo-42"}}
	tools := []Tool{{Type: "function", Function: Definition{
		Name:        "read_metric",
		Description: "Retrieve a metric by name.",
		Parameters:  json.RawMessage(`{"type":"object"}`),
	}}}
	base, err := e.EstimateFields(messages, nil)
	if err != nil || base <= 0 {
		t.Fatalf("base=%d err=%v", base, err)
	}
	withTools, err := e.EstimateFields(messages, tools)
	if err != nil || withTools <= base {
		t.Fatalf("base=%d tools=%d err=%v", base, withTools, err)
	}
	messages = append(messages,
		Message{Role: "assistant", ToolCalls: []Call{{ID: "call-a", Type: "function", Function: Function{Name: "read_metric", Arguments: `{"name":"checkout_errors"}`}}}},
		Message{Role: "tool", ToolCallID: "call-a", Content: "120 failed requests"},
	)
	withHistory, err := e.EstimateFields(messages, tools)
	if err != nil || withHistory <= withTools {
		t.Fatalf("tools=%d history=%d err=%v", withTools, withHistory, err)
	}
	again, err := e.EstimateFields(messages, tools)
	if err != nil || again != withHistory {
		t.Fatalf("estimate changed: %d %d %v", withHistory, again, err)
	}
	tools[0].Function.Parameters = json.RawMessage(`{`)
	if _, err := e.EstimateFields(messages, tools); err == nil {
		t.Fatal("expected invalid schema error")
	}
}
