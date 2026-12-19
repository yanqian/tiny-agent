package memory

import (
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
