package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
)

// Session contains completed conversation history, not execution state.
// The system prompt is supplied by the current run, never loaded from disk.
type Session struct {
	ID      string        `json:"id"`
	History []llm.Message `json:"history"`
}

var validID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func (s Session) Validate() error {
	if !validID.MatchString(s.ID) {
		return fmt.Errorf("invalid session ID %q: use 1-64 lowercase letters, digits, hyphens or underscores, starting with a letter or digit", s.ID)
	}
	if len(s.History) == 0 {
		return nil
	}
	// Reuse the existing tool-batch protocol validator with a system prefix.
	history := append([]llm.Message{{Role: "system"}}, s.History...)
	if _, err := contextmanager.Groups(history); err != nil {
		return err
	}
	last := s.History[len(s.History)-1]
	if last.Role != "assistant" || len(last.ToolCalls) != 0 || strings.TrimSpace(last.Content) == "" {
		return errors.New("session history must end with a completed assistant reply")
	}
	return nil
}

// Store is a local JSON store for sequential, single-writer use.
// Concurrent runs using the same ID are not supported.
type Store struct {
	Dir string
}

func (s Store) Load(id string) (*Session, error) {
	current := &Session{ID: id}
	if err := current.Validate(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(s.Dir, id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return current, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read session: %w", err)
	}
	current = &Session{}
	if err := json.Unmarshal(data, current); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}
	if current.ID != id || len(current.History) == 0 {
		return nil, errors.New("invalid saved session ID or empty history")
	}
	if err := current.Validate(); err != nil {
		return nil, fmt.Errorf("validate session: %w", err)
	}
	return current, nil
}

func (s Store) Save(current Session) error {
	if err := current.Validate(); err != nil {
		return err
	}
	if len(current.History) == 0 {
		return errors.New("cannot save an empty session")
	}
	data, err := json.MarshalIndent(current, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	// Write privately to a temporary file, then replace the old snapshot.
	// This avoids leaving a partially written JSON file on ordinary failure.
	file, err := os.CreateTemp(s.Dir, ".session-*")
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
	return os.Rename(file.Name(), filepath.Join(s.Dir, current.ID+".json"))
}
