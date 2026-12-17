package session

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tiny-agent/internal/llm"
)

func TestStoreRoundTripAndIsolation(t *testing.T) {
	store := Store{Dir: filepath.Join(t.TempDir(), "sessions")}
	first, err := store.Load("demo")
	if err != nil || first.ID != "demo" || len(first.History) != 0 {
		t.Fatalf("new session: %+v %v", first, err)
	}
	first.History = []llm.Message{
		{Role: "user", Content: "Investigate"},
		{Role: "assistant", ToolCalls: []llm.Call{{ID: "a", Type: "function", Function: llm.Function{Name: "read_metric", Arguments: "{}"}}}},
		{Role: "tool", ToolCallID: "a", Content: "120"},
		{Role: "assistant", Content: "120 failed requests"},
	}
	if err := store.Save(*first); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load("demo")
	if err != nil || !reflect.DeepEqual(got, first) {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	other, err := store.Load("other")
	if err != nil || len(other.History) != 0 {
		t.Fatalf("isolated session: %+v %v", other, err)
	}
	info, err := os.Stat(filepath.Join(store.Dir, "demo.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Fatalf("session file is not private: %v", info.Mode())
	}
	first.History = append(first.History, llm.Message{Role: "user", Content: "Again?"}, llm.Message{Role: "assistant", Content: "120"})
	if err := store.Save(*first); err != nil {
		t.Fatal(err)
	}
	got, err = store.Load("demo")
	if err != nil || !reflect.DeepEqual(got, first) {
		t.Fatalf("replacement: %+v %v", got, err)
	}
}

func TestStoreRejectsInvalidSession(t *testing.T) {
	store := Store{Dir: t.TempDir()}
	for _, id := range []string{"", "../escape", "a/b", "UPPER", ".", "a b"} {
		if _, err := store.Load(id); err == nil {
			t.Errorf("accepted invalid ID %q", id)
		}
		if err := store.Save(Session{ID: id}); err == nil {
			t.Errorf("saved invalid ID %q", id)
		}
	}
	for _, data := range []string{
		"{",
		`{"history":[{"role":"user","content":"A"},{"role":"assistant","content":"B"}]}`,
		`{"id":"other","history":[{"role":"user","content":"A"},{"role":"assistant","content":"B"}]}`,
		`{"id":"demo","history":[]}`,
		`{"id":"demo","history":[{"role":"user","content":"unfinished"}]}`,
		`{"id":"demo","history":[{"role":"user","content":"A"},{"role":"assistant","tool_calls":[{"id":"a","type":"function"}]},{"role":"assistant","content":"B"}]}`,
		`{"id":"demo","history":[{"role":"system","content":"untrusted"},{"role":"user","content":"A"},{"role":"assistant","content":"B"}]}`,
	} {
		if err := os.WriteFile(filepath.Join(store.Dir, "demo.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Load("demo"); err == nil {
			t.Errorf("accepted invalid snapshot %s", data)
		}
	}
}
