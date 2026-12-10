package main

import (
	"context"
	"errors"
	"sync"

	"tiny-agent/internal/permission"
)

type pendingApproval struct {
	id     uint64
	answer chan permission.Scope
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

// ask preserves the single-invocation interface for existing callers/tests.
func (b *approvalBroker) ask(ctx context.Context, request permission.ApprovalRequest) (bool, error) {
	scope, err := b.askScoped(ctx, request)
	return scope == permission.Once, err
}

func (b *approvalBroker) askScoped(ctx context.Context, request permission.ApprovalRequest) (permission.Scope, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return "", nil
	}
	if b.pending != nil {
		b.mu.Unlock()
		return "", errors.New("another approval is pending")
	}
	b.nextID++
	p := &pendingApproval{id: b.nextID, answer: make(chan permission.Scope, 1)}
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
		return "", ctx.Err()
	case approved := <-p.answer:
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return approved, nil
	}
}

func (b *approvalBroker) respond(id uint64, approved bool) error {
	var scope permission.Scope
	if approved {
		scope = permission.Once
	}
	return b.respondScoped(id, scope)
}

func (b *approvalBroker) respondScoped(id uint64, scope permission.Scope) error {
	if scope != "" && !scope.Valid() {
		return errors.New("invalid approval scope")
	}
	if b == nil {
		return errors.New("approval mode is not enabled")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.pending == nil || b.pending.id != id {
		return errors.New("no matching pending approval")
	}
	b.pending.answer <- scope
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
		b.pending.answer <- ""
		b.pending = nil
	}
}
