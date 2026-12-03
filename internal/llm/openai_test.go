package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAIToolCallMode(t *testing.T) {
	for _, tc := range []struct {
		name   string
		single bool
		tools  bool
		calls  int
	}{
		{"multiple", false, true, 2},
		{"single", true, true, 1},
		{"single-no-call", true, true, 0},
		{"single-no-tools", true, false, 0},
		{"single-violation", true, true, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := make(chan map[string]json.RawMessage, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				requests <- body
				msg := Message{Role: "assistant", Content: "done"}
				reason := "stop"
				for i := 0; i < tc.calls; i++ {
					msg.ToolCalls = append(msg.ToolCalls, Call{ID: fmt.Sprintf("call-%d", i), Type: "function", Function: Function{Name: "read", Arguments: "{}"}})
					reason = "tool_calls"
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": msg, "finish_reason": reason}}})
			}))
			defer server.Close()

			var tools []Tool
			if tc.tools {
				tools = []Tool{{Type: "function", Function: Definition{Name: "read", Parameters: json.RawMessage(`{"type":"object"}`)}}}
			}
			model := OpenAI{APIKey: "test", Model: "test", Endpoint: server.URL, SingleToolCall: tc.single}
			got, err := model.Generate(context.Background(), []Message{{Role: "user", Content: "test"}}, tools)
			if tc.single && tc.calls > 1 {
				if err == nil || !strings.Contains(err.Error(), "single tool call policy violated") || len(got.ToolCalls) != 0 {
					t.Fatalf("expected whole-response rejection: %+v, %v", got, err)
				}
			} else if err != nil || len(got.ToolCalls) != tc.calls {
				t.Fatalf("unexpected result: %+v, %v", got, err)
			}
			select {
			case body := <-requests:
				value, present := body["parallel_tool_calls"]
				if tc.single && tc.tools {
					if !present || string(value) != "false" {
						t.Fatalf("expected explicit false, got %s", value)
					}
				} else if present {
					t.Fatalf("baseline or tool-free request changed: %s", value)
				}
			default:
				t.Fatal("no HTTP request captured")
			}
		})
	}
}
