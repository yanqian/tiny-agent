package agent

import "fmt"

// Phase records the last attempted boundary. In-flight phases never prove
// that an external operation actually started or committed.
func (a Agent) checkpointPhase(state *RunState, phase ExecutionPhase, modelKind, toolCallID string) error {
	state.Phase = phase
	state.ModelKind = modelKind
	state.ToolCallID = toolCallID
	if phase != PhaseToolExecuting {
		state.IdempotencyKey = ""
	}
	return a.saveCheckpoint(state)
}

func (a Agent) saveCheckpoint(state *RunState) error {
	if a.Checkpoint == nil {
		return nil
	}
	snapshot := *state
	snapshot.History = cloneHistory(state.History)
	if err := a.Checkpoint(snapshot); err != nil {
		return fmt.Errorf("%w at %s: %w", ErrCheckpoint, state.Phase, err)
	}
	return nil
}
