package checkpoint

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tiny-agent/internal/agent"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
	"tiny-agent/internal/trace"
)

// Use the normal Agent, Runtime and disk stores; only the model and the
// selected checkpoint write are controlled by the test.
type fakeModel func(context.Context, []llm.Message, []llm.Tool) (llm.Response, error)

func (f fakeModel) Generate(ctx context.Context, messages []llm.Message, tools []llm.Tool) (llm.Response, error) {
	return f(ctx, messages, tools)
}

func ticketRequest() llm.Response {
	return llm.Response{Message: llm.Message{
		Role: "assistant",
		ToolCalls: []llm.Call{{
			ID: "ticket", Type: "function",
			Function: llm.Function{Name: "create_ticket", Arguments: `{"title":"Checkout incident"}`},
		}},
	}}
}

func TestReliabilityCheckpointFailureBeforeDispatch(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: filepath.Join(dir, "checkpoints")}
	path := filepath.Join(dir, "tickets.json")
	entry := tool.TicketDemo(path)
	modelCalls, toolCalls, failedWrites := 0, 0, 0
	execute := entry.ExecuteWithKey
	entry.ExecuteWithKey = func(ctx context.Context, args, key string) (string, error) {
		toolCalls++
		return execute(ctx, args, key)
	}
	injected := errors.New("injected checkpoint write failure")
	var lastSaved agent.RunState
	var buf bytes.Buffer
	writer := trace.NewWriter(&buf)
	a := agent.Agent{
		MaxSteps: 3,
		Tools:    []tool.Entry{entry},
		Events:   writer.Write,
		Model: fakeModel(func(context.Context, []llm.Message, []llm.Tool) (llm.Response, error) {
			modelCalls++
			return ticketRequest(), nil
		}),
		Checkpoint: func(state agent.RunState) error {
			if state.Phase == agent.PhaseToolExecuting {
				failedWrites++
				return injected
			}
			if err := store.Save(state); err != nil {
				return err
			}
			lastSaved = state
			return nil
		},
	}

	_, failed, err := a.RunWithState(context.Background(), "create ticket")
	if !errors.Is(err, agent.ErrCheckpoint) || !errors.Is(err, injected) ||
		failed.Status != agent.StatusFailed || failed.Phase != agent.PhaseToolExecuting ||
		modelCalls != 1 || toolCalls != 0 || failedWrites != 1 {
		t.Fatalf("state=%+v err=%v models=%d tools=%d failed writes=%d", failed, err, modelCalls, toolCalls, failedWrites)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ticket store should not exist: %v", err)
	}
	saved, err := store.Load(failed.ID)
	if err != nil || !reflect.DeepEqual(saved, lastSaved) ||
		saved.Phase != agent.PhaseModelReturned || saved.Status != agent.StatusRunning ||
		saved.CurrentTask.ModelCalls != 1 || saved.IdempotencyKey != "" {
		t.Fatalf("last recoverable snapshot=%+v err=%v", saved, err)
	}
	events := reliabilityEvents(t, &buf, writer, failed.ID)
	want := []string{"run_started", "model_started", "model_finished", "run_finished"}
	if len(events) != len(want) {
		t.Fatal(events)
	}
	for i, name := range want {
		if events[i].Event != name {
			t.Fatal(events)
		}
	}
	if events[3].Outcome != "failed" || events[3].ErrorCode != "CHECKPOINT_FAILED" {
		t.Fatal(events[3])
	}
}

