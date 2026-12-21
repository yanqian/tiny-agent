package memory

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Origin is the model's stated reason for saving, not proof of user consent.
type Origin string

const (
	UserRequested Origin = "user_requested"
	AgentInferred Origin = "agent_inferred"
)

func (o Origin) Valid() bool {
	return o == UserRequested || o == AgentInferred
}

type Memory struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Origin    Origin    `json:"origin"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at,omitzero"`
}

var ErrNotFound = errors.New("memory not found")

// Store holds a workspace's memories for one sequential writer. The caller
// shares this instance between the agent and the memory handlers.
type Store struct {
	path    string
	records []Memory
}

// Load opens the existing store, or returns an empty store without creating
// a file. Malformed data is rejected rather than silently replaced.
func Load(path string) (*Store, error) {
	s := &Store{path: path, records: []Memory{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read memory: %w", err)
	}
	if err := json.Unmarshal(data, &s.records); err != nil {
		return nil, fmt.Errorf("decode memory: %w", err)
	}
	if s.records == nil {
		return nil, errors.New("memory store must be a JSON array")
	}
	seen := make(map[string]bool)
	for _, record := range s.records {
		if record.ID == "" || seen[record.ID] || strings.TrimSpace(record.Content) == "" ||
			!record.Origin.Valid() || record.CreatedAt.IsZero() {
			return nil, errors.New("invalid saved memory")
		}
		seen[record.ID] = true
	}
	return s, nil
}

func (s *Store) Records() []Memory {
	return slices.Clone(s.records)
}

// Add creates one independent record and makes it visible only after the
// file replacement succeeds. No semantic deduplication or replay guarantee.
func (s *Store) Add(content string, origin Origin) (Memory, error) {
	content = strings.TrimSpace(content)
	if content == "" || !origin.Valid() {
		return Memory{}, errors.New("nonempty content and valid origin required")
	}
	record := Memory{
		ID:        rand.Text(),
		Content:   content,
		Origin:    origin,
		CreatedAt: time.Now().UTC(),
	}
	next := append(slices.Clone(s.records), record)
	if err := s.save(next); err != nil {
		return Memory{}, err
	}
	return record, nil
}

// Update preserves identity and creation time. The bool reports whether a
// record changed; an identical value needs no file replacement.
func (s *Store) Update(id, content string, origin Origin) (Memory, bool, error) {
	content = strings.TrimSpace(content)
	if content == "" || !origin.Valid() {
		return Memory{}, false, errors.New("nonempty content and valid origin required")
	}
	i := s.index(id)
	if i < 0 {
		return Memory{}, false, ErrNotFound
	}
	existing := s.records[i]
	if existing.Content == content && existing.Origin == origin {
		return existing, false, nil
	}
	next := slices.Clone(s.records)
	next[i].Content = content
	next[i].Origin = origin
	next[i].UpdatedAt = time.Now().UTC()
	if err := s.save(next); err != nil {
		return Memory{}, false, err
	}
	return next[i], true, nil
}

// Delete removes only the identified record, not historical messages.
func (s *Store) Delete(id string) error {
	i := s.index(id)
	if i < 0 {
		return ErrNotFound
	}
	next := slices.Delete(slices.Clone(s.records), i, i+1)
	return s.save(next)
}

func (s *Store) index(id string) int {
	return slices.IndexFunc(s.records, func(record Memory) bool {
		return record.ID == id
	})
}

// Publish the new snapshot to the request view only after replacement succeeds.
func (s *Store) save(next []Memory) error {
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".memory-*")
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
	if err := os.Rename(file.Name(), s.path); err != nil {
		return err
	}
	s.records = next
	return nil
}
