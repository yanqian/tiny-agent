package agent

import (
	"errors"
	"strings"
	"sync"
)

var ErrSteeringClosed = errors.New("steering queue closed")

// SteeringQueue is a single-run FIFO. Only the agent drains it; producers
// may submit concurrently. A nil queue disables steering.
type SteeringQueue struct {
	mu      sync.Mutex
	pending []string
	closed  bool
}

func (q *SteeringQueue) Submit(message string) error {
	if strings.TrimSpace(message) == "" {
		return errors.New("empty steering message")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrSteeringClosed
	}
	q.pending = append(q.pending, message)
	return nil
}

func (q *SteeringQueue) drain() []string {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	messages := q.pending
	q.pending = nil
	return messages
}

// finish atomically accepts pending input or closes admission for a final
// answer. A producer cannot enqueue between the empty check and closure.
func (q *SteeringQueue) finish() []string {
	if q == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) == 0 {
		q.closed = true
	}
	messages := q.pending
	q.pending = nil
	return messages
}

func (q *SteeringQueue) close() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
}

// HasPending is a read-only check for the approval broker. The agent remains
// the only consumer. It prevents opening an approval for a queued old intent.
func (q *SteeringQueue) HasPending() bool {
	if q == nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pending) != 0
}
