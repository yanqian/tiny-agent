package agent

import (
	"errors"
	"strings"
	"sync"
)

var ErrFollowUpClosed = errors.New("follow-up queue closed")

// FollowUpQueue holds tasks for the current run, in submission order.
// Only the outer loop consumes it. A nil queue disables follow-ups.
type FollowUpQueue struct {
	mu      sync.Mutex
	pending []string
	closed  bool
}

func (q *FollowUpQueue) Submit(message string) error {
	if strings.TrimSpace(message) == "" {
		return errors.New("empty follow-up message")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return ErrFollowUpClosed
	}
	q.pending = append(q.pending, message)
	return nil
}

func (q *FollowUpQueue) close() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closed = true
}

// nextTask makes task completion and run exit one admission decision.
// Steering takes priority over follow-ups. The lock order is always
// steering, then follow-up; producers lock only their own queue.
func (a Agent) nextTask() ([]string, string) {
	if a.FollowUp == nil {
		return a.Steering.finish(), ""
	}
	if a.Steering != nil {
		a.Steering.mu.Lock()
		defer a.Steering.mu.Unlock()
	}
	a.FollowUp.mu.Lock()
	defer a.FollowUp.mu.Unlock()

	if a.Steering != nil && len(a.Steering.pending) > 0 {
		pending := a.Steering.pending
		a.Steering.pending = nil
		return pending, ""
	}
	if len(a.FollowUp.pending) > 0 {
		next := a.FollowUp.pending[0]
		a.FollowUp.pending[0] = ""
		a.FollowUp.pending = a.FollowUp.pending[1:]
		return nil, next
	}
	if a.Steering != nil {
		a.Steering.closed = true
	}
	a.FollowUp.closed = true
	return nil, ""
}
