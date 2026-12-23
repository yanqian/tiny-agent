package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
	"tiny-agent/internal/trace"
)

// The invocation link travels through the existing tool context. Children
// receive correlation IDs, never the parent's mutable state or history.
type traceLinkKey struct{}

type traceLink struct {
	runID       string
	toolCallID  string
	operationID string
}

func (a Agent) emitTrace(state *RunState, event trace.Event) {
	if a.Events == nil {
		return
	}
	event.Timestamp = time.Now().UTC()
	event.RunID = state.ID
	event.ParentRunID = a.parentTrace.runID
	event.ParentToolCallID = a.parentTrace.toolCallID
	event.ParentOperationID = a.parentTrace.operationID
	event.TaskID = state.CurrentTask.ID
	event.Step = state.CurrentTask.Step
	event.TaskModelCalls = state.CurrentTask.ModelCalls
	event.TaskMaxModelCalls = state.CurrentTask.MaxModelCalls
	a.Events(event)
}

func (a Agent) beginTrace(state *RunState, event trace.Event) (string, time.Time) {
	if a.Events == nil {
		return "", time.Time{}
	}
	event.OperationID = rand.Text()
	start := time.Now()
	a.emitTrace(state, event)
	return event.OperationID, start
}

func (a Agent) finishTrace(state *RunState, event trace.Event, id string, start time.Time) {
	if a.Events == nil {
		return
	}
	duration := time.Since(start).Milliseconds()
	event.DurationMS = &duration
	event.OperationID = id
	a.emitTrace(state, event)
}

func (a Agent) runWithTrace(ctx context.Context, input string, state RunState, pending []llm.Call, resumed bool) (string, RunState, error) {
	id, start := a.beginTrace(&state, trace.Event{Event: "run_started", Resumed: resumed})
	answer, err := a.run(ctx, input, &state, pending)
	answer, state, err = a.finishRun(answer, state, err)
	a.finishTrace(&state, trace.Event{
		Event:     "run_finished",
		Resumed:   resumed,
		Outcome:   string(state.Status),
		ErrorCode: executionErrorCode(err, "RUN_FAILED"),
	}, id, start)
	return answer, state, err
}

func (a Agent) generate(ctx context.Context, state *RunState, kind string, messages []llm.Message, definitions []llm.Tool) (llm.Response, error) {
	id, start := a.beginTrace(state, trace.Event{Event: "model_started", ModelKind: kind})
	response, err := a.Model.Generate(ctx, messages, definitions)
	event := trace.Event{
		Event:     "model_finished",
		ModelKind: kind,
		Model:     response.Model,
		Usage:     response.Usage,
		Outcome:   "success",
	}
	if err != nil {
		event.ErrorCode = executionErrorCode(err, "MODEL_FAILED")
		event.Outcome = failureOutcome(event.ErrorCode)
	}
	a.finishTrace(state, event, id, start)
	return response, err
}

func (a Agent) dispatch(ctx context.Context, runtime *tool.Runtime, state *RunState, call llm.Call, key string) (string, error) {
	event := trace.Event{Event: "tool_started", Tool: call.Function.Name, ToolCallID: call.ID}
	id, start := a.beginTrace(state, event)
	if a.Events != nil {
		ctx = context.WithValue(ctx, traceLinkKey{}, traceLink{runID: state.ID, toolCallID: call.ID, operationID: id})
	}
	result, err := runtime.ExecuteResult(ctx, call, a.ResultFormat, key)
	event.Event = "tool_finished"
	event.Outcome = "success"
	event.ErrorCode = result.FailureCode
	if err != nil {
		event.ErrorCode = executionErrorCode(err, "TOOL_EXECUTION_FAILED")
	}
	if event.ErrorCode != "" {
		event.Outcome = failureOutcome(event.ErrorCode)
	}
	a.finishTrace(state, event, id, start)
	return result.Observation, err
}

// Only stable categories, never raw errors (which may contain request data).
func executionErrorCode(err error, fallback string) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrCheckpoint):
		return "CHECKPOINT_FAILED"
	case errors.Is(err, context.Canceled):
		return "CANCELLED"
	case errors.Is(err, context.DeadlineExceeded):
		return "DEADLINE_EXCEEDED"
	case errors.Is(err, ErrBudget):
		return "MODEL_BUDGET_EXHAUSTED"
	case errors.Is(err, contextmanager.ErrBudget):
		return "CONTEXT_BUDGET_EXHAUSTED"
	default:
		return fallback
	}
}

func failureOutcome(code string) string {
	switch code {
	case "CANCELLED", "DEADLINE_EXCEEDED":
		return "cancelled"
	case "PERMISSION_DENIED", "APPROVAL_REQUIRED", "APPROVAL_REJECTED", "APPROVAL_INVALIDATED":
		return "denied"
	default:
		return "failed"
	}
}
