package tool

import (
	"context"
	"testing"
)

func TestDelegateTaskArguments(t *testing.T) {
	calls := 0
	entry := DelegateTask(func(_ context.Context, task string) (string, error) {
		calls++
		if task != "review evidence" {
			t.Fatalf("task=%q", task)
		}
		return "result", nil
	})
	for _, raw := range []string{
		`{}`, `{"task":""}`, `{"task":" "}`, `{"task":1}`,
		`{"task":"review evidence","task":"review evidence"}`,
		`{"task":"review evidence","budget":100}`, `{"task":"review evidence"} {}`,
	} {
		if _, err := entry.Execute(context.Background(), raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	if calls != 0 || entry.ReplaySafe || entry.ExecuteWithKey != nil {
		t.Fatal("invalid delegate registration")
	}
	if got, err := entry.Execute(context.Background(), `{"task":"review evidence"}`); err != nil || got != "result" || calls != 1 {
		t.Fatalf("got=%q err=%v calls=%d", got, err, calls)
	}
}
