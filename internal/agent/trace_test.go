package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/tool"
	"tiny-agent/internal/trace"
)

type traceModel func(context.Context, []llm.Message, []llm.Tool) (llm.Response, error)

func (m traceModel) Generate(ctx context.Context, messages []llm.Message, defs []llm.Tool) (llm.Response, error) {
	return m(ctx, messages, defs)
}

func TestTraceOutcomesAndUsage(t *testing.T) {
	for _, format := range []tool.ResultFormat{tool.TextResult, tool.StructuredResult} {
		t.Run(string(format), func(t *testing.T) {
			var buf bytes.Buffer
			writer := trace.NewWriter(&buf)
			calls := 0
			a := Agent{
				MaxSteps:     4,
				Tools:        tool.Demo(),
				Permission:   permission.NewPolicy("read_metric"),
				ResultFormat: format,
				Events:       writer.Write,
				Model: traceModel(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Response, error) {
					calls++
					switch calls {
					case 1:
						reply := request("denied", "read_incident", `{"id":"PRIVATE_ARGUMENT"}`)
						reply.ToolCalls = append(reply.ToolCalls,
							request("missing", "read_metric", `{"name":"PRIVATE_METRIC"}`).ToolCalls...,
						)
						reply.ToolCalls = append(reply.ToolCalls,
							request("ok", "read_metric", `{"name":"checkout_errors"}`).ToolCalls...,
						)
						return llm.Response{Message: reply, Model: "fake", Usage: &llm.Usage{InputTokens: 12, OutputTokens: 3}}, nil
					case 2:
						if len(h) != 6 || !strings.Contains(h[3].Content, "denied") || !strings.Contains(h[4].Content, "metric not found") || !strings.Contains(h[5].Content, "120 failed") {
							t.Fatal(h)
						}
						return llm.Response{Message: llm.Message{Role: "assistant", Content: "PRIVATE_ANSWER"}}, nil
					default:
						return llm.Response{}, errors.New("unexpected model call")
					}
				}),
			}
			_, state, err := a.RunWithState(context.Background(), "PRIVATE_PROMPT")
			if err != nil || writer.Err() != nil {
				t.Fatalf("run=%v trace=%v", err, writer.Err())
			}
			for _, private := range []string{"PRIVATE_", "checkout_errors", "120 failed"} {
				if strings.Contains(buf.String(), private) {
					t.Fatalf("trace includes payload %q", private)
				}
			}
			events := decodeTrace(t, &buf)
			assertTracePairs(t, events)
			if len(events) != 12 || events[0].RunID != state.ID || events[11].Outcome != "completed" {
				t.Fatal(events)
			}
			if events[2].Usage == nil || events[2].Usage.InputTokens != 12 || events[2].Usage.CachedTokens != nil || events[10].Usage != nil {
				t.Fatal("unexpected observed usage", events)
			}
			for i, want := range []struct{ outcome, code string }{
				{"denied", "PERMISSION_DENIED"},
				{"failed", "METRIC_NOT_FOUND"},
				{"success", ""},
			} {
				event := events[4+i*2]
				if event.Event != "tool_finished" || event.Outcome != want.outcome || event.ErrorCode != want.code {
					t.Fatalf("unexpected tool finish %+v", event)
				}
			}
		})
	}
}

func TestTraceModelFailure(t *testing.T) {
	for _, tc := range []struct {
		err     error
		outcome string
		status  string
		code    string
	}{
		{errors.New("PRIVATE_PROVIDER_ERROR"), "failed", "failed", "MODEL_FAILED"},
		{context.Canceled, "cancelled", "cancelled", "CANCELLED"},
		{context.DeadlineExceeded, "cancelled", "cancelled", "DEADLINE_EXCEEDED"},
	} {
		var events []trace.Event
		a := Agent{
			MaxSteps: 2,
			Events:   func(event trace.Event) { events = append(events, event) },
			Model: traceModel(func(context.Context, []llm.Message, []llm.Tool) (llm.Response, error) {
				return llm.Response{}, tc.err
			}),
		}
		_, _, err := a.RunWithState(context.Background(), "goal")
		if !errors.Is(err, tc.err) || len(events) != 4 {
			t.Fatalf("err=%v events=%+v", err, events)
		}
		assertTracePairs(t, events)
		if events[2].Outcome != tc.outcome || events[2].ErrorCode != tc.code || events[3].Outcome != tc.status {
			t.Fatal(events)
		}
	}
}

func decodeTrace(t *testing.T, buf *bytes.Buffer) []trace.Event {
	t.Helper()
	var events []trace.Event
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		var event trace.Event
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatal(err)
		}
		events = append(events, event)
	}
	return events
}

func assertTracePairs(t *testing.T, events []trace.Event) {
	t.Helper()
	starts := map[string]trace.Event{}
	for _, event := range events {
		if event.RunID == "" || event.Timestamp.IsZero() {
			t.Fatal(event)
		}
		switch {
		case strings.HasSuffix(event.Event, "_started"):
			if _, exists := starts[event.OperationID]; exists || event.OperationID == "" {
				t.Fatal(event)
			}
			starts[event.OperationID] = event
		case strings.HasSuffix(event.Event, "_finished"):
			start, ok := starts[event.OperationID]
			if !ok || start.RunID != event.RunID || start.Event != strings.TrimSuffix(event.Event, "_finished")+"_started" ||
				event.DurationMS == nil || *event.DurationMS < 0 || start.DurationMS != nil {
				t.Fatalf("invalid start/finish: %+v %+v", start, event)
			}
			delete(starts, event.OperationID)
		}
	}
	if len(starts) != 0 {
		t.Fatal("unmatched start", starts)
	}
}
