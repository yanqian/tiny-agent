package main

import (
	"context"
	"errors"
	"sync"

	"tiny-agent/internal/permission"
)

type pendingApproval struct {
	id     uint64
	answer chan bool
}

// approvalBroker binds one terminal response to one pending invocation.
// IDs are assigned by the host, not the model, and never reused in a run.
type approvalBroker struct {
	mu      sync.Mutex
	nextID  uint64
	pending *pendingApproval
	closed  bool
	notify  func(uint64, permission.ApprovalRequest)
}

func (b *approvalBroker) ask(ctx context.Context, request permission.ApprovalRequest) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return false, nil
	}
	if b.pending != nil {
		b.mu.Unlock()
		return false, errors.New("another approval is pending")
	}
	b.nextID++
	p := &pendingApproval{id: b.nextID, answer: make(chan bool, 1)}
	b.pending = p
	b.mu.Unlock()

	defer func() {
		b.mu.Lock()
		if b.pending == p {
			b.pending = nil
		}
		b.mu.Unlock()
	}()
	b.notify(p.id, request)
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case approved := <-p.answer:
		if err := ctx.Err(); err != nil {
			return false, err
		}
		return approved, nil
	}
}

func (b *approvalBroker) respond(id uint64, approved bool) error {
	if b == nil {
		return errors.New("approval mode is not enabled")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.pending == nil || b.pending.id != id {
		return errors.New("no matching pending approval")
	}
	b.pending.answer <- approved
	b.pending = nil
	return nil
}

// Closing input rejects an unanswered request and prevents future approvals.
func (b *approvalBroker) close() {
	if b == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	if b.pending != nil {
		b.pending.answer <- false
		b.pending = nil
	}
}
