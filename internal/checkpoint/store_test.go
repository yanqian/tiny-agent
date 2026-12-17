package checkpoint

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tiny-agent/internal/agent"
	"tiny-agent/internal/llm"
)

func TestStoreReplacesSnapshot(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "checkpoints")}
	state := agent.RunState{
		ID:      rand.Text(),
		Status:  agent.StatusRunning,
		Phase:   agent.PhaseReady,
		History: []llm.Message{{Role: "system", Content: "system"}, {Role: "user", Content: "test"}},
	}
	if err := s.Save(state); err != nil {
		t.Fatal(err)
	}
	state.Phase = agent.PhaseModelCalling
	state.ModelKind = "main"
	state.CurrentTask = agent.TaskState{ID: 1, ModelCalls: 1, MaxModelCalls: 2, Step: 1, Status: agent.StatusRunning}
	if err := s.Save(state); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir, state.ID+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got agent.RunState
	if err := json.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(state, got) {
		t.Fatalf("got=%+v err=%v", got, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0077 != 0 {
		t.Fatalf("checkpoint is not private: %v", info.Mode())
	}
	files, err := os.ReadDir(s.Dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("files=%v err=%v", files, err)
	}
}

func TestStoreRejectsInvalidIDAndUnwritablePath(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	for _, id := range []string{"", "../escape", "a/b"} {
		if err := s.Save(agent.RunState{ID: id}); err == nil {
			t.Fatalf("accepted invalid ID %q", id)
		}
	}
	s.Dir = filepath.Join(s.Dir, "not-a-directory")
	if err := os.WriteFile(s.Dir, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(agent.RunState{ID: rand.Text()}); err == nil {
		t.Fatal("saved into a non-directory")
	}
}
