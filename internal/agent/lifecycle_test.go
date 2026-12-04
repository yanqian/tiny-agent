package agent

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/tool"
)

// Cancellation is cooperative. Use barriers rather than sleeps to ensure
// cancellation occurs while the operation is in flight.
func TestCancellationInFlight(t *testing.T) {
	for _, stage := range []string{"model", "tool", "noncooperative tool"} {
		t.Run(stage, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			started := make(chan struct{})
			cancelled := make(chan struct{})
			defer func() {
				cancel()
				<-cancelled
			}()
			go func() {
				defer close(cancelled)
				select {
				case <-started:
					cancel()
				case <-ctx.Done():
				}
			}()

			s := &SteeringQueue{}
			f := &FollowUpQueue{}
			if err := f.Submit("must not run"); err != nil {
				t.Fatal(err)
			}
			entries := tool.Demo()
			calls, completed := 0, 0
			effect := false
			entries[0].Execute = func(got context.Context, _ string) (string, error) {
				if stage == "model" {
					t.Fatal("unexpected dispatch")
				}
				close(started)
				if stage == "noncooperative tool" {
					// Deliberately ignore the handler's context: a completed
					// effect cannot be undone by the runtime.
					<-cancelled
					effect = true
					return "effect committed", nil
				}
				<-got.Done()
				return "", got.Err()
			}
			entries[1].Execute = func(context.Context, string) (string, error) {
				t.Fatal("second tool should not execute")
				return "", nil
			}
			a := Agent{
				MaxSteps:       3,
				Tools:          entries,
				Steering:       s,
				FollowUp:       f,
				OnTaskComplete: func(string) { completed++ },
				Model: fake(func(got context.Context, _ []llm.Message, _ []llm.Tool) (llm.Message, error) {
					calls++
					if calls != 1 {
						t.Fatal("unexpected additional model call")
					}
					if stage == "model" {
						close(started)
						<-got.Done()
						return llm.Message{}, got.Err()
					}
					reply := request("a", "read_incident", "{}")
					reply.ToolCalls = append(reply.ToolCalls, request("b", "read_metric", "{}").ToolCalls...)
					return reply, nil
				}),
			}
			_, err := a.Run(ctx, "goal")
			if !errors.Is(err, context.Canceled) || calls != 1 || completed != 0 {
				t.Fatalf("calls=%d completed=%d err=%v", calls, completed, err)
			}
			if effect != (stage == "noncooperative tool") {
				t.Fatalf("unexpected effect=%v", effect)
			}
			if !errors.Is(s.Submit("late"), ErrSteeringClosed) || !errors.Is(f.Submit("late"), ErrFollowUpClosed) {
				t.Fatal("admission remained open")
			}
		})
	}
}

func TestTaskCompletionOnlyCommittedAnswers(t *testing.T) {
	s := &SteeringQueue{}
	f := &FollowUpQueue{}
	var answers []string
	calls := 0
	a := Agent{
		MaxSteps: 2,
		Steering: s,
		FollowUp: f,
		OnTaskComplete: func(answer string) {
			answers = append(answers, answer)
		},
		Model: fake(func(_ context.Context, _ []llm.Message, _ []llm.Tool) (llm.Message, error) {
			calls++
			switch calls {
			case 1:
				if err := s.Submit("revise"); err != nil {
					t.Fatal(err)
				}
				if err := f.Submit("next"); err != nil {
					t.Fatal(err)
				}
				return llm.Message{Role: "assistant", Content: "superseded"}, nil
			case 2:
				return llm.Message{Role: "assistant", Content: "revised"}, nil
			case 3:
				if !reflect.DeepEqual(answers, []string{"revised"}) {
					t.Fatal("first completion not delivered before next inference", answers)
				}
				return llm.Message{Role: "assistant", Content: "next done"}, nil
			default:
				t.Fatal("unexpected model call")
				return llm.Message{}, nil
			}
		}),
	}
	got, err := a.Run(context.Background(), "first")
	if err != nil || got != "next done" || !reflect.DeepEqual(answers, []string{"revised", "next done"}) {
		t.Fatalf("answer=%q events=%v err=%v", got, answers, err)
	}
}

func TestTaskCompletionSurvivesLaterFailure(t *testing.T) {
	f := &FollowUpQueue{}
	if err := f.Submit("next"); err != nil {
		t.Fatal(err)
	}
	want := errors.New("next task failed")
	var answers []string
	calls := 0
	a := Agent{
		MaxSteps:       1,
		FollowUp:       f,
		OnTaskComplete: func(answer string) { answers = append(answers, answer) },
		Model: fake(func(context.Context, []llm.Message, []llm.Tool) (llm.Message, error) {
			calls++
			if calls == 1 {
				return llm.Message{Role: "assistant", Content: "first done"}, nil
			}
			return llm.Message{}, want
		}),
	}
	_, err := a.Run(context.Background(), "first")
	if !errors.Is(err, want) || !reflect.DeepEqual(answers, []string{"first done"}) {
		t.Fatalf("events=%v err=%v", answers, err)
	}
}

func TestConcurrentAdmissionAtRunExit(t *testing.T) {
	// Race real producers against a successful completion decision. Every
	// accepted submission must be consumed exactly once, or rejected as closed.
	for trial := 0; trial < 50; trial++ {
		s := &SteeringQueue{}
		f := &FollowUpQueue{}
		start := make(chan struct{})
		var wg sync.WaitGroup
		var steeringErr, followErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			steeringErr = s.Submit("steer")
		}()
		go func() {
			defer wg.Done()
			<-start
			followErr = f.Submit("follow")
		}()
		var observed []string
		calls := 0
		a := Agent{MaxSteps: 4, Steering: s, FollowUp: f, Model: fake(func(_ context.Context, h []llm.Message, _ []llm.Tool) (llm.Message, error) {
			calls++
			if calls == 1 {
				close(start)
			}
			observed = observed[:0]
			for _, message := range h {
				if message.Role == "user" {
					observed = append(observed, message.Content)
				}
			}
			return llm.Message{Role: "assistant", Content: "done"}, nil
		})}
		_, err := a.Run(context.Background(), "initial")
		wg.Wait()
		if err != nil {
			t.Fatal(err)
		}
		for _, result := range []struct {
			message string
			err     error
			closed  error
		}{
			{"steer", steeringErr, ErrSteeringClosed},
			{"follow", followErr, ErrFollowUpClosed},
		} {
			count := 0
			for _, message := range observed {
				if message == result.message {
					count++
				}
			}
			if (result.err == nil && count != 1) ||
				(result.err != nil && (!errors.Is(result.err, result.closed) || count != 0)) {
				t.Fatalf("trial=%d message=%s count=%d err=%v", trial, result.message, count, result.err)
			}
		}
		if !errors.Is(s.Submit("late"), ErrSteeringClosed) || !errors.Is(f.Submit("late"), ErrFollowUpClosed) {
			t.Fatal("admission remained open")
		}
	}
}
