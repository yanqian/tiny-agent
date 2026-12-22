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

func TestLoadSkillPermissionAndValidation(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "review")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: review\ndescription: Review code.\n---\nPROCEDURE-MARKER"), 0600); err != nil {
		t.Fatal(err)
	}
	catalog, err := skill.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	entry := LoadSkill(catalog)
	if !entry.ReplaySafe || entry.ExecuteWithKey != nil {
		t.Fatal("skill lookup should be an ordinary read-only call")
	}
	call := llm.Call{Function: llm.Function{Name: "load_skill", Arguments: `{"name":"review"}`}}
	denied, err := NewRestrictedRuntime([]Entry{entry}, permission.NewPolicy())
	if err != nil {
		t.Fatal(err)
	}
	defer denied.Close()
	result, err := denied.ExecuteWithFormat(context.Background(), call, StructuredResult)
	if err != nil || !strings.Contains(result, "PERMISSION_DENIED") || strings.Contains(result, "PROCEDURE-MARKER") {
		t.Fatalf("denial result=%q err=%v", result, err)
	}

	allowed, err := NewRestrictedRuntime([]Entry{entry}, permission.NewPolicy("load_skill"))
	if err != nil {
		t.Fatal(err)
	}
	defer allowed.Close()
	for _, tc := range []struct {
		args string
		code string
	}{
		{`{"name":"missing"}`, "SKILL_NOT_FOUND"},
		{`{"name":"../review/SKILL.md"}`, "SKILL_NOT_FOUND"},
		{`{"name":"review","name":"review"}`, "INVALID_ARGUMENTS"},
		{`{"name":""}`, "INVALID_ARGUMENTS"},
		{`{"path":"review"}`, "INVALID_ARGUMENTS"},
	} {
		invalid := call
		invalid.Function.Arguments = tc.args
		result, err := allowed.ExecuteWithFormat(context.Background(), invalid, StructuredResult)
		if err != nil || !strings.Contains(result, tc.code) || strings.Contains(result, "PROCEDURE-MARKER") {
			t.Fatalf("args=%s result=%q err=%v", tc.args, result, err)
		}
	}
	result, err = allowed.ExecuteWithFormat(context.Background(), call, StructuredResult)
	if err != nil || !strings.Contains(result, "PROCEDURE-MARKER") {
		t.Fatalf("result=%q err=%v", result, err)
	}
	op, err := entry.Resolve(call.Function.Arguments)
	if err != nil || op != (permission.Operation{Tool: "load_skill", Action: "read", Resource: "skill/review"}) {
		t.Fatalf("operation=%+v err=%v", op, err)
	}
}
