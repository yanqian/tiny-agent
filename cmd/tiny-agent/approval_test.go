package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"tiny-agent/internal/permission"
)

func TestApprovalBrokerSingleUseAndEOF(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ids := make(chan uint64, 1)
	b := &approvalBroker{notify: func(id uint64, _ permission.ApprovalRequest) { ids <- id }}
	type result struct {
		approved bool
		err      error
	}
	start := func() (<-chan result, uint64) {
		t.Helper()
		done := make(chan result, 1)
		go func() {
			ok, err := b.ask(ctx, permission.ApprovalRequest{})
			done <- result{ok, err}
		}()
		select {
		case id := <-ids:
			return done, id
		case <-ctx.Done():
			t.Fatal("approval request not received")
			return nil, 0
		}
	}
	first, id := start()
	if err := b.respond(id+1, true); err == nil {
		t.Fatal("wrong ID accepted")
	}
	if err := b.respond(id, true); err != nil {
		t.Fatal(err)
	}
	if got := <-first; !got.approved || got.err != nil {
		t.Fatal(got)
	}
	if err := b.respond(id, true); err == nil {
		t.Fatal("duplicate response accepted")
	}
	second, next := start()
	if next == id {
		t.Fatal("approval ID reused")
	}
	if err := b.respond(id, true); err == nil {
		t.Fatal("stale response accepted")
	}
	b.close()
	if got := <-second; got.approved || got.err != nil {
		t.Fatal(got)
	}
	if ok, err := b.ask(ctx, permission.ApprovalRequest{}); ok || err != nil {
		t.Fatalf("closed broker: %v %v", ok, err)
	}
}

func TestApprovalBrokerCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ids := make(chan uint64, 1)
	b := &approvalBroker{notify: func(id uint64, _ permission.ApprovalRequest) { ids <- id }}
	done := make(chan error, 1)
	go func() {
		_, err := b.ask(ctx, permission.ApprovalRequest{})
		done <- err
	}()
	select {
	case <-ids:
	case <-time.After(time.Second):
		t.Fatal("approval request not received")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("approval did not stop on cancellation")
	}
}
