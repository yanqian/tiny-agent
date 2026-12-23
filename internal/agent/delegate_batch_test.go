package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/tool"
	"tiny-agent/internal/trace"
)

func TestDelegateBatchConcurrentSettlement(t *testing.T) {
	for _, tc := range []struct {
		name       string
		secondCode string
		secondUsed int
	}{
		{"both succeed", "", 2},
		{"provider failure", "DELEGATE_FAILED", 1},
		{"budget exhausted", "DELEGATE_BUDGET", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			firstStarted := make(chan struct{})
			secondFinished := make(chan struct{})
			var returned RunState
			var traceBuf bytes.Buffer
			writer := trace.NewWriter(&traceBuf)
			// Exercise the shared tokenizer for both context selection and
			// tracing, while the two independent child loops overlap.
			estimator, err := llm.NewTokenizerEstimator("gpt-4o-mini")
			if err != nil {
				t.Fatal(err)
			}
			a := Agent{
				Delegate:     true,
				Events:       writer.Write,
				MaxSteps:     7, // 5 available for two children: 2 each, 1 unused
				Tools:        tool.Demo(),
				ResultFormat: tool.StructuredResult,
				Permission:   permission.NewPolicy(tool.DelegateTasksName, "read_incident", "read_metric"),
				Estimator:    estimator,
				Context:      &contextmanager.Manager{InputBudget: 8192, Estimator: llm.BudgetEstimator{Tokenizer: estimator}},
				Trace: func(message string) {
					if strings.HasPrefix(message, "subagent[2]: finish ") {
						close(secondFinished)
					}
				},
				Checkpoint: func(state RunState) error {
					if state.Phase == PhaseToolReturned {
						returned = state
					}
					return nil
				},
				Model: fake(func(ctx context.Context, h []llm.Message, defs []llm.Tool) (llm.Message, error) {
					if h[1].Content == "PARENT" {
						if len(h) == 2 {
							return request("batch", tool.DelegateTasksName, `{"tasks":["first","second"]}`), nil
						}
						if len(h) != 4 || h[3].ToolCallID != "batch" {
							return llm.Message{}, fmt.Errorf("unexpected parent history: %+v", h)
						}
						return llm.Message{Role: "assistant", Content: "parent finished"}, nil
					}
					if len(defs) != 2 || defs[0].Function.Name != "read_incident" || defs[1].Function.Name != "read_metric" {
						return llm.Message{}, errors.New("unexpected child capabilities")
					}
					switch h[1].Content {
					case "first":
						if len(h) == 2 {
							close(firstStarted)
							// The second child must finish before the first
							// even returns its first model response. This
							// proves overlap without relying on sleep timing.
							select {
							case <-secondFinished:
							case <-ctx.Done():
								return llm.Message{}, ctx.Err()
							}
							return request("first-call", "read_incident", `{"id":"demo-42"}`), nil
						}
						if len(h) != 4 || h[3].ToolCallID != "first-call" {
							return llm.Message{}, errors.New("first child history isolation failed")
						}
						return llm.Message{Role: "assistant", Content: "first answer"}, nil
					case "second":
						if len(h) == 2 {
							select {
							case <-firstStarted:
							case <-ctx.Done():
								return llm.Message{}, ctx.Err()
							}
							if tc.secondCode == "DELEGATE_FAILED" {
								return llm.Message{}, errors.New("synthetic provider error")
							}
							return request("second-call", "read_metric", `{"name":"checkout_errors"}`), nil
						}
						if len(h) != 4 || h[3].ToolCallID != "second-call" {
							return llm.Message{}, errors.New("second child history isolation failed")
						}
						if tc.secondCode == "DELEGATE_BUDGET" {
							return request("over-budget", "read_metric", `{"name":"checkout_errors"}`), nil
						}
						return llm.Message{Role: "assistant", Content: "second answer"}, nil
					default:
						return llm.Message{}, errors.New("unexpected task")
					}
				}),
			}
			answer, state, err := a.RunWithState(ctx, "PARENT")
			want := 2 + 2 + tc.secondUsed
			if err != nil || answer != "parent finished" || state.CurrentTask.ModelCalls != want ||
				state.CurrentTask.Step != 2 || returned.CurrentTask.ModelCalls != want-1 {
				t.Fatalf("answer=%q state=%+v checkpoint=%+v err=%v", answer, state, returned, err)
			}
			if writer.Err() != nil {
				t.Fatal(writer.Err())
			}
			events := decodeTrace(t, &traceBuf)
			assertTracePairs(t, events)
			var parentOperation string
			models, children, failedChildren := 0, 0, 0
			for _, event := range events {
				if event.Event == "model_finished" {
					models++
				}
				if event.Event == "tool_started" && event.RunID == state.ID {
					parentOperation = event.OperationID
				}
				if event.RunID != state.ID {
					if parentOperation == "" || event.ParentRunID != state.ID || event.ParentToolCallID != "batch" || event.ParentOperationID != parentOperation {
						t.Fatal("missing parent link", event)
					}
					if event.Event == "run_finished" {
						children++
						if event.Outcome == "failed" {
							failedChildren++
						}
					}
				}
			}
			wantFailed := 0
			if tc.secondCode != "" {
				wantFailed = 1
			}
			if models != want || children != 2 || failedChildren != wantFailed {
				t.Fatalf("trace models=%d children=%d failed=%d", models, children, failedChildren)
			}
			var results []batchResult
			if err := json.Unmarshal([]byte(state.History[3].Content), &results); err != nil {
				t.Fatal(err)
			}
			if len(results) != 2 || results[0].Task != "first" || results[1].Task != "second" ||
				results[0].ModelCalls != 2 || results[1].ModelCalls != tc.secondUsed || results[0].Error != nil {
				t.Fatalf("results=%+v", results)
			}
			var first delegationResult
			if err := json.Unmarshal(results[0].Result, &first); err != nil || first.Answer != "first answer" ||
				len(first.Evidence) != 1 || first.Evidence[0].Arguments != `{"id":"demo-42"}` ||
				!strings.Contains(first.Evidence[0].Observation, "checkout_errors") {
				t.Fatalf("first=%+v err=%v", first, err)
			}
			if tc.secondCode == "" {
				var second delegationResult
				if err := json.Unmarshal(results[1].Result, &second); err != nil || results[1].Error != nil ||
					second.Answer != "second answer" || len(second.Evidence) != 1 ||
					second.Evidence[0].Arguments != `{"name":"checkout_errors"}` ||
					!strings.Contains(second.Evidence[0].Observation, "120 failed") {
					t.Fatalf("second=%+v err=%v", second, err)
				}
			} else if results[1].Error == nil || results[1].Error.Code != tc.secondCode || results[1].Result != nil {
				t.Fatalf("missing independent child failure: %+v", results[1])
			}
		})
	}
}

