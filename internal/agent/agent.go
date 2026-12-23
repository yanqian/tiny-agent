package agent

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/memory"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/session"
	"tiny-agent/internal/skill"
	"tiny-agent/internal/tool"
	"tiny-agent/internal/trace"
)

var ErrBudget = errors.New("model call budget exhausted")
var ErrCheckpoint = errors.New("checkpoint write failed")

// Batch delegation shares the Model, registered read-only handlers, and
// context estimators; custom implementations must support concurrent use.
type Agent struct {
	Model          llm.Model
	Tools          []tool.Entry
	MaxSteps       int
	Delegate       bool // allow bounded read-only child runs, including concurrent batches
	ResultFormat   tool.ResultFormat
	RecoveryPolicy RecoveryPolicy
	// Trace logs execution metadata. DebugTools additionally logs raw tool inputs and outputs.
	// Enable DebugTools only with non-sensitive data.
	DebugTools bool
	Trace      func(string)
	// Events receives metadata only and must support concurrent child callbacks.
	Events      func(trace.Event)
	parentTrace traceLink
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
	// Memory is an optional workspace store, separate from original history.
	Memory *memory.Store
	// Skills optionally advertises read-only procedural knowledge.
	Skills *skill.Catalog
	// Checkpoint optionally saves a detached state snapshot synchronously.
	// A write failure stops the run before any further operations.
	Checkpoint func(RunState) error
}

func (a Agent) Run(ctx context.Context, input string) (string, error) {
	answer, _, err := a.RunWithState(ctx, input)
	return answer, err
}

// RunWithState returns execution state even when the run fails. The snapshot
// is only exposed after execution exits; it is not a live view.
func (a Agent) RunWithState(ctx context.Context, input string) (string, RunState, error) {
	var sessionID string
	if a.Session != nil {
		sessionID = a.Session.ID
	}
	state := newRunState(sessionID)
	return a.runWithTrace(ctx, input, state, nil, false)
}

func (a Agent) finishRun(answer string, state RunState, err error) (string, RunState, error) {
	state.finish(err)
	// Never retry a failed checkpoint write here: leave the preceding durable
	// boundary intact. Ordinary failures still get a terminal snapshot.
	if state.CurrentTask.ID != 0 && !errors.Is(err, ErrCheckpoint) {
		if saveErr := a.saveCheckpoint(&state); saveErr != nil {
			err = errors.Join(err, saveErr)
			state.finish(err)
		}
	}
	if err != nil {
		return "", state, err
	}
	if a.Session != nil {
		a.Session.History = cloneHistory(state.History[1:])
	}
	return answer, state, nil
}

