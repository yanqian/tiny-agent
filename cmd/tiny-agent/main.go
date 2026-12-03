package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"tiny-agent/internal/agent"
	"tiny-agent/internal/contextmanager"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	steps := flag.Int("steps", 8, "maximum model calls")
	timeout := flag.Duration("timeout", 60*time.Second, "total run deadline")
	model := flag.String("model", os.Getenv("OPENAI_MODEL"), "model supporting Chat Completions tools")
	debug := flag.Bool("debug", false, "log raw tool arguments and observations (synthetic data only)")
	traceUsage := flag.Bool("trace-usage", false, "log provider token usage for each model call")
	compact := flag.Bool("compact", false, "summarize older interaction groups when the context budget is exceeded")
	contextBudget := flag.Int("context-budget", 0, "estimated input token budget (0 disables context selection)")
	traceEstimate := flag.Bool("trace-estimate", false, "compare JSON and field input estimates with and without correlation IDs")
	contract := flag.String("tool-contract", "documented", "tool descriptions: baseline or documented")
	resultFormat := flag.String("tool-result", "structured", "tool error observations: text or structured")
	recoveryPolicy := flag.String("recovery-policy", "baseline", "system recovery guidance: baseline or guided")
	toolCalls := flag.String("tool-calls", "multiple", "model tool calls per response: multiple or single")
	flag.Parse()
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
	if err != nil {
		return err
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
		ResultFormat:   format,
		RecoveryPolicy: policy,
		DebugTools:     *debug,
		TraceUsage:     *traceUsage,
		Estimator:      estimator,
		Context:        manager,
		Compact:        *compact,
		Trace:          func(s string) { fmt.Fprintln(os.Stderr, s) },
	}
	answer, err := a.Run(ctx, strings.Join(flag.Args(), " "))
	if err != nil {
		return err
	}
	fmt.Println(answer)
	return nil
}
