package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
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
	return delegateObservation(answer, childState.History)
}

// A delegated answer is a model interpretation. Preserve the original tool
// exchanges separately, without sending the child system/user messages or
// intermediate assistant text back to the parent.
type delegationResult struct {
	Answer   string               `json:"answer"`
	Evidence []delegationEvidence `json:"evidence"`
}

type delegationEvidence struct {
	Tool        string `json:"tool"`
	Arguments   string `json:"arguments"` // original JSON text, even if malformed
	Observation string `json:"observation"`
}

func delegateObservation(answer string, history []llm.Message) (string, error) {
	groups, err := contextmanager.Groups(history)
	if err != nil {
		return "", err
	}
	result := delegationResult{Answer: answer, Evidence: []delegationEvidence{}}
	for _, group := range groups {
		calls := make(map[string]llm.Call)
		for _, call := range history[group.Start].ToolCalls {
			calls[call.ID] = call
		}
		for _, observation := range history[group.Start+1 : group.End] {
			call := calls[observation.ToolCallID]
			result.Evidence = append(result.Evidence, delegationEvidence{
				Tool:        call.Function.Name,
				Arguments:   call.Function.Arguments,
				Observation: observation.Content,
			})
		}
	}
	data, err := json.Marshal(result)
	return string(data), err
}
