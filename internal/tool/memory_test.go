package tool

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/memory"
	"tiny-agent/internal/permission"
)

func TestSaveMemoryPermissionAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.json")
	store, err := memory.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	entry := SaveMemory(store)
	if entry.ReplaySafe || entry.ExecuteWithKey != nil {
		t.Fatal("unkeyed memory write must not be replay safe")
	}
	call := llm.Call{Function: llm.Function{Name: "save_memory", Arguments: `{"content":"Prefer Go.","origin":"user_requested"}`}}
	denied, err := NewRestrictedRuntime([]Entry{entry}, permission.NewPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer denied.Close()
	result, err := denied.ExecuteWithFormat(context.Background(), call, StructuredResult)
	if err != nil || !strings.Contains(result, "PERMISSION_DENIED") {
		t.Fatalf("result=%q err=%v", result, err)
	}
	if len(store.Records()) != 0 {
		t.Fatal("denied write changed memory")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("denied write created a file: %v", err)
	}

	allowed, err := NewRestrictedRuntime([]Entry{entry}, permission.NewPolicy("save_memory"))
	if err != nil {
		t.Fatal(err)
	}
	defer allowed.Close()
	for _, raw := range []string{
		`{"content":" ","origin":"user_requested"}`,
		`{"content":"Prefer Go.","origin":"unknown"}`,
		`{"content":"x","content":"y","origin":"user_requested"}`,
		`{"content":"x","origin":"user_requested","id":""}`,
		`{"content":"x","origin":"user_requested","unknown":"injected"}`,
		`{"content":"x","origin":"user_requested"} {}`,
	} {
		invalid := call
		invalid.Function.Arguments = raw
		result, err := allowed.ExecuteWithFormat(context.Background(), invalid, StructuredResult)
		if err != nil || !strings.Contains(result, "INVALID_ARGUMENTS") || len(store.Records()) != 0 {
			t.Fatalf("raw=%q result=%q err=%v", raw, result, err)
		}
	}
	result, err = allowed.ExecuteWithFormat(context.Background(), call, StructuredResult)
	records := store.Records()
	if err != nil || len(records) != 1 || !strings.Contains(result, records[0].ID) ||
		records[0].Content != "Prefer Go." || records[0].Origin != memory.UserRequested {
		t.Fatalf("result=%q records=%+v err=%v", result, records, err)
	}
}

func TestMemoryUpdateDeletePermissionAndIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.json")
	store, err := memory.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	a, err := store.Add("old", memory.UserRequested)
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.Add("other", memory.AgentInferred)
	if err != nil {
		t.Fatal(err)
	}
	entries := []Entry{SaveMemory(store), DeleteMemory(store)}
	if entries[1].ReplaySafe || entries[1].ExecuteWithKey != nil {
		t.Fatal("delete must not be replay safe")
	}
	update := llm.Call{Function: llm.Function{Name: "save_memory", Arguments: fmt.Sprintf(`{"id":%q,"content":"new","origin":"user_requested"}`, a.ID)}}
	remove := llm.Call{Function: llm.Function{Name: "delete_memory", Arguments: fmt.Sprintf(`{"id":%q}`, b.ID)}}
	ctx := context.Background()
	denied, err := NewRestrictedRuntime(entries, permission.NewPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer denied.Close()
	before := store.Records()
	for _, call := range []llm.Call{update, remove} {
		result, err := denied.ExecuteWithFormat(ctx, call, StructuredResult)
		if err != nil || !strings.Contains(result, "PERMISSION_DENIED") || !reflect.DeepEqual(store.Records(), before) {
			t.Fatalf("denial result=%q err=%v", result, err)
		}
	}
	allowed, err := NewRestrictedRuntime(entries, permission.NewPolicy("save_memory", "delete_memory"))
	if err != nil {
		t.Fatal(err)
	}
	defer allowed.Close()
	for _, call := range []llm.Call{
		{Function: llm.Function{Name: "save_memory", Arguments: `{"id":"missing","content":"new","origin":"user_requested"}`}},
		{Function: llm.Function{Name: "delete_memory", Arguments: `{"id":"missing"}`}},
	} {
		result, err := allowed.ExecuteWithFormat(ctx, call, StructuredResult)
		if err != nil || !strings.Contains(result, "MEMORY_NOT_FOUND") || !reflect.DeepEqual(store.Records(), before) {
			t.Fatalf("unknown ID result=%q err=%v", result, err)
		}
	}
	result, err := allowed.ExecuteWithFormat(ctx, update, StructuredResult)
	updated := store.Records()
	if err != nil || result != "Updated memory "+a.ID || len(updated) != 2 ||
		updated[0].ID != a.ID || updated[0].Content != "new" || !reflect.DeepEqual(updated[1], b) {
		t.Fatalf("update result=%q records=%+v err=%v", result, updated, err)
	}
	result, err = allowed.ExecuteWithFormat(ctx, remove, StructuredResult)
	if err != nil || result != "Deleted memory "+b.ID || !reflect.DeepEqual(store.Records(), updated[:1]) {
		t.Fatalf("delete result=%q records=%+v err=%v", result, store.Records(), err)
	}
	beforeRepeat, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Repeat the identical update after deletion, as in the 7C live trial.
	result, err = denied.ExecuteWithFormat(ctx, update, StructuredResult)
	if err != nil || !strings.Contains(result, "PERMISSION_DENIED") {
		t.Fatalf("unchanged update bypassed permission: result=%q err=%v", result, err)
	}
	result, err = allowed.ExecuteWithFormat(ctx, update, StructuredResult)
	if err != nil || result != "Unchanged memory "+a.ID || !reflect.DeepEqual(store.Records(), updated[:1]) {
		t.Fatalf("unchanged result=%q records=%+v err=%v", result, store.Records(), err)
	}
	afterRepeat, err := os.ReadFile(path)
	if err != nil || string(afterRepeat) != string(beforeRepeat) {
		t.Fatalf("unchanged update modified the file: %v", err)
	}
}