func TestReliabilityResumeCommittedTicketFromDisk(t *testing.T) {
	dir := t.TempDir()
	store := Store{Dir: filepath.Join(dir, "checkpoints")}
	path := filepath.Join(dir, "tickets.json")
	entry := tool.TicketDemo(path)
	execute := entry.ExecuteWithKey
	var firstKey, observation string
	firstCalls := 0
	entry.ExecuteWithKey = func(ctx context.Context, args, key string) (string, error) {
		firstCalls++
		firstKey = key
		result, err := execute(ctx, args, key)
		observation = result
		return result, err
	}
	injected := errors.New("injected checkpoint write failure after tool return")
	var firstBuf bytes.Buffer
	firstWriter := trace.NewWriter(&firstBuf)
	a := agent.Agent{
		MaxSteps: 3,
		Tools:    []tool.Entry{entry},
		Events:   firstWriter.Write,
		Model: fakeModel(func(context.Context, []llm.Message, []llm.Tool) (llm.Response, error) {
			return ticketRequest(), nil
		}),
		Checkpoint: func(state agent.RunState) error {
			// The external write succeeded, but the observation never reaches
			// the durable checkpoint. The previous in-flight key must survive.
			if state.Phase == agent.PhaseToolReturned {
				return injected
			}
			return store.Save(state)
		},
	}

	_, failed, err := a.RunWithState(context.Background(), "create ticket")
	if !errors.Is(err, agent.ErrCheckpoint) || !errors.Is(err, injected) ||
		failed.Status != agent.StatusFailed || failed.Phase != agent.PhaseToolReturned ||
		firstCalls != 1 || firstKey == "" || observation == "" {
		t.Fatalf("state=%+v err=%v calls=%d", failed, err, firstCalls)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var tickets map[string]json.RawMessage
	if err := json.Unmarshal(before, &tickets); err != nil || len(tickets) != 1 || tickets[firstKey] == nil {
		t.Fatalf("expected one committed ticket: %s err=%v", before, err)
	}
	firstEvents := reliabilityEvents(t, &firstBuf, firstWriter, failed.ID)
	if len(firstEvents) != 6 || firstEvents[3].Event != "tool_started" ||
		firstEvents[4].Event != "tool_finished" || firstEvents[4].Outcome != "success" ||
		firstEvents[5].Event != "run_finished" || firstEvents[5].Outcome != "failed" ||
		firstEvents[5].ErrorCode != "CHECKPOINT_FAILED" {
		t.Fatal(firstEvents)
	}

	// New Agent, model, registration, store handle and trace writer. Only
	// the checkpoint and ticket files serve as recovery input.
	reopened := Store{Dir: store.Dir}
	saved, err := reopened.Load(failed.ID)
	if err != nil || saved.Phase != agent.PhaseToolExecuting || saved.Status != agent.StatusRunning ||
		saved.ToolCallID != "ticket" || saved.IdempotencyKey != firstKey ||
		saved.CurrentTask.ModelCalls != 1 || saved.CurrentTask.MaxModelCalls != 3 ||
		len(saved.History) != 3 || saved.History[2].Role != "assistant" {
		t.Fatalf("in-flight checkpoint=%+v err=%v", saved, err)
	}
	replayed := tool.TicketDemo(path)
	replay := replayed.ExecuteWithKey
	replayCalls, modelCalls := 0, 0
	replayed.ExecuteWithKey = func(ctx context.Context, args, key string) (string, error) {
		replayCalls++
		if key != saved.IdempotencyKey {
			t.Fatal("resume did not reuse the persisted idempotency key")
		}
		return replay(ctx, args, key)
	}
	var resumedBuf bytes.Buffer
	resumedWriter := trace.NewWriter(&resumedBuf)
	b := agent.Agent{
		Tools:      []tool.Entry{replayed},
		Events:     resumedWriter.Write,
		Checkpoint: reopened.Save,
		Model: fakeModel(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Response, error) {
			modelCalls++
			if len(h) != 4 {
				t.Fatalf("unexpected recovered history: %+v", h)
			}
			last := h[len(h)-1]
			if last.Role != "tool" || last.ToolCallID != "ticket" || last.Content != observation {
				t.Fatalf("expected original ticket observation, got %+v", h)
			}
			return llm.Response{Message: llm.Message{Role: "assistant", Content: "done"}}, nil
		}),
	}
	answer, completed, err := b.Resume(context.Background(), saved, 0)
	if err != nil || answer != "done" || completed.Status != agent.StatusCompleted ||
		completed.ID != saved.ID || completed.CurrentTask.ID != saved.CurrentTask.ID ||
		completed.CurrentTask.ModelCalls != 2 || completed.CurrentTask.MaxModelCalls != 3 ||
		completed.IdempotencyKey != "" || replayCalls != 1 || modelCalls != 1 {
		t.Fatalf("state=%+v err=%v replay=%d model=%d answer=%q", completed, err, replayCalls, modelCalls, answer)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("ticket store changed during replay: %s err=%v", after, err)
	}
	resumedEvents := reliabilityEvents(t, &resumedBuf, resumedWriter, saved.ID)
	if len(resumedEvents) != 6 || !resumedEvents[0].Resumed ||
		resumedEvents[0].TaskModelCalls != 1 || resumedEvents[1].Event != "tool_started" ||
		resumedEvents[1].ToolCallID != firstEvents[3].ToolCallID ||
		resumedEvents[1].OperationID == firstEvents[3].OperationID ||
		resumedEvents[2].Event != "tool_finished" || resumedEvents[2].Outcome != "success" ||
		resumedEvents[5].Outcome != "completed" || !resumedEvents[5].Resumed ||
		resumedEvents[5].TaskModelCalls != 2 || resumedEvents[5].TaskID != saved.CurrentTask.ID {
		t.Fatal(resumedEvents)
	}
	data, err := os.ReadFile(filepath.Join(reopened.Dir, completed.ID+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var final agent.RunState
	if err := json.Unmarshal(data, &final); err != nil || !reflect.DeepEqual(final, completed) {
		t.Fatalf("terminal checkpoint=%+v err=%v", final, err)
	}
	if _, err := reopened.Load(completed.ID); err == nil {
		t.Fatal("completed checkpoint accepted for resume")
	}
}

func reliabilityEvents(t *testing.T, buf *bytes.Buffer, writer *trace.Writer, runID string) []trace.Event {
	t.Helper()
	if err := writer.Err(); err != nil {
		t.Fatal(err)
	}
	var events []trace.Event
	decoder := json.NewDecoder(buf)
	for {
		var event trace.Event
		if err := decoder.Decode(&event); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if event.RunID != runID || event.OperationID == "" {
			t.Fatal(event)
		}
		events = append(events, event)
	}
	open := make(map[string]string)
	for _, event := range events {
		switch event.Event {
		case "run_started", "model_started", "tool_started":
			if _, exists := open[event.OperationID]; exists {
				t.Fatal(event)
			}
			open[event.OperationID] = event.Event
		case "run_finished", "model_finished", "tool_finished":
			if open[event.OperationID] != strings.TrimSuffix(event.Event, "_finished")+"_started" ||
				event.DurationMS == nil || *event.DurationMS < 0 {
				t.Fatal(event)
			}
			delete(open, event.OperationID)
		default:
			t.Fatal(event)
		}
	}
	if len(open) != 0 {
		t.Fatalf("unpaired trace operations: %v", open)
	}
	return events
}
