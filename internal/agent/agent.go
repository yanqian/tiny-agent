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
	history := []llm.Message{{Role: "system", Content: prompt}}
	if a.Session != nil {
		if err := a.Session.Validate(); err != nil {
			return "", err
		}
		history = append(history, a.Session.History...)
	}
	history = append(history, llm.Message{Role: "user", Content: input})
	appendSteering := func(messages []string) {
		for _, message := range messages {
			history = append(history, llm.Message{Role: "user", Content: message})
			a.log("steering: applied")
		}
	}
	var compactState contextmanager.CompactionState
tasks:
	for {
		modelCalls := 0
		for step := 1; modelCalls < a.MaxSteps; step++ {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			appendSteering(a.Steering.drain())
			messages := history
			if a.Context != nil {
				if a.Compact {
					before := compactState.Through
					messages, compactState, err = a.Context.BuildCompact(ctx, history, definitions, compactState, func(ctx context.Context, request []llm.Message) (string, error) {
						// Leave one model call for the main loop after compaction.
						if modelCalls+1 >= a.MaxSteps {
							return "", ErrBudget
						}
						if err := ctx.Err(); err != nil {
							return "", err
						}
						modelCalls++
						a.log(fmt.Sprintf("step %d: compaction model call=%d", step, modelCalls))
						response, err := a.Model.Generate(ctx, request, nil)
						if err != nil {
							return "", err
						}
						a.log(fmt.Sprintf("step %d: compaction result", step))
						if a.TraceUsage {
							a.logUsage(step, len(request), response)
						}
						if response.Message.Role != "assistant" || len(response.Message.ToolCalls) != 0 {
							return "", errors.New("invalid compaction response")
						}
						return response.Message.Content, ctx.Err()
					})
					if err == nil && compactState.Summary != "" && compactState.Through != before {
						a.log(fmt.Sprintf("step %d: compacted_through=%d", step, compactState.Through))
						if a.DebugTools {
							a.log(fmt.Sprintf("  summary=%q", compactState.Summary))
						}
					}
				} else {
					messages, err = a.Context.Build(history, definitions)
				}
				if err != nil {
					return "", fmt.Errorf("build context at step %d: %w", step, err)
				}
				if a.Compact && compactState.Summary != "" {
					a.log(fmt.Sprintf("step %d: context history_messages=%d selected_messages=%d compacted_messages=%d budget=%d",
						step, len(history), len(messages), len(history)-len(messages)+1, a.Context.InputBudget))
				} else {
					a.log(fmt.Sprintf("step %d: context history_messages=%d selected_messages=%d dropped_messages=%d budget=%d",
						step, len(history), len(messages), len(history)-len(messages), a.Context.InputBudget))
				}
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			a.log(fmt.Sprintf("step %d: model", step))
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
				a.log(fmt.Sprintf("step %d: json_estimate=%d field_estimate=%d field_without_ids=%d", step, estimated, fields, withoutIDs))
			}
			if pending := a.Steering.drain(); len(pending) > 0 {
				appendSteering(pending)
				continue
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			modelCalls++
			response, err := a.Model.Generate(ctx, messages, definitions)
			if err != nil {
				return "", err
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if a.TraceUsage {
				a.logUsage(step, len(messages), response)
			}
			reply := response.Message
			if reply.Role != "assistant" {
				return "", errors.New("unexpected model role")
			}
			history = append(history, reply)
			a.log(fmt.Sprintf("step %d: tool calls=%d", step, len(reply.ToolCalls)))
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
				if a.OnTaskComplete != nil {
					a.OnTaskComplete(reply.Content)
				}
				if next != "" {
					history = append(history, llm.Message{Role: "user", Content: next})
					a.log("follow-up: starting next task")
					continue tasks
				}
				if a.Session != nil {
					completed := session.Session{ID: a.Session.ID, History: history[1:]}
					if err := completed.Validate(); err != nil {
						return "", err
					}
					a.Session.History = completed.History
				}
				return reply.Content, nil
			}
			// Do not execute tools if we cannot send their results back to the model.
			if modelCalls == a.MaxSteps {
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
						history = append(history, llm.Message{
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
				history = append(history, llm.Message{Role: "tool", ToolCallID: call.ID, Content: result})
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
