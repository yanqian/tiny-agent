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

func TestDelegateTasksArguments(t *testing.T) {
	calls := 0
	entry := DelegateTasks(func(_ context.Context, tasks []string) (string, error) {
		calls++
		if len(tasks) != 2 || tasks[0] != "first" || tasks[1] != "second" {
			t.Fatalf("tasks=%v", tasks)
		}
		return "results", nil
	})
	for _, raw := range []string{
		`{}`, `{"tasks":null}`, `{"tasks":[]}`, `{"tasks":["only one"]}`,
		`{"tasks":["one","two","three","four","five"]}`,
		`{"tasks":["one",1]}`, `{"tasks":["one",null]}`, `{"tasks":["one"," "]}`,
		`{"tasks":"one"}`, `{"tasks":["one","two"],"budget":10}`,
		`{"tasks":["one","two"],"tasks":["one","two"]}`, `{"tasks":["one","two"]} {}`,
	} {
		if _, err := entry.Execute(context.Background(), raw); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	if calls != 0 || entry.ReplaySafe || entry.ExecuteWithKey != nil {
		t.Fatal("invalid batch registration")
	}
	if got, err := entry.Execute(context.Background(), `{"tasks":["first","second"]}`); err != nil || got != "results" || calls != 1 {
		t.Fatalf("got=%q err=%v calls=%d", got, err, calls)
	}
}
