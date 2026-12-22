package skill

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCreateSkillSnapshotAndNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	original, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := Skill{Name: "metric-review", Description: "Review metric evidence.", Instructions: "Distinguish requests and users.\nReport unknowns."}
	if err := Create(dir, s); err != nil {
		t.Fatal(err)
	}
	if len(original.Metadata()) != 0 {
		t.Fatal("creation changed the original catalog")
	}
	path := filepath.Join(dir, s.Name, "SKILL.md")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reloaded.Lookup(s.Name); !ok || !reflect.DeepEqual(got, s) {
		t.Fatalf("skill=%+v ok=%v", got, ok)
	}
	changed := s
	changed.Instructions = "Different procedure."
	if err := Create(dir, changed); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected duplicate error, got %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatalf("duplicate changed file: %v", err)
	}
	if err := os.Mkdir(filepath.Join(dir, "reserved"), 0700); err != nil {
		t.Fatal(err)
	}
	changed.Name = "reserved"
	if err := Create(dir, changed); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected existing empty directory to be rejected: %v", err)
	}
}

func TestCreateSkillRejectsInvalidInput(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "skills")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, s := range []Skill{
		{Name: "../escape", Description: "Review.", Instructions: "Do work."},
		{Name: filepath.Join(parent, "escape"), Description: "Review.", Instructions: "Do work."},
		{Name: "review", Description: "Review.\n---\nInjected", Instructions: "Do work."},
		{Name: "review", Description: " ", Instructions: "Do work."},
		{Name: "review", Description: "Review.", Instructions: " "},
	} {
		if err := Create(dir, s); err == nil {
			t.Fatalf("accepted invalid skill: %+v", s)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid create modified directory: %+v %v", entries, err)
	}
	if _, err := os.Stat(filepath.Join(parent, "escape")); !os.IsNotExist(err) {
		t.Fatalf("invalid name escaped directory: %v", err)
	}
}
