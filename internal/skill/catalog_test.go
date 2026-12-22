package skill

import (
	"os"
	"path/filepath"
	"testing"
)

func writeSkill(t *testing.T, root, dir, content string) string {
	t.Helper()
	path := filepath.Join(root, dir, "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCatalogMetadataAndSnapshot(t *testing.T) {
	root := t.TempDir()
	path := writeSkill(t, root, "incident-investigation", "---\nname: incident-investigation\ndescription: Investigate incidents.\n---\nPRIVATE-PROCEDURE")
	writeSkill(t, root, "code-review", "---\r\nname: code-review\r\ndescription: Review code.\r\n---\r\nReview correctness.")
	catalog, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	metadata := catalog.Metadata()
	if len(metadata) != 2 || metadata[0].Name != "code-review" ||
		metadata[1] != (Metadata{Name: "incident-investigation", Description: "Investigate incidents."}) {
		t.Fatalf("metadata=%+v", metadata)
	}
	metadata[1].Description = "changed"
	if catalog.Metadata()[1].Description != "Investigate incidents." {
		t.Fatal("metadata exposed mutable catalog")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	s, ok := catalog.Lookup("incident-investigation")
	if !ok || s.Instructions != "PRIVATE-PROCEDURE" {
		t.Fatalf("skill=%+v ok=%v", s, ok)
	}
	for _, name := range []string{"missing", "../incident-investigation", path, "code-review/SKILL.md"} {
		if _, ok := catalog.Lookup(name); ok {
			t.Fatalf("unregistered name resolved: %s", name)
		}
	}
}

func TestCatalogRejectsMalformedSkills(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
	}{
		{"missing frontmatter", "just instructions"},
		{"missing description", "---\nname: sample\n---\nInstructions"},
		{"missing body", "---\nname: sample\ndescription: Example\n---\n"},
		{"missing close", "---\nname: sample\ndescription: Example"},
		{"duplicate key", "---\nname: sample\nname: sample\ndescription: Example\n---\nInstructions"},
		{"unknown key", "---\nname: sample\ndescription: Example\nextra: value\n---\nInstructions"},
		{"name mismatch", "---\nname: different\ndescription: Example\n---\nInstructions"},
		{"invalid name", "---\nname: ../sample\ndescription: Example\n---\nInstructions"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeSkill(t, root, "sample", tc.content)
			if _, err := Load(root); err == nil {
				t.Fatal("expected malformed skill to fail")
			}
		})
	}
}

func TestCatalogRejectsSymlinkFile(t *testing.T) {
	root := t.TempDir()
	target := writeSkill(t, t.TempDir(), "sample", "---\nname: sample\ndescription: Example\n---\nInstructions")
	dir := filepath.Join(root, "sample")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "SKILL.md")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("expected symlink skill file to fail")
	}
}