func TestDelegateBatchRejectsWithoutBudget(t *testing.T) {
	a := Agent{
		Delegate:     true,
		MaxSteps:     3, // only one child call available after reserving parent call
		Tools:        tool.Demo(),
		ResultFormat: tool.StructuredResult,
		Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			if h[1].Content != "parent" {
				return llm.Message{}, errors.New("unexpected child execution")
			}
			if len(h) == 2 {
				return request("batch", tool.DelegateTasksName, `{"tasks":["first","second"]}`), nil
			}
			if !strings.Contains(h[len(h)-1].Content, "DELEGATE_BUDGET") {
				return llm.Message{}, errors.New("missing budget failure")
			}
			return llm.Message{Role: "assistant", Content: "no delegation"}, nil
		}),
	}
	_, state, err := a.RunWithState(context.Background(), "parent")
	if err != nil || state.CurrentTask.ModelCalls != 2 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
}

func TestDelegateBatchCancelSettlesAndRejectsResume(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	firstStarted := make(chan struct{})
	a := Agent{
		Delegate:   true,
		MaxSteps:   8,
		Tools:      tool.Demo(),
		Checkpoint: func(RunState) error { return nil },
		Model: fake(func(ctx context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			switch h[1].Content {
			case "parent":
				return request("batch", tool.DelegateTasksName, `{"tasks":["first","second"]}`), nil
			case "first":
				close(firstStarted)
			case "second":
				select {
				case <-firstStarted:
					cancel()
				case <-ctx.Done():
				}
			}
			<-ctx.Done()
			return llm.Message{}, ctx.Err()
		}),
	}
	_, state, err := a.RunWithState(ctx, "parent")
	if !errors.Is(err, context.Canceled) || state.Status != StatusCancelled ||
		state.Phase != PhaseToolExecuting || state.CurrentTask.ModelCalls != 3 {
		t.Fatalf("state=%+v err=%v", state, err)
	}
	if _, _, err := a.Resume(context.Background(), state, 0); err == nil || !strings.Contains(err.Error(), "not replay safe") {
		t.Fatalf("unexpected resume result: %v", err)
	}
}

func TestDelegateBatchDisabledOrDenied(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		a := Agent{
			Delegate:     enabled,
			MaxSteps:     8,
			Tools:        tool.Demo(),
			ResultFormat: tool.StructuredResult,
			Permission:   permission.NewPolicy(tool.DelegateTaskName, "read_incident", "read_metric"),
			Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
				if h[1].Content != "parent" {
					return llm.Message{}, errors.New("unauthorized child execution")
				}
				if len(h) == 2 {
					return request("batch", tool.DelegateTasksName, `{"tasks":["first","second"]}`), nil
				}
				code := "UNKNOWN_TOOL"
				if enabled {
					code = "PERMISSION_DENIED"
				}
				if !strings.Contains(h[len(h)-1].Content, code) {
					return llm.Message{}, errors.New("missing permission failure")
				}
				return llm.Message{Role: "assistant", Content: "done"}, nil
			}),
		}
		if _, state, err := a.RunWithState(context.Background(), "parent"); err != nil || state.CurrentTask.ModelCalls != 2 {
			t.Fatalf("enabled=%v state=%+v err=%v", enabled, state, err)
		}
	}
}
