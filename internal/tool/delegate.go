package tool

import (
	"context"
	"encoding/json"
	"io"
	"strings"

	"tiny-agent/internal/llm"
)

const (
	DelegateTaskName  = "delegate_task"
	DelegateTasksName = "delegate_tasks"
)

// DelegateTask accepts a self-contained task and returns the child result.
// The trusted caller controls the child configuration and budget.
func DelegateTask(run Handler) Entry {
	return Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{
			Name:        DelegateTaskName,
			Description: "Delegate a self-contained investigation or evidence review to a read-only subagent. Include the task and all necessary context; the subagent cannot see your conversation history. Returns the final answer and the original tool arguments and observations as evidence (including any failed calls), not intermediate assistant messages. Use the returned successful evidence to complete the task; do not repeat successful lookups unless necessary to resolve missing or conflicting information. Preserve exact identifiers from the evidence. Use only when independent work is useful.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"task":{"type":"string"}},"required":["task"],"additionalProperties":false}`),
		}},
		// A repeated delegation would spend model calls again, and a
		// pending checkpoint cannot prove how much the previous child used.
		Execute: func(ctx context.Context, raw string) (string, error) {
			task, err := singleArgument(raw, "task")
			if err != nil {
				return "", err
			}
			if strings.TrimSpace(task) == "" {
				return "", &Failure{Code: "INVALID_ARGUMENTS", Message: "task must not be blank"}
			}
			return run(ctx, task)
		},
	}
}

// DelegateTasks accepts independent, self-contained tasks. The trusted
// handler owns concurrency and budget; the model only chooses task text.
func DelegateTasks(run func(context.Context, []string) (string, error)) Entry {
	return Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{
			Name:        DelegateTasksName,
			Description: "Delegate two to four independent tasks to read-only subagents concurrently. Each task must include all necessary context; subagents cannot see your conversation history or one another's results. Use delegate_task instead for one task or when work depends on earlier results. Returns one result or error per task in input order, with actual model calls and original tool evidence for successful tasks. Use sufficient returned evidence without repeating successful lookups; preserve exact identifiers.",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"tasks":{"type":"array","items":{"type":"string"},"minItems":2,"maxItems":4}},"required":["tasks"],"additionalProperties":false}`),
		}},
		// As with single delegation, an interrupted batch is not replay-safe.
		Execute: func(ctx context.Context, raw string) (string, error) {
			tasks, err := delegationTasks(raw)
			if err != nil {
				return "", err
			}
			return run(ctx, tasks)
		},
	}
}

// Require exactly one tasks field and reject duplicate keys, extra fields,
// malformed JSON and blank tasks before starting any child.
func delegationTasks(raw string) ([]string, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	invalid := &Failure{Code: "INVALID_ARGUMENTS", Message: "expected exactly one tasks array with two to four nonblank strings"}
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil, invalid
	}
	key, err := d.Token()
	if err != nil || key != "tasks" {
		return nil, invalid
	}
	var tasks []string
	if err := d.Decode(&tasks); err != nil || len(tasks) < 2 || len(tasks) > 4 || d.More() {
		return nil, invalid
	}
	for _, task := range tasks {
		if strings.TrimSpace(task) == "" {
			return nil, invalid
		}
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') {
		return nil, invalid
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return nil, invalid
	}
	return tasks, nil
}
