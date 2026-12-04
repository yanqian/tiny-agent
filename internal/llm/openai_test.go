package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
				if err == nil || !strings.Contains(err.Error(), "single tool call policy violated") || len(got.Message.ToolCalls) != 0 {
					t.Fatalf("expected whole-response rejection: %+v, %v", got, err)
				}
			} else if err != nil || len(got.Message.ToolCalls) != tc.calls {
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

func TestOpenAIUsage(t *testing.T) {
	for _, tc := range []struct {
		name    string
		usage   string
		present bool
		cached  *int
	}{
		{"reported", `,"usage":{"prompt_tokens":120,"completion_tokens":7,"prompt_tokens_details":{"cached_tokens":16}}`, true, intPointer(16)},
		{"zero-cache", `,"usage":{"prompt_tokens":120,"completion_tokens":7,"prompt_tokens_details":{"cached_tokens":0}}`, true, intPointer(0)},
		{"cache-unknown", `,"usage":{"prompt_tokens":120,"completion_tokens":7}`, true, nil},
		{"absent", "", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprint(w, `{"model":"test-model","choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}]`+tc.usage+`}`)
			}))
			defer server.Close()
			got, err := (OpenAI{Model: "test", Endpoint: server.URL}).Generate(context.Background(), []Message{{Role: "user", Content: "test"}}, nil)
			if err != nil || got.Model != "test-model" || got.Message.Content != "done" {
				t.Fatalf("unexpected response: %+v, %v", got, err)
			}
			if (got.Usage != nil) != tc.present {
				t.Fatalf("unexpected usage presence: %+v", got.Usage)
			}
			if !tc.present {
				return
			}
			if got.Usage.InputTokens != 120 || got.Usage.OutputTokens != 7 {
				t.Fatalf("unexpected counts: %+v", got.Usage)
			}
			if (got.Usage.CachedTokens == nil) != (tc.cached == nil) ||
				(tc.cached != nil && *got.Usage.CachedTokens != *tc.cached) {
				t.Fatalf("unexpected cached tokens: %+v", got.Usage)
			}
		})
	}
}

func intPointer(value int) *int {
	return &value
}

func TestOpenAICancellationInFlight(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	cancelled := make(chan struct{})
	go func() {
		defer close(cancelled)
		select {
		case <-started:
			cancel()
		case <-ctx.Done():
		}
	}()
	_, err := (OpenAI{Model: "test", Endpoint: server.URL}).Generate(ctx, []Message{{Role: "user", Content: "test"}}, nil)
	// Ensure the cancellation goroutine terminates even if Generate fails early.
	cancel()
	<-cancelled
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected request cancellation, got %v", err)
	}
	select {
	case <-started:
	default:
		t.Fatal("request never reached server")
	}
}
