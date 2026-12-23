package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
)

// Bound each child even when the parent has a large budget.
const maxChildSteps = 4

func (a Agent) delegateTask(ctx context.Context, state *RunState, input string) (string, error) {
	task := &state.CurrentTask
	// Reserve one call to let the parent consume the tool observation.
	budget := min(maxChildSteps, task.MaxModelCalls-task.ModelCalls-1)
	if budget <= 0 {
		return "", &tool.Failure{Code: "DELEGATE_BUDGET", Message: "no model call budget available for delegation"}
	}
	a.log(fmt.Sprintf("delegate: start parent_model_calls=%d child_max_model_calls=%d", task.ModelCalls, budget))
	answer, childState, err := a.runChild(ctx, input, budget, func(message string) { a.log("subagent: " + message) })
	// Charge all calls including failed attempts and compaction before
	// the parent appends/checkpoints the observation.
	task.ModelCalls += childState.CurrentTask.ModelCalls
	a.log(fmt.Sprintf("delegate: finish run=%q status=%s child_model_calls=%d parent_model_calls=%d remaining=%d",
		childState.ID, childState.Status, childState.CurrentTask.ModelCalls, task.ModelCalls, task.MaxModelCalls-task.ModelCalls))
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", childFailure(err)
	}
	return delegateObservation(answer, childState.History)
}

// runChild is shared by single and batch delegation. No child accesses the
// parent RunState, and all mutable execution state belongs to the child.
func (a Agent) runChild(ctx context.Context, input string, budget int, trace func(string)) (string, RunState, error) {
	var entries []tool.Entry
	for _, entry := range a.Tools {
		name := entry.Definition.Function.Name
		// Do not register new capabilities or share write handlers. Only
		// trusted read-only demo entries already available to the parent.
		if (name == "read_incident" || name == "read_metric") && entry.ReplaySafe && entry.ExecuteWithKey == nil {
			entries = append(entries, entry)
		}
	}
	link, _ := ctx.Value(traceLinkKey{}).(traceLink)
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
		Trace:       trace,
		Events:      a.Events,
		parentTrace: link,
	}
	return child.RunWithState(ctx, input)
}

func childFailure(err error) *tool.Failure {
	if errors.Is(err, ErrBudget) {
		return &tool.Failure{Code: "DELEGATE_BUDGET", Message: "subagent model call budget exhausted"}
	}
	return &tool.Failure{Code: "DELEGATE_FAILED", Message: "subagent execution failed"}
}

type batchResult struct {
	Task       string          `json:"task"`
	ModelCalls int             `json:"model_calls"`
	Result     json.RawMessage `json:"result,omitempty"`
	Error      *tool.Failure   `json:"error,omitempty"`
}

// The parent waits for the entire batch. Reserve a final parent call and
// partition the rest before starting goroutines; do not share counters.
func (a Agent) delegateTasks(ctx context.Context, state *RunState, inputs []string) (string, error) {
	task := &state.CurrentTask
	budget := min(maxChildSteps, (task.MaxModelCalls-task.ModelCalls-1)/len(inputs))
	if budget <= 0 {
		return "", &tool.Failure{Code: "DELEGATE_BUDGET", Message: "insufficient model call budget for every subagent"}
	}
	a.log(fmt.Sprintf("delegate batch: start children=%d parent_model_calls=%d child_max_model_calls=%d", len(inputs), task.ModelCalls, budget))
	results := make([]batchResult, len(inputs))
	var wg sync.WaitGroup
	var traceMu sync.Mutex
	for i, input := range inputs {
		wg.Add(1)
		go func(i int, input string) {
			defer wg.Done()
			trace := func(message string) {
				traceMu.Lock()
				defer traceMu.Unlock()
				a.log(fmt.Sprintf("subagent[%d]: %s", i+1, message))
			}
			trace("start")
			answer, childState, err := a.runChild(ctx, input, budget, trace)
			result := batchResult{Task: input, ModelCalls: childState.CurrentTask.ModelCalls}
			if err != nil {
				result.Error = childFailure(err)
			} else {
				raw, err := delegateObservation(answer, childState.History)
				if err != nil {
					result.Error = childFailure(err)
				} else {
					result.Result = json.RawMessage(raw)
				}
			}
			results[i] = result
			trace(fmt.Sprintf("finish run=%q status=%s child_model_calls=%d", childState.ID, childState.Status, result.ModelCalls))
		}(i, input)
	}
	wg.Wait()
	// Only the parent settles actual calls, including failed children.
	for _, result := range results {
		task.ModelCalls += result.ModelCalls
	}
	a.log(fmt.Sprintf("delegate batch: finish parent_model_calls=%d remaining=%d", task.ModelCalls, task.MaxModelCalls-task.ModelCalls))
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	data, err := json.Marshal(results)
	return string(data), err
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
