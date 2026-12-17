package checkpoint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"tiny-agent/internal/agent"
)

// Store writes one private JSON snapshot per run. It does not resume runs
// and does not imply durability against power loss or external side effects.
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
