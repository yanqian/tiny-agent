package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"tiny-agent/internal/agent"
	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
)

type commandModel func(context.Context, []llm.Message, []llm.Tool) (llm.Response, error)

func (m commandModel) Generate(ctx context.Context, history []llm.Message, tools []llm.Tool) (llm.Response, error) {
	return m(ctx, history, tools)
}

func TestInteractiveRoutesCommands(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &agent.SteeringQueue{}
	f := &agent.FollowUpQueue{}
	var output bytes.Buffer
	readCommands(ctx, strings.NewReader("/steer revise\n/follow next\nunknown\n/steer\n"), &output, s, f, cancel)
	if ctx.Err() != nil {
		t.Fatal("EOF cancelled the run")
	}
	for _, want := range []string{"steering: queued", "follow-up: queued", "use /steer", "empty steering message"} {
		if !strings.Contains(output.String(), want) {
			t.Fatalf("missing %q in %s", want, output.String())
		}
	}
	calls := 0
	a := agent.Agent{
		MaxSteps: 1,
		Steering: s,
		FollowUp: f,
		Model: commandModel(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Response, error) {
			calls++
			want := "revise"
			if calls == 2 {
				want = "next"
			}
			if h[len(h)-1].Content != want {
				t.Fatal(h)
			}
			return llm.Response{Message: llm.Message{Role: "assistant", Content: "done"}}, nil
		}),
	}
	if _, err := a.Run(ctx, "initial"); err != nil || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestInteractiveCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var output bytes.Buffer
	readCommands(ctx, strings.NewReader("/cancel extra\n/cancel\n/follow ignored\n"), &output, &agent.SteeringQueue{}, &agent.FollowUpQueue{}, cancel)
	if !errors.Is(ctx.Err(), context.Canceled) || !strings.Contains(output.String(), "usage: /cancel") ||
		!strings.Contains(output.String(), "cancellation requested") || strings.Contains(output.String(), "follow-up: queued") {
		t.Fatalf("ctx=%v output=%s", ctx.Err(), output.String())
	}
}

func TestDelayToolsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	entries := tool.Demo()
	called := false
	entries[0].Execute = func(context.Context, string) (string, error) {
		called = true
		return "done", nil
	}
	delayed := delayTools(entries, time.Hour)
	if _, err := delayed[0].Execute(ctx, "{}"); !errors.Is(err, context.Canceled) || called {
		t.Fatalf("called=%v err=%v", called, err)
	}
	if got, err := entries[0].Execute(context.Background(), "{}"); err != nil || got != "done" {
		t.Fatalf("original handler changed: %q %v", got, err)
	}
}
