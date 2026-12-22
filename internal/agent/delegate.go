package agent

import (
	"context"
	"errors"
	"fmt"

	"tiny-agent/internal/tool"
)

// Bound a single synchronous child even when the parent has a large budget.
const maxChildSteps = 4

func (a Agent) delegateTask(ctx context.Context, state *RunState, input string) (string, error) {
	task := &state.CurrentTask
	// Reserve one call to let the parent consume the tool observation.
	budget := min(maxChildSteps, task.MaxModelCalls-task.ModelCalls-1)
	if budget <= 0 {
		return "", &tool.Failure{Code: "DELEGATE_BUDGET", Message: "no model call budget available for delegation"}
	}
	var entries []tool.Entry
	for _, entry := range a.Tools {
		name := entry.Definition.Function.Name
		// Do not register new capabilities or share write handlers. Only
		// trusted read-only demo entries already available to the parent.
		if (name == "read_incident" || name == "read_metric") && entry.ReplaySafe && entry.ExecuteWithKey == nil {
			entries = append(entries, entry)
		}
	}
	child := Agent{
		Model:          a.Model,
		Tools:          entries,
		MaxSteps:       budget,
		ResultFormat:   a.ResultFormat,
		RecoveryPolicy: a.RecoveryPolicy,
		DebugTools:     a.DebugTools,
		TraceUsage:     a.TraceUsage,
		Estimator:      a.Estimator,
		Context:        a.Context,
		Compact:        a.Compact,
		Permission:     a.Permission,
		// No session, memory, skills, checkpoint, grants, approver or
		// interaction queues. ASK without a child approver fails closed.
		Trace: func(message string) { a.log("subagent: " + message) },
	}
	a.log(fmt.Sprintf("delegate: start parent_model_calls=%d child_max_model_calls=%d", task.ModelCalls, budget))
	answer, childState, err := child.RunWithState(ctx, input)
	// Charge all calls including failed attempts and compaction before
	// the parent appends/checkpoints the observation.
	task.ModelCalls += childState.CurrentTask.ModelCalls
	a.log(fmt.Sprintf("delegate: finish run=%q status=%s child_model_calls=%d parent_model_calls=%d remaining=%d",
		childState.ID, childState.Status, childState.CurrentTask.ModelCalls, task.ModelCalls, task.MaxModelCalls-task.ModelCalls))
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		if errors.Is(err, ErrBudget) {
			return "", &tool.Failure{Code: "DELEGATE_BUDGET", Message: "subagent model call budget exhausted"}
		}
		return "", &tool.Failure{Code: "DELEGATE_FAILED", Message: "subagent execution failed"}
	}
	return answer, nil
}
