package tool

import (
	"context"
	"encoding/json"
	"strings"

	"tiny-agent/internal/llm"
)

const DelegateTaskName = "delegate_task"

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
