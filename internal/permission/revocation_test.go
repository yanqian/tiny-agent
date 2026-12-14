package permission

import (
	"sync"
	"testing"
)

func TestRevocationInvalidatesApprovalEpoch(t *testing.T) {
	var store GrantStore
	key := GrantKey{Operation: Operation{Tool: "update", Action: "write", Resource: "demo"}, Arguments: "{}"}
	for _, scope := range []Scope{Once, Task, Run} {
		allowed, epoch := store.Check(key)
		if allowed {
			t.Fatal("unexpected grant")
		}
		store.RevokeAll()
		if store.AuthorizeAt(key, scope, epoch) || store.Allows(key) {
			t.Fatal("stale approval authorized")
		}
		_, epoch = store.Check(key)
		if !store.AuthorizeAt(key, scope, epoch) {
			t.Fatal("fresh approval denied")
		}
		store.RevokeAll()
	}
}

func TestRevocationConcurrentCommit(t *testing.T) {
	for i := 0; i < 100; i++ {
		var store GrantStore
		key := GrantKey{Operation: Operation{Tool: "update", Action: "write", Resource: "demo"}, Arguments: "{}"}
		_, epoch := store.Check(key)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			store.AuthorizeAt(key, Run, epoch)
		}()
		go func() {
			defer wg.Done()
			store.RevokeAll()
		}()
		wg.Wait()
		if store.Allows(key) {
			t.Fatal("old approval recreated a revoked grant")
		}
	}
}
