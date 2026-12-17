package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/session"
	"tiny-agent/internal/tool"
)

var ErrBudget = errors.New("model call budget exhausted")

type Agent struct {
	Model          llm.Model
	Tools          []tool.Entry
	MaxSteps       int
	ResultFormat   tool.ResultFormat
	RecoveryPolicy RecoveryPolicy
	// Trace logs execution metadata. DebugTools additionally logs raw tool inputs and outputs.
	// Enable DebugTools only with non-sensitive data.
	DebugTools bool
	Trace      func(string)
	// TraceUsage reports provider usage without logging message content.
	TraceUsage bool
	Estimator  *llm.TokenizerEstimator
	Context    *contextmanager.Manager
	Compact    bool
	Steering   *SteeringQueue
	FollowUp   *FollowUpQueue
	// Permission is supplied by the trusted caller, never by the model.
	// Nil retains the historical registered-tool demo policy.
	Permission *permission.Policy
	// Approve handles ASK at dispatch; it is not a model interaction.
	Approve permission.Approver
	// ApproveScoped optionally allows exact-argument task/run grants.
	ApproveScoped permission.ScopedApprover
	// Grants optionally shares the run-owned store with trusted revocation controls.
	Grants *permission.GrantStore
	// OnTaskComplete observes committed answers synchronously, outside queue locks.
	// The callback must return promptly; it is not a cancellable operation.
	OnTaskComplete func(answer string)
	// Session is optional and updated only after a successful run.
	Session *session.Session
}

func (a Agent) Run(ctx context.Context, input string) (string, error) {
	answer, _, err := a.RunWithState(ctx, input)
	return answer, err
}

// RunWithState returns execution state even when the run fails. The snapshot
// is only exposed after execution exits; it is not a checkpoint or live view.
func (a Agent) RunWithState(ctx context.Context, input string) (string, RunState, error) {
	var sessionID string
	if a.Session != nil {
		sessionID = a.Session.ID
	}
	state := newRunState(sessionID)
	answer, err := a.run(ctx, input, &state)
	state.finish(err)
	return answer, state, err
}

