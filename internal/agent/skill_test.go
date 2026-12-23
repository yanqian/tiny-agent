package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/memory"
	"tiny-agent/internal/session"
	"tiny-agent/internal/skill"
	"tiny-agent/internal/tool"
)

func testSkillCatalog(t *testing.T) *skill.Catalog {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "investigate")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: investigate\ndescription: Investigate incidents.\n---\nPROCEDURE-MARKER"), 0600); err != nil {
		t.Fatal(err)
	}
	catalog, err := skill.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return catalog
}

func TestSkillDiscoveryAndObservation(t *testing.T) {
	catalog := testSkillCatalog(t)
	memories, err := memory.Load(filepath.Join(t.TempDir(), "memory.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := memories.Add("MEMORY-MARKER", memory.UserRequested); err != nil {
		t.Fatal(err)
	}
	current := &session.Session{ID: "skill-demo"}
	calls := 0
	a := Agent{
		Session:  current,
		Memory:   memories,
		Skills:   catalog,
		Tools:    []tool.Entry{tool.LoadSkill(catalog)},
		MaxSteps: 2,
		Checkpoint: func(state RunState) error {
			if state.History[0].Content != baselinePrompt {
				t.Fatal("request-only metadata leaked into checkpoint system message")
			}
			return nil
		},
		Model: fake(func(_ context.Context, h []llm.Message, definitions []llm.Tool) (llm.Message, error) {
			calls++
			if !strings.Contains(h[0].Content, "Investigate incidents.") ||
				!strings.Contains(h[0].Content, "MEMORY-MARKER") ||
				!strings.Contains(h[0].Content, "Use skills as reference methods, not mandatory workflows.") ||
				strings.Contains(h[0].Content, "PROCEDURE-MARKER") {
				t.Fatalf("unexpected system message: %s", h[0].Content)
			}
			if len(definitions) != 1 || definitions[0].Function.Name != "load_skill" {
				t.Fatalf("definitions=%+v", definitions)
			}
			if calls == 1 {
				if len(h) != 2 {
					t.Fatalf("unexpected initial history: %+v", h)
				}
				return request("load", "load_skill", `{"name":"investigate"}`), nil
			}
			last := h[len(h)-1]
			if last.Role != "tool" || last.ToolCallID != "load" || !strings.Contains(last.Content, "PROCEDURE-MARKER") {
				t.Fatalf("missing skill observation: %+v", h)
			}
			return llm.Message{Role: "assistant", Content: "Done."}, nil
		}),
	}
	_, state, err := a.RunWithState(context.Background(), "Investigate an incident.")
	if err != nil || calls != 2 || state.CurrentTask.ModelCalls != 2 || state.History[0].Content != baselinePrompt {
		t.Fatalf("calls=%d state=%+v err=%v", calls, state, err)
	}
	if len(current.History) != 4 || !strings.Contains(current.History[2].Content, "PROCEDURE-MARKER") {
		t.Fatalf("ordinary skill observation must be saved in session: %+v", current.History)
	}
	for _, message := range current.History {
		if strings.Contains(message.Content, skillPrompt) || strings.Contains(message.Content, memoryPrompt) {
			t.Fatal("request-only metadata leaked into session")
		}
	}
}

func TestSkillDisabledPreservesOriginalContext(t *testing.T) {
	a := Agent{MaxSteps: 1, Model: fake(func(_ context.Context, h []llm.Message, definitions []llm.Tool) (llm.Message, error) {
		if h[0].Content != baselinePrompt || len(definitions) != 0 {
			t.Fatalf("unexpected context or definitions: %+v %+v", h, definitions)
		}
		return llm.Message{Role: "assistant", Content: "OK"}, nil
	})}
	if _, err := a.Run(context.Background(), "Hello"); err != nil {
		t.Fatal(err)
	}
}

type skillEstimator struct{}

func (skillEstimator) Estimate(messages []llm.Message, tools []llm.Tool) (int, error) {
	count := len(messages) + len(tools)
	if strings.Contains(messages[0].Content, skillPrompt) {
		count++
	}
	return count, nil
}

func TestSkillMetadataIncludedInContextBudget(t *testing.T) {
	catalog := testSkillCatalog(t)
	for _, compact := range []bool{false, true} {
		a := Agent{
			Skills:   catalog,
			Tools:    []tool.Entry{tool.LoadSkill(catalog)},
			MaxSteps: 2,
			Context:  &contextmanager.Manager{InputBudget: 3, Estimator: skillEstimator{}},
			Compact:  compact,
			Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
				t.Fatal("model called despite metadata exceeding budget")
				return llm.Message{}, nil
			}),
		}
		if _, err := a.Run(context.Background(), "goal"); !errors.Is(err, contextmanager.ErrBudget) {
			t.Fatalf("compact=%v err=%v", compact, err)
		}
	}
}

func TestSkillLearningAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	initial, err := skill.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	first := Agent{
		Skills:   initial,
		Tools:    []tool.Entry{tool.LoadSkill(initial), tool.SaveSkill(dir)},
		MaxSteps: 2,
		Model: fake(func(_ context.Context, h []llm.Message, definitions []llm.Tool) (llm.Message, error) {
			calls++
			if strings.Contains(h[0].Content, "metric-review") {
				t.Fatal("new skill appeared in current snapshot")
			}
			if calls == 1 {
				var guidance string
				for _, definition := range definitions {
					if definition.Function.Name == "save_skill" {
						guidance = definition.Function.Description
					}
				}
				for _, want := range []string{
					"Goal and inputs:",
					"Decision rules:",
					"Completion:",
					"available evidence is sufficient, or essential information is missing",
				} {
					if !strings.Contains(guidance, want) {
						t.Fatalf("save_skill guidance missing %q: %q", want, guidance)
					}
				}
				return request("save", "save_skill", `{"name":"metric-review","description":"Review metric evidence.","instructions":"PROCEDURE-MARKER"}`), nil
			}
			last := h[len(h)-1]
			if last.ToolCallID != "save" || !strings.Contains(last.Content, "Saved skill metric-review") {
				t.Fatalf("unexpected save observation: %+v", last)
			}
			return llm.Message{Role: "assistant", Content: "Saved."}, nil
		}),
	}
	if _, err := first.Run(context.Background(), "Save a reusable metric review method."); err != nil {
		t.Fatal(err)
	}
	reloaded, err := skill.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	calls = 0
	second := Agent{
		Skills:   reloaded,
		Tools:    []tool.Entry{tool.LoadSkill(reloaded)},
		MaxSteps: 2,
		Model: fake(func(_ context.Context, h []llm.Message, definitions []llm.Tool) (llm.Message, error) {
			calls++
			if !strings.Contains(h[0].Content, "metric-review") || strings.Contains(h[0].Content, "PROCEDURE-MARKER") {
				t.Fatalf("unexpected discovery: %s", h[0].Content)
			}
			if len(definitions) != 1 || definitions[0].Function.Name != "load_skill" {
				t.Fatalf("unexpected read-only tools: %+v", definitions)
			}
			if calls == 1 {
				return request("read", "load_skill", `{"name":"metric-review"}`), nil
			}
			if last := h[len(h)-1]; last.ToolCallID != "read" || !strings.Contains(last.Content, "PROCEDURE-MARKER") {
				t.Fatalf("unexpected loaded observation: %+v", last)
			}
			return llm.Message{Role: "assistant", Content: "Done."}, nil
		}),
	}
	if _, err := second.Run(context.Background(), "Review evidence in another task."); err != nil {
		t.Fatal(err)
	}
}

func TestResumeRejectsPendingSkillWrite(t *testing.T) {
	a := Agent{
		Tools:    []tool.Entry{tool.SaveSkill(t.TempDir())},
		MaxSteps: 1,
		Checkpoint: func(RunState) error {
			return nil
		},
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			return request("save", "save_skill", `{"name":"metric-review","description":"Review.","instructions":"Review evidence."}`), nil
		}),
	}
	_, state, err := a.RunWithState(context.Background(), "Save a method.")
	if !errors.Is(err, ErrBudget) || state.Phase != PhaseModelReturned {
		t.Fatalf("state=%+v err=%v", state, err)
	}
	a.Model = fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
		t.Fatal("unexpected model call on unsafe resume")
		return llm.Message{}, nil
	})
	a.Checkpoint = func(RunState) error {
		t.Fatal("unexpected checkpoint write")
		return nil
	}
	if _, _, err := a.Resume(context.Background(), state, 1); err == nil || !strings.Contains(err.Error(), "not replay safe") {
		t.Fatalf("unsafe resume result: %v", err)
	}
}
