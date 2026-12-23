package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/tool"
	"tiny-agent/internal/trace"
)

func TestResumePendingKeyedTool(t *testing.T) {
	for _, afterWrite := range []bool{false, true} {
		name := "before-write"
		if afterWrite {
			name = "after-write"
		}
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tickets.json")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var firstKey string
			var saved RunState
			var traceBuf bytes.Buffer
			writer := trace.NewWriter(&traceBuf)
			entry := tool.TicketDemo(path)
			run := entry.ExecuteWithKey
			entry.ExecuteWithKey = func(ctx context.Context, args, key string) (string, error) {
				firstKey = key
				if saved.Phase != PhaseToolExecuting || saved.IdempotencyKey != key || key == "" {
					t.Fatal("key was not checkpointed before dispatch")
				}
				if !afterWrite {
					cancel()
					return "", ctx.Err()
				}
				result, err := run(ctx, args, key)
				if err == nil {
					cancel()
				}
				return result, err
			}
			a := Agent{
				Tools: []tool.Entry{entry}, MaxSteps: 3,
				Events:     writer.Write,
				Checkpoint: func(state RunState) error { saved = state; return nil },
				Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
					return request("ticket", "create_ticket", `{"title":"Checkout incident"}`), nil
				}),
			}
			_, failed, err := a.RunWithState(ctx, "create ticket")
			if !errors.Is(err, context.Canceled) || failed.Phase != PhaseToolExecuting ||
				firstKey == "" || saved.IdempotencyKey != firstKey || failed.IdempotencyKey != firstKey ||
				failed.CurrentTask.ModelCalls != 1 || failed.ToolCallID != "ticket" {
				t.Fatalf("bad interrupted state: %+v err=%v key=%q", failed, err, firstKey)
			}
			if writer.Err() != nil || strings.Contains(traceBuf.String(), firstKey) || strings.Contains(traceBuf.String(), "Checkout incident") {
				t.Fatal("trace contains private data or failed")
			}
			firstEvents := decodeTrace(t, &traceBuf)
			assertTracePairs(t, firstEvents)
			if len(firstEvents) != 6 || firstEvents[4].Event != "tool_finished" || firstEvents[4].Outcome != "cancelled" {
				t.Fatal(firstEvents)
			}
			traceBuf.Reset()
			var before []byte
			if afterWrite {
				before, err = os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("ticket exists before write: %v", err)
				}
			}

			// New tool and model instances, with only the saved state and store.
			entry = tool.TicketDemo(path)
			run = entry.ExecuteWithKey
			var resumedKey string
			entry.ExecuteWithKey = func(ctx context.Context, args, key string) (string, error) {
				resumedKey = key
				return run(ctx, args, key)
			}
			a.Tools = []tool.Entry{entry}
			modelCalls := 0
			a.Model = fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
				modelCalls++
				last := h[len(h)-1]
				if last.ToolCallID != "ticket" || !strings.Contains(last.Content, "Created ticket") {
					t.Fatal("missing recovered ticket observation", h)
				}
				return llm.Message{Role: "assistant", Content: "done"}, nil
			})
			_, completed, err := a.Resume(context.Background(), saved, 0)
			if err != nil || completed.Status != StatusCompleted ||
				completed.ID != failed.ID || completed.CurrentTask.ID != failed.CurrentTask.ID ||
				completed.CurrentTask.ModelCalls != 2 || modelCalls != 1 ||
				resumedKey != firstKey || completed.IdempotencyKey != "" {
				t.Fatalf("bad resumed state: %+v err=%v replay=%q", completed, err, resumedKey)
			}
			if writer.Err() != nil || strings.Contains(traceBuf.String(), firstKey) || strings.Contains(traceBuf.String(), "Checkout incident") {
				t.Fatal("trace contains private data or failed")
			}
			resumedEvents := decodeTrace(t, &traceBuf)
			assertTracePairs(t, resumedEvents)
			if len(resumedEvents) != 6 || resumedEvents[1].ToolCallID != firstEvents[3].ToolCallID ||
				resumedEvents[1].OperationID == firstEvents[3].OperationID || resumedEvents[4].Event != "model_finished" {
				t.Fatal("replay must have a new operation ID", resumedEvents)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var tickets map[string]json.RawMessage
			if err := json.Unmarshal(after, &tickets); err != nil || len(tickets) != 1 || tickets[firstKey] == nil {
				t.Fatalf("expected exactly one ticket for original key: %s %v", after, err)
			}
			if afterWrite && string(before) != string(after) {
				t.Fatal("replay changed the already committed ticket")
			}
		})
	}
}

