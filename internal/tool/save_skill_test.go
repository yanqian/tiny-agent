package tool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/skill"
)

func TestSaveSkillPermissionValidationAndDuplicate(t *testing.T) {
	dir := t.TempDir()
	entry := SaveSkill(dir)
	if entry.ReplaySafe || entry.ExecuteWithKey != nil {
		t.Fatal("skill write must not be replay safe")
	}
	call := llm.Call{Function: llm.Function{Name: "save_skill", Arguments: `{"name":"review","description":"Review evidence.","instructions":"PROCEDURE-MARKER"}`}}
	ctx := context.Background()
	denied, err := NewRestrictedRuntime([]Entry{entry}, permission.NewPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer denied.Close()
	result, err := denied.ExecuteWithFormat(ctx, call, StructuredResult)
	if err != nil || !strings.Contains(result, "PERMISSION_DENIED") {
		t.Fatalf("denial result=%q err=%v", result, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "review")); !os.IsNotExist(err) {
		t.Fatalf("denied call created a directory: %v", err)
	}
	allowed, err := NewRestrictedRuntime([]Entry{entry}, permission.NewPolicy("save_skill"))
	if err != nil {
		t.Fatal(err)
	}
	defer allowed.Close()
	for _, raw := range []string{
		`{"name":"../review","description":"Review.","instructions":"Steps"}`,
		`{"name":"review","description":"Review.\n---","instructions":"Steps"}`,
		`{"name":"review","description":"Review."}`,
		`{"name":"review","name":"other","description":"Review.","instructions":"Steps"}`,
		`{"name":"review","description":"Review.","instructions":"Steps","path":"elsewhere"}`,
		`{"name":"review","description":"Review.","instructions":"Steps"} {}`,
	} {
		invalid := call
		invalid.Function.Arguments = raw
		result, err := allowed.ExecuteWithFormat(ctx, invalid, StructuredResult)
		if err != nil || !strings.Contains(result, "INVALID_ARGUMENTS") {
			t.Fatalf("raw=%s result=%q err=%v", raw, result, err)
		}
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("invalid calls modified directory: %+v %v", entries, err)
	}
	op, err := entry.Resolve(call.Function.Arguments)
	if err != nil || op != (permission.Operation{Tool: "save_skill", Action: "create", Resource: "skill/review"}) {
		t.Fatalf("operation=%+v err=%v", op, err)
	}
	result, err = allowed.ExecuteWithFormat(ctx, call, StructuredResult)
	if err != nil || !strings.Contains(result, "Saved skill review") {
		t.Fatalf("result=%q err=%v", result, err)
	}
	catalog, err := skill.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if saved, ok := catalog.Lookup("review"); !ok || saved.Instructions != "PROCEDURE-MARKER" {
		t.Fatalf("saved=%+v ok=%v", saved, ok)
	}
	result, err = allowed.ExecuteWithFormat(ctx, call, StructuredResult)
	if err != nil || !strings.Contains(result, "SKILL_ALREADY_EXISTS") {
		t.Fatalf("duplicate result=%q err=%v", result, err)
	}
}
