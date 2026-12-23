// Package trace writes optional execution metadata, not conversation history.
package trace

import (
	"encoding/json"
	"io"
	"sync"
	"time"

	"tiny-agent/internal/llm"
)

// Event records an observed execution boundary. OperationID pairs starts and
// finishes even when the same logical tool call is retried after a crash.
type Event struct {
	Event             string     `json:"event"`
	Timestamp         time.Time  `json:"timestamp"`
	RunID             string     `json:"run_id"`
	ParentRunID       string     `json:"parent_run_id,omitempty"`
	ParentToolCallID  string     `json:"parent_tool_call_id,omitempty"`
	ParentOperationID string     `json:"parent_operation_id,omitempty"`
	TaskID            int        `json:"task_id,omitempty"`
	Step              int        `json:"step,omitempty"`
	TaskModelCalls    int        `json:"task_model_calls"`
	TaskMaxModelCalls int        `json:"task_max_model_calls"`
	OperationID       string     `json:"operation_id,omitempty"`
	ModelKind         string     `json:"model_kind,omitempty"`
	Model             string     `json:"model,omitempty"`
	Tool              string     `json:"tool,omitempty"`
	ToolCallID        string     `json:"tool_call_id,omitempty"`
	Outcome           string     `json:"outcome,omitempty"`
	ErrorCode         string     `json:"error_code,omitempty"`
	DurationMS        *int64     `json:"duration_ms,omitempty"`
	Usage             *llm.Usage `json:"usage,omitempty"`
	Resumed           bool       `json:"resumed,omitempty"`
}

// Writer serializes events from parent and concurrent child runs. A write
// failure stops further writes, but does not change the agent's execution.
type Writer struct {
	mu  sync.Mutex
	enc *json.Encoder
	err error
}

func NewWriter(w io.Writer) *Writer {
	return &Writer{enc: json.NewEncoder(w)}
}

func (w *Writer) Write(event Event) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err == nil {
		w.err = w.enc.Encode(event)
	}
}

func (w *Writer) Err() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.err
}