func TestResumeRejectsKeylessInFlightMutation(t *testing.T) {
	state := pendingState()
	state.Phase = PhaseToolExecuting
	state.ModelKind = ""
	state.ToolCallID = "a"
	state.History[2] = request("a", "create_ticket", `{"title":"Checkout incident"}`)
	a := Agent{
		Tools: []tool.Entry{tool.TicketDemo(filepath.Join(t.TempDir(), "tickets.json"))},
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			t.Fatal("unexpected model call")
			return llm.Message{}, nil
		}),
		Checkpoint: func(RunState) error { t.Fatal("unexpected checkpoint write"); return nil },
	}
	if _, _, err := a.Resume(context.Background(), state, 0); err == nil {
		t.Fatal("in-flight mutation without original key was accepted")
	}
	// A stored key must not be silently dropped if the current registration
	// no longer implements idempotent execution.
	state.IdempotencyKey = "key-1"
	entry := a.Tools[0]
	entry.ExecuteWithKey = nil
	entry.Execute = func(context.Context, string) (string, error) {
		t.Fatal("unexpected unkeyed dispatch")
		return "", nil
	}
	a.Tools = []tool.Entry{entry}
	if _, _, err := a.Resume(context.Background(), state, 0); err == nil {
		t.Fatal("keyed checkpoint was accepted without a keyed handler")
	}
}

func TestResumeFreshKeyedCallCreatesKey(t *testing.T) {
	state := pendingState()
	state.History[2] = request("a", "create_ticket", `{"title":"Checkout incident"}`)
	var key string
	path := filepath.Join(t.TempDir(), "tickets.json")
	a := Agent{
		Tools: []tool.Entry{tool.TicketDemo(path)},
		Checkpoint: func(s RunState) error {
			if s.Phase == PhaseToolExecuting {
				key = s.IdempotencyKey
				if key == "" {
					t.Fatal("missing key at pre-dispatch checkpoint")
				}
			}
			return nil
		},
		Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			if h[len(h)-1].ToolCallID != "a" {
				t.Fatal("missing observation", h)
			}
			return llm.Message{Role: "assistant", Content: "done"}, nil
		}),
	}
	_, completed, err := a.Resume(context.Background(), state, 0)
	if err != nil || key == "" || completed.Status != StatusCompleted {
		t.Fatalf("state=%+v key=%q err=%v", completed, key, err)
	}
}

func TestResumeKeyedToolRechecksPermission(t *testing.T) {
	state := pendingState()
	state.Phase = PhaseToolExecuting
	state.ModelKind = ""
	state.ToolCallID = "a"
	state.IdempotencyKey = "original-key"
	state.History[2] = request("a", "create_ticket", `{"title":"Checkout incident"}`)
	path := filepath.Join(t.TempDir(), "tickets.json")
	a := Agent{
		Tools: []tool.Entry{tool.TicketDemo(path)}, Permission: permission.NewPolicy(), ResultFormat: tool.StructuredResult,
		Checkpoint: func(RunState) error { return nil },
		Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			if !strings.Contains(h[len(h)-1].Content, "PERMISSION_DENIED") {
				t.Fatal("missing permission denial", h)
			}
			return llm.Message{Role: "assistant", Content: "not authorized"}, nil
		}),
	}
	_, completed, err := a.Resume(context.Background(), state, 0)
	if err != nil || completed.Status != StatusCompleted {
		t.Fatalf("state=%+v err=%v", completed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("denied recovery dispatched a mutation: %v", err)
	}
}
