package memory

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStoreRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.json")
	store, err := Load(path)
	if err != nil || len(store.Records()) != 0 {
		t.Fatalf("load empty store: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("load created a file: %v", err)
	}
	first, err := store.Add("Prefer Go.", UserRequested)
	if err != nil || first.ID == "" || first.CreatedAt.IsZero() {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	second, err := store.Add("Use concise reports.", AgentInferred)
	if err != nil || first.ID == second.ID {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	copy := store.Records()
	copy[0].Content = "mutated"
	reloaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []Memory{first, second}
	if !reflect.DeepEqual(store.Records(), want) || !reflect.DeepEqual(reloaded.Records(), want) {
		t.Fatalf("memory mismatch: %+v", reloaded.Records())
	}
}

func TestStoreRejectsInvalidData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.json")
	for _, raw := range []string{"null", "{", "[{}]"} {
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Fatalf("accepted %q", raw)
		}
		data, err := os.ReadFile(path)
		if err != nil || string(data) != raw {
			t.Fatalf("invalid data changed: %q %v", data, err)
		}
	}
}

func TestFailedAddDoesNotChangeMemory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.json")
	store, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add(" ", UserRequested); err == nil {
		t.Fatal("accepted blank memory")
	}
	if _, err := store.Add("content", "unknown"); err == nil {
		t.Fatal("accepted invalid origin")
	}
	// A directory at the destination makes the atomic replacement fail.
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add("Prefer Go.", UserRequested); err == nil {
		t.Fatal("expected file replacement error")
	}
	if len(store.Records()) != 0 {
		t.Fatal("failed write changed in-memory records")
	}
}

// A 7A file lacks updated_at. The original ID and timestamp survive update.
func TestUpdateDeleteLegacyStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.json")
	legacy := `[{"id":"A","content":"old preference","origin":"user_requested","created_at":"2026-12-19T13:41:32Z"},{"id":"B","content":"other preference","origin":"agent_inferred","created_at":"2026-12-19T13:48:51Z"}]`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	before := store.Records()
	if !before[0].UpdatedAt.IsZero() {
		t.Fatal("legacy record unexpectedly has updated_at")
	}
	updated, err := store.Update("A", "new preference", UserRequested)
	if err != nil || updated.ID != before[0].ID || updated.Content != "new preference" ||
		!updated.CreatedAt.Equal(before[0].CreatedAt) || updated.UpdatedAt.IsZero() ||
		updated.Origin != UserRequested {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
	want := []Memory{updated, before[1]}
	reloaded, err := Load(path)
	if err != nil || !reflect.DeepEqual(reloaded.Records(), want) || !reflect.DeepEqual(store.Records(), want) {
		t.Fatalf("updated state not persisted: %v", err)
	}
	if err := store.Delete("B"); err != nil {
		t.Fatal(err)
	}
	reloaded, err = Load(path)
	if err != nil || !reflect.DeepEqual(reloaded.Records(), want[:1]) {
		t.Fatalf("deleting B changed A: %v", err)
	}
	if err := store.Delete("A"); err != nil {
		t.Fatal(err)
	}
	reloaded, err = Load(path)
	if err != nil || len(reloaded.Records()) != 0 {
		t.Fatalf("empty store cannot be reloaded: %v", err)
	}
}

func TestRejectedAndFailedMutationsPreserveRecords(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "memory.json")
	store, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Add("old", UserRequested)
	if err != nil {
		t.Fatal(err)
	}
	before := store.Records()
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update("missing", "new", AgentInferred); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unexpected unknown update result: %v", err)
	}
	if err := store.Delete("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unexpected unknown deletion result: %v", err)
	}
	if _, err := store.Update(record.ID, " ", UserRequested); err == nil {
		t.Fatal("accepted empty update")
	}
	// Direct the shared persistence path at a directory so rename fails.
	blocked := filepath.Join(dir, "blocked")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	store.path = blocked
	if _, err := store.Update(record.ID, "new", AgentInferred); err == nil {
		t.Fatal("expected update write failure")
	}
	if err := store.Delete(record.ID); err == nil {
		t.Fatal("expected delete write failure")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(original) || !reflect.DeepEqual(store.Records(), before) {
		t.Fatalf("rejected mutation changed store: %v", err)
	}
}
