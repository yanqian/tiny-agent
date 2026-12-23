package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
)

type ExecutionPhase string

const (
	PhaseReady         ExecutionPhase = "ready"
	PhaseModelCalling  ExecutionPhase = "model_calling"
	PhaseModelReturned ExecutionPhase = "model_returned"
	PhaseToolExecuting ExecutionPhase = "tool_executing"
	PhaseToolReturned  ExecutionPhase = "tool_returned"
)

type ExecutionStatus string

const (
	StatusRunning   ExecutionStatus = "running"
	StatusCompleted ExecutionStatus = "completed"
	StatusFailed    ExecutionStatus = "failed"
	StatusCancelled ExecutionStatus = "cancelled"
)

// RunState is an in-memory snapshot of one execution. History includes the
// current system prompt, previous session history and this run's messages.
type RunState struct {
	ID             string
	SessionID      string
	Status         ExecutionStatus
	Phase          ExecutionPhase
	ModelKind      string // "main" or "compaction" at model boundaries
	ToolCallID     string // current call in the latest assistant tool batch
	IdempotencyKey string // only at an in-flight keyed tool boundary
	History        []llm.Message
	Compaction     contextmanager.CompactionState
	CurrentTask    TaskState
}

// TaskState tracks the most recently started task. IDs are sequential within
// a run. A zero ID means no task started (for example, invalid configuration).
type TaskState struct {
	ID            int
	Status        ExecutionStatus
	MaxModelCalls int
	ModelCalls    int // includes delegated model calls when enabled
	Step          int
}

func newRunState(sessionID string) RunState {
	return RunState{ID: rand.Text(), SessionID: sessionID, Status: StatusRunning, Phase: PhaseReady}
}

func (s *RunState) startTask(maxCalls int) {
	s.CurrentTask = TaskState{
		ID:            s.CurrentTask.ID + 1,
		Status:        StatusRunning,
		MaxModelCalls: maxCalls,
	}
}

func (s *RunState) finish(err error) {
	switch {
	case err == nil:
		s.Status = StatusCompleted
	case errors.Is(err, ErrCheckpoint):
		s.Status = StatusFailed
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		s.Status = StatusCancelled
	default:
		s.Status = StatusFailed
	}
	if s.CurrentTask.Status == StatusRunning {
		s.CurrentTask.Status = s.Status
	}
}

// Copy the nested tool-call slice as well as the message slice so returned
// run state and committed conversation history do not share mutable storage.
func cloneHistory(history []llm.Message) []llm.Message {
	cloned := slices.Clone(history)
	for i := range cloned {
		cloned[i].ToolCalls = slices.Clone(cloned[i].ToolCalls)
	}
	return cloned
}
