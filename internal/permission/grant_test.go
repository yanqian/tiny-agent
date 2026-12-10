package permission

import (
	"sync"
	"testing"
)

func TestGrantLifetimeAndExactKey(t *testing.T) {
	var store GrantStore
	key := GrantKey{Operation: Operation{Tool: "update_incident", Action: "update", Resource: "incident/demo-42"}, Arguments: "resolved"}
	other := key
	other.Arguments = "open"
	if store.Allows(key) || !store.Authorize(key, Once) || store.Allows(key) {
		t.Fatal("once must not create a reusable grant")
	}
	if !store.Authorize(key, Task) || !store.Allows(key) || store.Allows(other) {
		t.Fatal("incorrect task scope or argument matching")
	}
	store.EndTask()
	if store.Allows(key) {
		t.Fatal("task grant survived task boundary")
	}
	if !store.Authorize(key, Run) || !store.Authorize(key, Task) {
		t.Fatal("grant not recorded")
	}
	store.EndTask()
	if !store.Allows(key) || store.Allows(other) {
		t.Fatal("run grant not retained exactly")
	}
	store.Close()
	if store.Allows(key) || store.Authorize(key, Run) || store.Authorize(key, Once) {
		t.Fatal("closed store accepted authorization")
	}
}

func TestGrantConcurrentClose(t *testing.T) {
	var store GrantStore
	key := GrantKey{Operation: Operation{Tool: "update", Action: "write", Resource: "demo"}, Arguments: "{}"}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			store.Authorize(key, Run)
			store.Allows(key)
		}()
	}
	store.Close()
	wg.Wait()
	if store.Allows(key) || store.Authorize(key, Run) {
		t.Fatal("grant survived close")
	}
}