func (a Agent) run(ctx context.Context, input string, state *RunState) (string, error) {
	defer a.Steering.close()
	defer a.FollowUp.close()
	if a.MaxSteps <= 0 || a.Model == nil || strings.TrimSpace(input) == "" {
		return "", errors.New("model, positive budget and input required")
	}
	if a.Compact && a.Context == nil {
		return "", errors.New("compaction requires a context budget")
	}
	prompt, err := a.RecoveryPolicy.systemPrompt()
	if err != nil {
		return "", err
	}
	var runtime *tool.Runtime
	if a.Permission == nil {
		runtime, err = tool.NewRuntime(a.Tools)
	} else if a.Grants != nil {
		runtime, err = tool.NewRuntimeWithGrantStore(a.Tools, a.Permission, a.ApproveScoped, a.Grants)
	} else if a.ApproveScoped != nil {
		runtime, err = tool.NewRuntimeWithGrants(a.Tools, a.Permission, a.ApproveScoped)
	} else {
		runtime, err = tool.NewRuntimeWithApproval(a.Tools, a.Permission, a.Approve)
	}
	if err != nil {
		return "", err
	}
	defer runtime.Close()
	definitions := runtime.Definitions()
	state.History = []llm.Message{{Role: "system", Content: prompt}}
	if a.Session != nil {
		if err := a.Session.Validate(); err != nil {
			return "", err
		}
		state.History = append(state.History, cloneHistory(a.Session.History)...)
	}
	state.History = append(state.History, llm.Message{Role: "user", Content: input})
	appendSteering := func(messages []string) {
		for _, message := range messages {
			state.History = append(state.History, llm.Message{Role: "user", Content: message})
			a.log("steering: applied")
		}
	}
tasks:
	for {
		state.startTask(a.MaxSteps)
		task := &state.CurrentTask
		for task.ModelCalls < task.MaxModelCalls {
			task.Step++
			if err := ctx.Err(); err != nil {
				return "", err
			}
			appendSteering(a.Steering.drain())
			messages := state.History
			if a.Context != nil {
				if a.Compact {
					before := state.Compaction.Through
					messages, state.Compaction, err = a.Context.BuildCompact(ctx, state.History, definitions, state.Compaction, func(ctx context.Context, request []llm.Message) (string, error) {
						// Leave one model call for the main loop after compaction.
						if task.ModelCalls+1 >= task.MaxModelCalls {
							return "", ErrBudget
						}
						if err := ctx.Err(); err != nil {
							return "", err
						}
						task.ModelCalls++
						a.log(fmt.Sprintf("step %d: compaction model call=%d", task.Step, task.ModelCalls))
						response, err := a.Model.Generate(ctx, request, nil)
						if err != nil {
							return "", err
						}
						a.log(fmt.Sprintf("step %d: compaction result", task.Step))
						if a.TraceUsage {
							a.logUsage(task.Step, len(request), response)
						}
						if response.Message.Role != "assistant" || len(response.Message.ToolCalls) != 0 {
							return "", errors.New("invalid compaction response")
						}
						return response.Message.Content, ctx.Err()
					})
					if err == nil && state.Compaction.Summary != "" && state.Compaction.Through != before {
						a.log(fmt.Sprintf("step %d: compacted_through=%d", task.Step, state.Compaction.Through))
						if a.DebugTools {
							a.log(fmt.Sprintf("  summary=%q", state.Compaction.Summary))
						}
					}
				} else {
					messages, err = a.Context.Build(state.History, definitions)
				}
				if err != nil {
					return "", fmt.Errorf("build context at step %d: %w", task.Step, err)
				}
				if a.Compact && state.Compaction.Summary != "" {
					a.log(fmt.Sprintf("step %d: context history_messages=%d selected_messages=%d compacted_messages=%d budget=%d",
						task.Step, len(state.History), len(messages), len(state.History)-len(messages)+1, a.Context.InputBudget))
				} else {
					a.log(fmt.Sprintf("step %d: context history_messages=%d selected_messages=%d dropped_messages=%d budget=%d",
						task.Step, len(state.History), len(messages), len(state.History)-len(messages), a.Context.InputBudget))
				}
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			a.log(fmt.Sprintf("step %d: model", task.Step))
			if a.Estimator != nil {
				estimated, err := a.Estimator.Estimate(messages, definitions)
				if err != nil {
					return "", fmt.Errorf("estimate model input: %w", err)
				}
				fields, err := a.Estimator.EstimateFields(messages, definitions)
				if err != nil {
					return "", fmt.Errorf("estimate model input fields: %w", err)
				}
				withoutIDs, err := a.Estimator.EstimateFieldsWithoutIDs(messages, definitions)
				if err != nil {
					return "", fmt.Errorf("estimate model input fields without IDs: %w", err)
				}
				a.log(fmt.Sprintf("step %d: json_estimate=%d field_estimate=%d field_without_ids=%d", task.Step, estimated, fields, withoutIDs))
			}
			if pending := a.Steering.drain(); len(pending) > 0 {
				appendSteering(pending)
				continue
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			task.ModelCalls++
			response, err := a.Model.Generate(ctx, messages, definitions)
			if err != nil {
				return "", err
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if a.TraceUsage {
				a.logUsage(task.Step, len(messages), response)
			}
			reply := response.Message
			if reply.Role != "assistant" {
				return "", errors.New("unexpected model role")
			}
			state.History = append(state.History, reply)
			a.log(fmt.Sprintf("step %d: tool calls=%d", task.Step, len(reply.ToolCalls)))
			if len(reply.ToolCalls) == 0 {
				if strings.TrimSpace(reply.Content) == "" {
					return "", errors.New("empty final response")
				}
				if err := ctx.Err(); err != nil {
					return "", err
				}
				pending, next := a.nextTask()
				if len(pending) > 0 {
					appendSteering(pending)
					continue
				}
				runtime.EndTask()
				task.Status = StatusCompleted
				if a.OnTaskComplete != nil {
					a.OnTaskComplete(reply.Content)
				}
				if next != "" {
					state.History = append(state.History, llm.Message{Role: "user", Content: next})
					a.log("follow-up: starting next task")
					continue tasks
				}
				if a.Session != nil {
					completed := session.Session{ID: a.Session.ID, History: cloneHistory(state.History[1:])}
					if err := completed.Validate(); err != nil {
						return "", err
					}
					a.Session.History = completed.History
				}
				return reply.Content, nil
			}
			// Do not execute tools if we cannot send their results back to the model.
			if task.ModelCalls == task.MaxModelCalls {
				return "", ErrBudget
			}
			seen := make(map[string]bool)
			for _, call := range reply.ToolCalls {
				if call.ID == "" || seen[call.ID] || call.Type != "function" {
					return "", errors.New("invalid tool call")
				}
				seen[call.ID] = true
			}
			for i, call := range reply.ToolCalls {
				if err := ctx.Err(); err != nil {
					return "", err
				}
				if pending := a.Steering.drain(); len(pending) > 0 {
					for _, skipped := range reply.ToolCalls[i:] {
						state.History = append(state.History, llm.Message{
							Role:       "tool",
							ToolCallID: skipped.ID,
							Content:    `{"status":"skipped","reason":"USER_STEERING","message":"Tool was not executed because a new user instruction arrived."}`,
						})
						a.log("tool skipped: " + skipped.Function.Name)
					}
					appendSteering(pending)
					break
				}
				a.log("tool: " + call.Function.Name)
				if a.DebugTools {
					a.log(fmt.Sprintf("  call_id=%q arguments=%q", call.ID, call.Function.Arguments))
				}
				result, err := runtime.ExecuteWithFormat(ctx, call, a.ResultFormat)
				if err != nil {
					return "", err
				}
				if a.DebugTools {
					a.log(fmt.Sprintf("  observation[%s]=%q", call.ID, result))
				}
				state.History = append(state.History, llm.Message{Role: "tool", ToolCallID: call.ID, Content: result})
			}
		}
		return "", ErrBudget
	}
}

func (a Agent) log(s string) {
	if a.Trace != nil {
		a.Trace(s)
	}
}

func (a Agent) logUsage(step, messages int, response llm.Response) {
	if response.Usage == nil {
		a.log(fmt.Sprintf("step %d: usage unavailable model=%q messages=%d", step, response.Model, messages))
		return
	}
	cached := "unknown"
	if response.Usage.CachedTokens != nil {
		cached = fmt.Sprint(*response.Usage.CachedTokens)
	}
	a.log(fmt.Sprintf("step %d: usage model=%q messages=%d input_tokens=%d output_tokens=%d cached_tokens=%s",
		step, response.Model, messages, response.Usage.InputTokens, response.Usage.OutputTokens, cached))
}
