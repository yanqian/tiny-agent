package agent

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/session"
)

// ValidateRecovery checks only the execution boundaries supported by the recovery mechanism.
// A checkpoint is trusted local data, not an authorization or proof of effects.
func (s RunState) ValidateRecovery() error {
	_, err := s.pendingTools()
	return err
}

func (s RunState) pendingTools() ([]llm.Call, error) {
	task := s.CurrentTask
	if s.ID == "" || task.ID <= 0 || task.Step <= 0 || task.ModelCalls <= 0 ||
		task.MaxModelCalls < task.ModelCalls || task.Status != s.Status {
		return nil, errors.New("invalid checkpoint task state")
	}
	switch s.Status {
	case StatusRunning, StatusFailed, StatusCancelled:
	default:
		return nil, fmt.Errorf("cannot resume run with status %q", s.Status)
	}
	switch s.Phase {
	case PhaseModelReturned:
		if s.ModelKind != "main" || s.ToolCallID != "" || s.IdempotencyKey != "" {
			return nil, errors.New("not a main model return checkpoint")
		}
	case PhaseToolExecuting:
		if s.ModelKind != "" || s.ToolCallID == "" || (s.IdempotencyKey != "" && strings.TrimSpace(s.IdempotencyKey) == "") {
			return nil, errors.New("invalid tool execution checkpoint")
		}
	default:
		return nil, fmt.Errorf("unsupported recovery phase %q", s.Phase)
	}
	if s.SessionID != "" {
		if err := (session.Session{ID: s.SessionID}).Validate(); err != nil {
			return nil, err
		}
	}

	// The last assistant batch may have a prefix of completed observations.
	// Everything before it must already satisfy the ordinary history protocol.
	i := len(s.History) - 1
	for i >= 0 && s.History[i].Role == "tool" {
		i--
	}
	if i < 2 {
		return nil, errors.New("missing pending assistant tool batch")
	}
	groups, err := contextmanager.Groups(s.History[:i])
	if err != nil {
		return nil, err
	}
	reply := s.History[i]
	if reply.Role != "assistant" || reply.ToolCallID != "" || len(reply.ToolCalls) == 0 {
		return nil, errors.New("missing pending assistant tool batch")
	}
	seen := make(map[string]bool)
	for _, call := range reply.ToolCalls {
		if call.ID == "" || call.Type != "function" || call.Function.Name == "" || seen[call.ID] {
			return nil, errors.New("invalid pending tool batch")
		}
		seen[call.ID] = true
	}
	results := s.History[i+1:]
	if len(results) >= len(reply.ToolCalls) {
		return nil, errors.New("no pending tool calls")
	}
	for j, result := range results {
		if len(result.ToolCalls) != 0 || result.ToolCallID != reply.ToolCalls[j].ID {
			return nil, errors.New("invalid tool observation prefix")
		}
	}
	pending := reply.ToolCalls[len(results):]
	if s.Phase == PhaseModelReturned && len(results) != 0 {
		return nil, errors.New("model_returned cannot contain observations for the pending batch")
	}
	if s.Phase == PhaseToolExecuting && s.ToolCallID != pending[0].ID {
		return nil, errors.New("in-flight tool does not match the first pending call")
	}

	through, summary := s.Compaction.Through, s.Compaction.Summary
	valid := (through == 0 || through == 2) && summary == ""
	if through > 2 && through <= i && strings.TrimSpace(summary) != "" {
		valid = through == i
		for _, group := range groups {
			valid = valid || through == group.Start || through == group.End
		}
	}
	if !valid {
		return nil, errors.New("invalid checkpoint compaction state")
	}
	return pending, nil
}

// Resume continues the original task, using current tool registration and
// permissions. The caller must stop the original process and check that an
// associated session has no persisted file before invoking Resume.
func (a Agent) Resume(ctx context.Context, state RunState, extraSteps int) (string, RunState, error) {
	pending, err := state.pendingTools()
	if err != nil {
		return "", state, err
	}
	if extraSteps < 0 || extraSteps > math.MaxInt-state.CurrentTask.MaxModelCalls {
		return "", state, errors.New("invalid extra model call budget")
	}
	if state.CurrentTask.ModelCalls >= state.CurrentTask.MaxModelCalls+extraSteps {
		return "", state, ErrBudget
	}
	if a.Checkpoint == nil || a.Model == nil {
		return "", state, errors.New("resume requires a model and checkpoint writer")
	}
	if a.Steering != nil || a.FollowUp != nil {
		return "", state, errors.New("interactive recovery is not supported")
	}
	if (a.Session == nil && state.SessionID != "") ||
		(a.Session != nil && (state.SessionID == "" || a.Session.ID != state.SessionID || len(a.Session.History) != 0)) {
		return "", state, errors.New("resume requires no session or a matching fresh session")
	}
	// Preflight the entire remaining batch before executing any pending call.
	for i, call := range pending {
		safe := false
		for _, entry := range a.Tools {
			if entry.Definition.Function.Name != call.Function.Name {
				continue
			}
			keyed := entry.ExecuteWithKey != nil
			if i == 0 && state.Phase == PhaseToolExecuting {
				// A previously dispatched mutation needs proof that this
				// invocation used the keyed path. Never invent a new key.
				if state.IdempotencyKey != "" {
					safe = keyed
				} else {
					safe = entry.ReplaySafe && !keyed
				}
			} else {
				// Remaining calls have not been dispatched in this batch.
				safe = entry.ReplaySafe || keyed
			}
			break
		}
		if !safe {
			return "", state, fmt.Errorf("tool %q is not replay safe for this invocation", call.Function.Name)
		}
	}

	// Restore counters, not prior grants. Runtime creates a fresh grant store.
	a.Grants = nil
	state.History = cloneHistory(state.History)
	state.CurrentTask.MaxModelCalls += extraSteps
	state.Status = StatusRunning
	state.CurrentTask.Status = StatusRunning
	a.log(fmt.Sprintf("resume: run=%q task=%d model_calls=%d max_model_calls=%d pending_tools=%d",
		state.ID, state.CurrentTask.ID, state.CurrentTask.ModelCalls, state.CurrentTask.MaxModelCalls, len(pending)))
	answer, err := a.run(ctx, "", &state, pending)
	return a.finishRun(answer, state, err)
}
