package agent

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/memory"
	"tiny-agent/internal/session"
	"tiny-agent/internal/tool"
)

func TestMemoryAcrossSessionsAndContextIsolation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "memory.json")
	store, err := memory.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	current := &session.Session{ID: "first"}
	calls := 0
	a := Agent{
		Session:  current,
		Memory:   store,
		Tools:    []tool.Entry{tool.SaveMemory(store)},
		MaxSteps: 2,
		Checkpoint: func(state RunState) error {
			if state.History[0].Content != baselinePrompt {
				t.Fatal("memory block leaked into checkpoint")
			}
			return nil
		},
		Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			calls++
			if calls == 1 {
				if strings.Contains(h[0].Content, "CEDAR-27") {
					t.Fatal("unexpected initial memory")
				}
				return request("save", "save_memory", `{"content":"Review code: CEDAR-27","origin":"user_requested"}`), nil
			}
			if !strings.Contains(h[0].Content, "CEDAR-27") || h[len(h)-1].ToolCallID != "save" {
				t.Fatal("next call did not see successful save")
			}
			return llm.Message{Role: "assistant", Content: "Remembered."}, nil
		}),
	}
	_, state, err := a.RunWithState(context.Background(), "Remember my review code CEDAR-27.")
	if err != nil || calls != 2 || state.History[0].Content != baselinePrompt || len(current.History) != 4 {
		t.Fatalf("calls=%d state=%+v err=%v", calls, state, err)
	}
	for _, message := range current.History {
		if strings.Contains(message.Content, memoryPrompt) {
			t.Fatal("memory block leaked into session")
		}
	}
	reloaded, err := memory.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		b := Agent{
			Session:  &session.Session{ID: "fresh"},
			MaxSteps: 1,
			Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
				if len(h) != 2 || strings.Contains(h[0].Content, "CEDAR-27") != enabled {
					t.Fatalf("enabled=%v history=%+v", enabled, h)
				}
				return llm.Message{Role: "assistant", Content: "Done."}, nil
			}),
		}
		if enabled {
			b.Memory = reloaded
		}
		if _, err := b.Run(context.Background(), "What is my review code?"); err != nil {
			t.Fatal(err)
		}
	}
}

type memoryEstimator struct{}

func (memoryEstimator) Estimate(messages []llm.Message, tools []llm.Tool) (int, error) {
	count := len(messages) + len(tools)
	if strings.Contains(messages[0].Content, "CEDAR-27") {
		count++
	}
	return count, nil
}

func TestMemoryIncludedInContextBudget(t *testing.T) {
	store, err := memory.Load(filepath.Join(t.TempDir(), "memory.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Add("CEDAR-27", memory.UserRequested); err != nil {
		t.Fatal(err)
	}
	for _, compact := range []bool{false, true} {
		a := Agent{
			Memory:   store,
			MaxSteps: 2,
			Context:  &contextmanager.Manager{InputBudget: 2, Estimator: memoryEstimator{}},
			Compact:  compact,
			Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
				t.Fatal("model called despite memory exceeding budget")
				return llm.Message{}, nil
			}),
		}
		if _, err := a.Run(context.Background(), "goal"); !errors.Is(err, contextmanager.ErrBudget) {
			t.Fatalf("compact=%v err=%v", compact, err)
		}
	}
}

func TestResumeRejectsPendingMemoryWrite(t *testing.T) {
	store, err := memory.Load(filepath.Join(t.TempDir(), "memory.json"))
	if err != nil {
		t.Fatal(err)
	}
	a := Agent{
		Memory:   store,
		Tools:    []tool.Entry{tool.SaveMemory(store)},
		MaxSteps: 1,
		Checkpoint: func(RunState) error {
			return nil
		},
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			return request("save", "save_memory", `{"content":"CEDAR-27","origin":"user_requested"}`), nil
		}),
	}
	_, state, err := a.RunWithState(context.Background(), "remember")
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
	if _, _, err := a.Resume(context.Background(), state, 1); err == nil ||
		!strings.Contains(err.Error(), "not replay safe") || len(store.Records()) != 0 {
		t.Fatalf("unsafe resume result: %v", err)
	}
}
