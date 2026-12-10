package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"tiny-agent/internal/agent"
	"tiny-agent/internal/permission"
)

func TestRevocationAndSteeringInvalidatePending(t *testing.T) {
	for _, mode := range []string{"steer", "revoke"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			ids := make(chan uint64, 1)
			q := &agent.SteeringQueue{}
			store := &permission.GrantStore{}
			key := permission.GrantKey{Operation: permission.Operation{Tool: "update", Action: "write", Resource: "demo"}, Arguments: "{}"}
			if !store.Authorize(key, permission.Run) {
				t.Fatal("grant not created")
			}
			b := &approvalBroker{
				steering: q,
				grants:   store,
				notify:   func(id uint64, _ permission.ApprovalRequest) { ids <- id },
			}
			done := make(chan error, 1)
			go func() {
				_, err := b.askScoped(ctx, permission.ApprovalRequest{})
				done <- err
			}()
			var id uint64
			select {
			case id = <-ids:
			case <-ctx.Done():
				t.Fatal("no approval")
			}
			if mode == "steer" {
				ok, err := b.steer(q, "change intent")
				if err != nil || !ok || !store.Allows(key) {
					t.Fatalf("invalidated=%v err=%v", ok, err)
				}
			} else {
				count, ok, err := b.revokeAll()
				if count != 1 || !ok || err != nil || store.Allows(key) {
					t.Fatalf("count=%d invalidated=%v err=%v", count, ok, err)
				}
			}
			if err := b.respondScoped(id, permission.Run); err == nil {
				t.Fatal("invalidated ID accepted")
			}
			select {
			case err := <-done:
				if !errors.Is(err, permission.ErrApprovalInvalidated) {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal("approval did not wake")
			}
			if mode == "steer" {
				if _, err := b.askScoped(ctx, permission.ApprovalRequest{}); !errors.Is(err, permission.ErrApprovalInvalidated) {
					t.Fatal("approval opened for queued steering", err)
				}
			}
		})
	}
}
