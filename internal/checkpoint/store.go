package checkpoint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"tiny-agent/internal/agent"
)

// Store reads and writes one private JSON snapshot per run.
// It does not imply durability against power loss or external side effects.
type Store struct {
	Dir string
}

var validID = regexp.MustCompile(`^[A-Z2-7]{26,64}$`)

func (s Store) Save(state agent.RunState) error {
	if !validID.MatchString(state.ID) {
		return fmt.Errorf("invalid run ID %q", state.ID)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(s.Dir, ".checkpoint-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(append(data, '\n')); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(s.Dir, state.ID+".json"))
}

// Load reads the latest snapshot and rejects unsupported or inconsistent
// recovery boundaries. It never creates a missing checkpoint.
func (s Store) Load(id string) (agent.RunState, error) {
	var state agent.RunState
	if !validID.MatchString(id) {
		return state, fmt.Errorf("invalid run ID %q", id)
	}
	data, err := os.ReadFile(filepath.Join(s.Dir, id+".json"))
	if err != nil {
		return state, fmt.Errorf("read checkpoint: %w", err)
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return state, fmt.Errorf("decode checkpoint: %w", err)
	}
	if state.ID != id {
		return state, fmt.Errorf("checkpoint run ID mismatch")
	}
	if err := state.ValidateRecovery(); err != nil {
		return state, fmt.Errorf("validate checkpoint: %w", err)
	}
	return state, nil
}