func (a Agent) run(ctx context.Context, input string, state *RunState, pendingTools []llm.Call) (string, error) {
	defer a.Steering.close()
	defer a.FollowUp.close()
	if a.Model == nil || (len(pendingTools) == 0 && (a.MaxSteps <= 0 || strings.TrimSpace(input) == "")) {
		return "", errors.New("model, positive budget and input required")
	}
	if a.Compact && a.Context == nil {
		return "", errors.New("compaction requires a context budget")
	}
	prompt, err := a.RecoveryPolicy.systemPrompt()
	if err != nil {
		return "", err
	}
	entries := a.Tools
	if a.Delegate {
		entries = append(append([]tool.Entry(nil), entries...),
			tool.DelegateTask(func(ctx context.Context, task string) (string, error) {
				return a.delegateTask(ctx, state, task)
			}),
			tool.DelegateTasks(func(ctx context.Context, tasks []string) (string, error) {
				return a.delegateTasks(ctx, state, tasks)
			}),
		)
	}
	var runtime *tool.Runtime
	if a.Permission == nil {
		runtime, err = tool.NewRuntime(entries)
	} else if a.Grants != nil {
		runtime, err = tool.NewRuntimeWithGrantStore(entries, a.Permission, a.ApproveScoped, a.Grants)
	} else if a.ApproveScoped != nil {
		runtime, err = tool.NewRuntimeWithGrants(entries, a.Permission, a.ApproveScoped)
	} else {
		runtime, err = tool.NewRuntimeWithApproval(entries, a.Permission, a.Approve)
	}
	if err != nil {
		return "", err
	}
	defer runtime.Close()
	definitions := runtime.Definitions()
	if len(pendingTools) == 0 {
		state.History = []llm.Message{{Role: "system", Content: prompt}}
		if a.Session != nil {
			if err := a.Session.Validate(); err != nil {
				return "", err
			}
			state.History = append(state.History, cloneHistory(a.Session.History)...)
		}
		state.History = append(state.History, llm.Message{Role: "user", Content: input})
	}
	appendSteering := func(messages []string) {
		for _, message := range messages {
			state.History = append(state.History, llm.Message{Role: "user", Content: message})
			a.log("steering: applied")
		}
	}
tasks:
	for {
		if len(pendingTools) != 0 {
			if err := a.executeTools(ctx, runtime, state, pendingTools, appendSteering); err != nil {
				return "", err
			}
			pendingTools = nil
		} else {
			state.startTask(a.MaxSteps)
			if err := a.checkpointPhase(state, PhaseReady, "", ""); err != nil {
				return "", err
			}
		}
		task := &state.CurrentTask
		for task.ModelCalls < task.MaxModelCalls {
			task.Step++
			if err := ctx.Err(); err != nil {
				return "", err
			}
			appendSteering(a.Steering.drain())
			messages, err := a.memoryContext(state.History)
			if err != nil {
				return "", fmt.Errorf("build memory context: %w", err)
			}
			messages, err = a.skillContext(messages)
			if err != nil {
				return "", fmt.Errorf("build skill context: %w", err)
			}
			if a.Context != nil {
				if a.Compact {
					before := state.Compaction.Through
					compactionCalled := false
					messages, state.Compaction, err = a.Context.BuildCompact(ctx, messages, definitions, state.Compaction, func(ctx context.Context, request []llm.Message) (string, error) {
						// Leave one model call for the main loop after compaction.
						if task.ModelCalls+1 >= task.MaxModelCalls {
							return "", ErrBudget
						}
						if err := ctx.Err(); err != nil {
							return "", err
						}
						task.ModelCalls++
						if err := a.checkpointPhase(state, PhaseModelCalling, "compaction", ""); err != nil {
							task.ModelCalls--
							return "", err
						}
						if err := ctx.Err(); err != nil {
							return "", err
						}
						compactionCalled = true
						a.log(fmt.Sprintf("step %d: compaction model call=%d", task.Step, task.ModelCalls))
						response, err := a.generate(ctx, state, "compaction", request, nil)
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
					if err == nil && compactionCalled {
						if err := a.checkpointPhase(state, PhaseModelReturned, "compaction", ""); err != nil {
							return "", err
						}
					}
					if err == nil && state.Compaction.Summary != "" && state.Compaction.Through != before {
						a.log(fmt.Sprintf("step %d: compacted_through=%d", task.Step, state.Compaction.Through))
						if a.DebugTools {
							a.log(fmt.Sprintf("  summary=%q", state.Compaction.Summary))
						}
					}
				} else {
					messages, err = a.Context.Build(messages, definitions)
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
			if err := a.checkpointPhase(state, PhaseModelCalling, "main", ""); err != nil {
				task.ModelCalls--
				return "", err
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			// A checkpoint write may take time. Preserve the pre-model steering
			// safe point rather than sending a request already superseded.
			if a.Checkpoint != nil {
				if pending := a.Steering.drain(); len(pending) > 0 {
					task.ModelCalls--
					appendSteering(pending)
					if err := a.checkpointPhase(state, PhaseReady, "", ""); err != nil {
						return "", err
					}
					continue
				}
			}
			response, err := a.generate(ctx, state, "main", messages, definitions)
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
			if err := a.checkpointPhase(state, PhaseModelReturned, "main", ""); err != nil {
				return "", err
			}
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
				if err := a.saveCheckpoint(state); err != nil {
					return "", err
				}
				if a.OnTaskComplete != nil {
					a.OnTaskComplete(reply.Content)
				}
				if next != "" {
					state.History = append(state.History, llm.Message{Role: "user", Content: next})
					a.log("follow-up: starting next task")
					continue tasks
				}
				if a.Session != nil {
					completed := session.Session{ID: a.Session.ID, History: state.History[1:]}
					if err := completed.Validate(); err != nil {
						return "", err
					}
				}
				return reply.Content, nil
			}
			if err := a.executeTools(ctx, runtime, state, reply.ToolCalls, appendSteering); err != nil {
				return "", err
			}
		}
		return "", ErrBudget
	}
}

// executeTools is shared by new model replies and recovered pending calls.
func (a Agent) executeTools(ctx context.Context, runtime *tool.Runtime, state *RunState, calls []llm.Call, appendSteering func([]string)) error {
	// Do not execute tools if we cannot send their results back to the model.
	if state.CurrentTask.ModelCalls >= state.CurrentTask.MaxModelCalls {
		return ErrBudget
	}
	seen := make(map[string]bool)
	for _, call := range calls {
		if call.ID == "" || seen[call.ID] || call.Type != "function" {
			return errors.New("invalid tool call")
		}
		seen[call.ID] = true
	}
	for i, call := range calls {
		if err := ctx.Err(); err != nil {
			return err
		}
		pending := a.Steering.drain()
		key := ""
		if len(pending) == 0 {
			// A restored in-flight call must use its original key. A fresh
			// keyed call gets a new key before its first dispatch.
			if state.Phase == PhaseToolExecuting && state.ToolCallID == call.ID {
				key = state.IdempotencyKey
			} else if runtime.SupportsIdempotency(call.Function.Name) {
				key = rand.Text()
			}
			state.IdempotencyKey = key
			if err := a.checkpointPhase(state, PhaseToolExecuting, "", call.ID); err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			if a.Checkpoint != nil {
				pending = a.Steering.drain()
			}
		}
		if len(pending) > 0 {
			for _, skipped := range calls[i:] {
				state.History = append(state.History, llm.Message{
					Role:       "tool",
					ToolCallID: skipped.ID,
					Content:    `{"status":"skipped","reason":"USER_STEERING","message":"Tool was not executed because a new user instruction arrived."}`,
				})
				a.log("tool skipped: " + skipped.Function.Name)
				a.emitTrace(state, trace.Event{Event: "tool_skipped", Tool: skipped.Function.Name, ToolCallID: skipped.ID, Outcome: "skipped", ErrorCode: "USER_STEERING"})
			}
			appendSteering(pending)
			if err := a.checkpointPhase(state, PhaseReady, "", ""); err != nil {
				return err
			}
			break
		}
		a.log("tool: " + call.Function.Name)
		if a.DebugTools {
			a.log(fmt.Sprintf("  call_id=%q arguments=%q", call.ID, call.Function.Arguments))
		}
		result, err := a.dispatch(ctx, runtime, state, call, key)
		if err != nil {
			return err
		}
		if a.DebugTools {
			a.log(fmt.Sprintf("  observation[%s]=%q", call.ID, result))
		}
		state.History = append(state.History, llm.Message{Role: "tool", ToolCallID: call.ID, Content: result})
		if err := a.checkpointPhase(state, PhaseToolReturned, "", call.ID); err != nil {
			return err
		}
	}
	return nil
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
