package tool

import (
	"context"
	"os"
	"path/filepath"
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
		`{"content":"x","origin":"user_requested","id":"injected"}`,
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
