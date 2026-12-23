package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"tiny-agent/internal/agent"
	"tiny-agent/internal/checkpoint"
	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/memory"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/session"
	"tiny-agent/internal/skill"
	"tiny-agent/internal/tool"
	"tiny-agent/internal/trace"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	resumeID := flag.String("resume", "", "resume an incomplete local checkpoint by run ID")
	extraSteps := flag.Int("extra-steps", 0, "explicit additional model calls for resume")
	enableDelegate := flag.Bool("delegate", false, "enable read-only subagent delegation (single or concurrent batch)")
	enableCheckpoint := flag.Bool("checkpoint", false, "save local execution checkpoints (synthetic data only)")
	ticketDemo := flag.Bool("ticket-demo", false, "enable the persistent synthetic create_ticket tool")
	ticketCrash := flag.String("ticket-crash", "", "synthetic abrupt exit at before-write or after-write")
	enableMemory := flag.Bool("memory", false, "load and save local workspace memory (synthetic data only)")
	skillsDir := flag.String("skills", "", "advertise local skills from this directory (synthetic data only)")
	learnSkills := flag.Bool("learn-skills", false, "allow creating new skills in the selected directory (synthetic data only)")
	sessionID := flag.String("session", "", "continue a local conversation by session ID")
	steps := flag.Int("steps", 8, "maximum model calls per task")
	permissionMode := flag.String("permission", "demo", "demo tool policy: demo, incident-only, incident-42-only, deny-all, approval")
	interactive := flag.Bool("interactive", false, "accept /steer, /follow and /cancel while running")
	toolDelay := flag.Duration("tool-delay", 0, "artificial delay before each synthetic demo tool result")
	timeout := flag.Duration("timeout", 60*time.Second, "total run deadline")
	model := flag.String("model", os.Getenv("OPENAI_MODEL"), "model supporting Chat Completions tools")
	debug := flag.Bool("debug", false, "log raw tool arguments and observations (synthetic data only)")
	tracePath := flag.String("trace", "", "write execution metadata to a new JSONL file")
	traceUsage := flag.Bool("trace-usage", false, "log provider token usage for each model call")
	compact := flag.Bool("compact", false, "summarize older interaction groups when the context budget is exceeded")
	contextBudget := flag.Int("context-budget", 0, "estimated input token budget (0 disables context selection)")
	traceEstimate := flag.Bool("trace-estimate", false, "compare JSON and field input estimates with and without correlation IDs")
	contract := flag.String("tool-contract", "documented", "tool descriptions: baseline or documented")
	resultFormat := flag.String("tool-result", "structured", "tool error observations: text or structured")
	recoveryPolicy := flag.String("recovery-policy", "baseline", "system recovery guidance: baseline or guided")
	toolCalls := flag.String("tool-calls", "multiple", "model tool calls per response: multiple or single")
	flag.Parse()
	if *learnSkills && *skillsDir == "" {
		return fmt.Errorf("learn-skills requires -skills DIR")
	}
	if *ticketCrash != "" {
		if !*ticketDemo || !*enableCheckpoint || *resumeID != "" ||
			(*ticketCrash != "before-write" && *ticketCrash != "after-write") {
			return fmt.Errorf("ticket-crash requires -ticket-demo -checkpoint on a new run and before-write or after-write")
		}
	}
	checkpoints := checkpoint.Store{Dir: ".tiny-agent/checkpoints"}
	store := session.Store{Dir: ".tiny-agent/sessions"}
	var recovered agent.RunState
	if *extraSteps < 0 || (*resumeID == "" && *extraSteps != 0) {
		return fmt.Errorf("extra-steps requires resume and must be non-negative")
	}
	if *resumeID != "" {
		explicitSteps := false
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "steps" {
				explicitSteps = true
			}
		})
		if flag.NArg() != 0 || *sessionID != "" || *interactive || explicitSteps {
			return fmt.Errorf("resume cannot be combined with input, session, interactive or steps; use extra-steps")
		}
		var err error
		recovered, err = checkpoints.Load(*resumeID)
		if err != nil {
			return err
		}
		*sessionID = recovered.SessionID
		if *sessionID != "" {
			// Load validated the ID; do not overwrite even a malformed file.
			_, err := os.Lstat(filepath.Join(store.Dir, *sessionID+".json"))
			if err == nil {
				return fmt.Errorf("cannot resume: session %q already exists", *sessionID)
			}
			if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("check session: %w", err)
			}
		}
	}
	var access *permission.Policy
	switch *permissionMode {
	case "demo":
		allowed := []string{"read_incident", "read_metric"}
		if *enableDelegate {
			allowed = append(allowed, tool.DelegateTaskName, tool.DelegateTasksName)
		}
		if *ticketDemo {
			allowed = append(allowed, "create_ticket")
		}
		if *enableMemory {
			allowed = append(allowed, "save_memory", "delete_memory")
		}
		if *skillsDir != "" {
			allowed = append(allowed, "load_skill")
		}
		if *learnSkills {
			allowed = append(allowed, "save_skill")
		}
		access = permission.NewPolicy(allowed...)
	case "incident-only":
		access = permission.NewPolicy("read_incident")
	case "incident-42-only":
		access = permission.NewResourcePolicy(permission.Operation{Tool: "read_incident", Action: "read", Resource: "incident/demo-42"})
	case "deny-all":
		access = permission.NewPolicy()
	case "approval":
		if !*interactive {
			return fmt.Errorf("approval permission mode requires -interactive")
		}
		access = permission.NewApprovalPolicy(
			[]string{"read_incident", "read_metric"},
			permission.Operation{Tool: "update_incident", Action: "update", Resource: "incident/demo-42"},
		)
	default:
		return fmt.Errorf("invalid permission mode %q: expected demo, incident-only, incident-42-only, deny-all or approval", *permissionMode)
	}
	if *toolDelay < 0 {
		return fmt.Errorf("tool-delay must be non-negative")
	}
	if *compact && *contextBudget <= 0 {
		return fmt.Errorf("compaction requires a positive context budget")
	}
	if *contextBudget < 0 {
		return fmt.Errorf("context budget must be non-negative")
	}
	if *toolCalls != "multiple" && *toolCalls != "single" {
		return fmt.Errorf("invalid tool calls mode %q: expected multiple or single", *toolCalls)
	}
	policy, err := agent.ParseRecoveryPolicy(*recoveryPolicy)
	if err != nil {
		return err
	}
	format, err := tool.ParseResultFormat(*resultFormat)
	if err != nil {
		return err
	}
	entries, err := tool.DemoWithContract(*contract)
	if *permissionMode == "approval" {
		entries, err = tool.DemoWithIncidentUpdates(*contract)
	}
	if err != nil {
		return err
	}
	if *ticketDemo {
		entry := tool.TicketDemo(".tiny-agent/tickets.json")
		if *ticketCrash != "" {
			run := entry.ExecuteWithKey
			entry.ExecuteWithKey = func(ctx context.Context, args, key string) (string, error) {
				if *ticketCrash == "before-write" {
					fmt.Fprintln(os.Stderr, "ticket demo: abrupt exit before ticket write")
					os.Exit(2)
				}
				result, err := run(ctx, args, key)
				if err == nil && *ticketCrash == "after-write" {
					fmt.Fprintln(os.Stderr, "ticket demo: abrupt exit after ticket write, before observation")
					os.Exit(2)
				}
				return result, err
			}
		}
		entries = append(entries, entry)
	}
	var memories *memory.Store
	if *enableMemory {
		memories, err = memory.Load(".tiny-agent/memory.json")
		if err != nil {
			return err
		}
		entries = append(entries, tool.SaveMemory(memories), tool.DeleteMemory(memories))
		fmt.Fprintf(os.Stderr, "memory: loaded=%d\n", len(memories.Records()))
	}
	var skills *skill.Catalog
	if *skillsDir != "" {
		skills, err = skill.Load(*skillsDir)
		if err != nil {
			return err
		}
		entries = append(entries, tool.LoadSkill(skills))
		if *learnSkills {
			entries = append(entries, tool.SaveSkill(*skillsDir))
		}
		fmt.Fprintf(os.Stderr, "skills: available=%d\n", len(skills.Metadata()))
	}
	if *toolDelay > 0 {
		entries = delayTools(entries, *toolDelay)
	}
	key := os.Getenv("OPENAI_API_KEY")
	if key == "" || *model == "" || *timeout <= 0 {
		return fmt.Errorf("set OPENAI_API_KEY and OPENAI_MODEL; timeout must be positive")
	}
	var estimator *llm.TokenizerEstimator
	if *traceEstimate || *contextBudget > 0 {
		estimator, err = llm.NewTokenizerEstimator(*model)
		if err != nil {
			return err
		}
	}
	var manager *contextmanager.Manager
	if *contextBudget > 0 {
		manager = &contextmanager.Manager{
			InputBudget: *contextBudget,
			Estimator:   llm.BudgetEstimator{Tokenizer: estimator},
		}
	}
	if !*traceEstimate {
		estimator = nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()
	a := agent.Agent{
		Model:          llm.OpenAI{APIKey: key, Model: *model, SingleToolCall: *toolCalls == "single"},
		Tools:          entries,
		MaxSteps:       *steps,
		Delegate:       *enableDelegate,
		ResultFormat:   format,
		RecoveryPolicy: policy,
		DebugTools:     *debug,
		TraceUsage:     *traceUsage,
		Estimator:      estimator,
		Context:        manager,
		Compact:        *compact,
		Permission:     access,
		Memory:         memories,
		Skills:         skills,
		Trace:          func(s string) { fmt.Fprintln(os.Stderr, s) },
	}
	if *enableCheckpoint || *resumeID != "" {
		a.Checkpoint = func(state agent.RunState) error {
			if err := checkpoints.Save(state); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "checkpoint: run=%q status=%s phase=%s task=%d step=%d model_calls=%d model_kind=%q tool_call_id=%q\n", state.ID, state.Status, state.Phase, state.CurrentTask.ID, state.CurrentTask.Step, state.CurrentTask.ModelCalls, state.ModelKind, state.ToolCallID)
			if state.IdempotencyKey != "" {
				fmt.Fprintf(os.Stderr, "  idempotency_key=%q\n", state.IdempotencyKey)
			}
			return nil
		}
	}
	if *sessionID != "" {
		a.Session, err = store.Load(*sessionID)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "session: id=%q restored_messages=%d\n", a.Session.ID, len(a.Session.History))
	}
	if *tracePath != "" {
		file, err := os.OpenFile(*tracePath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("open trace: %w", err)
		}
		writer := trace.NewWriter(file)
		a.Events = writer.Write
		defer func() {
			if err := errors.Join(writer.Err(), file.Close()); err != nil {
				fmt.Fprintln(os.Stderr, "warning: trace incomplete:", err)
			}
		}()
	}
	if *interactive {
		a.Steering = &agent.SteeringQueue{}
		a.FollowUp = &agent.FollowUpQueue{}
		a.OnTaskComplete = func(answer string) { fmt.Println(answer) }
		fmt.Fprintln(os.Stderr, "Interactive: /steer MESSAGE, /follow MESSAGE, /cancel")
		var approvals *approvalBroker
		if *permissionMode == "approval" {
			a.Grants = &permission.GrantStore{}
			defer a.Grants.Close()
			approvals = &approvalBroker{
				steering: a.Steering,
				grants:   a.Grants,
				notify: func(id uint64, request permission.ApprovalRequest) {
					fmt.Fprintf(os.Stderr, "approval required: id=%d tool=%q action=%q resource=%q call_id=%q arguments=%q\n", id, request.Operation.Tool, request.Operation.Action, request.Operation.Resource, request.CallID, request.Arguments)
					fmt.Fprintf(os.Stderr, "Use /approve %d [once|task|run] or /reject %d. /steer invalidates pending approval; /revoke all clears grants; /cancel stops the run.\n", id, id)
				},
			}
			defer approvals.close()
			a.ApproveScoped = approvals.askScoped
			fmt.Fprintln(os.Stderr, "Approval mode: /approve ID [once|task|run], /reject ID, /revoke all")
		}
		// This is a one-run CLI. A terminal read can block until a line
		// arrives; do not wait for the reader when the process exits.
		go readCommandsWithApproval(ctx, os.Stdin, os.Stderr, a.Steering, a.FollowUp, cancel, approvals)
	}
	var answer string
	if *resumeID != "" {
		answer, _, err = a.Resume(ctx, recovered, *extraSteps)
	} else {
		answer, err = a.Run(ctx, strings.Join(flag.Args(), " "))
	}
	if err != nil {
		return err
	}
	if a.Session != nil {
		if err := store.Save(*a.Session); err != nil {
			return fmt.Errorf("save session: %w", err)
		}
		fmt.Fprintf(os.Stderr, "session: id=%q saved_messages=%d\n", a.Session.ID, len(a.Session.History))
	}
	if !*interactive {
		fmt.Println(answer)
	}
	return nil
}
