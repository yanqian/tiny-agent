package tool

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

func TestTicketDemoIdempotency(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tickets.json")
	call := llm.Call{Function: llm.Function{Name: "create_ticket", Arguments: `{"title":"Checkout incident"}`}}
	r, err := NewRuntime([]Entry{TicketDemo(path)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Execute(ctx, call); err == nil {
		t.Fatal("accepted a keyed tool without a key")
	}
	first, err := r.ExecuteWithKey(ctx, call, StructuredResult, "key-1")
	if err != nil {
		t.Fatal(err)
	}
	r.Close()

	// A new runtime/entry sees the independent persisted ticket, not memory.
	r, err = NewRuntime([]Entry{TicketDemo(path)})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	replayed, err := r.ExecuteWithKey(ctx, call, StructuredResult, "key-1")
	if err != nil || replayed != first {
		t.Fatalf("first=%q replay=%q err=%v", first, replayed, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var tickets map[string]ticket
	if err := json.Unmarshal(data, &tickets); err != nil || len(tickets) != 1 {
		t.Fatalf("tickets=%v err=%v", tickets, err)
	}
	changed := call
	changed.Function.Arguments = `{"title":"Different incident"}`
	if _, err := r.ExecuteWithKey(ctx, changed, StructuredResult, "key-1"); err == nil {
		t.Fatal("accepted a different payload for the same key")
	}
	dataAfterConflict, err := os.ReadFile(path)
	if err != nil || string(dataAfterConflict) != string(data) {
		t.Fatalf("ticket state changed after conflict: %v", err)
	}
	second, err := r.ExecuteWithKey(ctx, call, StructuredResult, "key-2")
	if err != nil || second == first {
		t.Fatalf("distinct key did not create a distinct ticket: %q %v", second, err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &tickets); err != nil || len(tickets) != 2 {
		t.Fatalf("expected two distinct operations: %v %v", tickets, err)
	}
}

func TestKeyedRuntimeRechecksPermission(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tickets.json")
	entry := TicketDemo(path)
	r, err := NewRestrictedRuntime([]Entry{entry}, permission.NewPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	call := llm.Call{Function: llm.Function{Name: "create_ticket", Arguments: `{"title":"Checkout incident"}`}}
	result, err := r.ExecuteWithKey(context.Background(), call, StructuredResult, "key-1")
	if err != nil || !strings.Contains(result, "PERMISSION_DENIED") {
		t.Fatalf("result=%q err=%v", result, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("permission denial created a file: %v", err)
	}
}

func TestRuntimeRejectsKeyForOrdinaryTool(t *testing.T) {
	r, err := NewRuntime(Demo())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	call := llm.Call{Function: llm.Function{Name: "read_metric", Arguments: `{"name":"checkout_errors"}`}}
	if _, err := r.ExecuteWithKey(context.Background(), call, StructuredResult, "key-1"); err == nil {
		t.Fatal("accepted a key for an ordinary handler")
	}
}
