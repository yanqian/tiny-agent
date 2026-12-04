package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"tiny-agent/internal/agent"
	"tiny-agent/internal/tool"
)

// readCommands routes explicit commands. EOF ends input, not the run.
// The reader never mutates model history or waits for a task to complete.
func readCommands(ctx context.Context, input io.Reader, output io.Writer, steering *agent.SteeringQueue, followUp *agent.FollowUpQueue, cancel context.CancelFunc) {
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		if ctx.Err() != nil {
			return
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		command, message, _ := strings.Cut(line, " ")
		message = strings.TrimSpace(message)
		var err error
		switch command {
		case "/steer":
			err = steering.Submit(message)
			if err == nil {
				fmt.Fprintln(output, "steering: queued")
			}
		case "/follow":
			err = followUp.Submit(message)
			if err == nil {
				fmt.Fprintln(output, "follow-up: queued")
			}
		case "/cancel":
			if message != "" {
				err = fmt.Errorf("usage: /cancel")
				break
			}
			fmt.Fprintln(output, "cancellation requested")
			cancel()
			return
		default:
			err = fmt.Errorf("use /steer MESSAGE, /follow MESSAGE or /cancel")
		}
		if err != nil {
			fmt.Fprintln(output, err)
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		fmt.Fprintln(output, "input:", err)
	}
}

// delayTools creates an artificial, cancellable execution window for the
// synthetic demo only. Tool contracts and results stay unchanged.
func delayTools(entries []tool.Entry, delay time.Duration) []tool.Entry {
	if delay <= 0 {
		return entries
	}
	result := append([]tool.Entry(nil), entries...)
	for i := range result {
		run := result[i].Execute
		result[i].Execute = func(ctx context.Context, args string) (string, error) {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-timer.C:
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			return run(ctx, args)
		}
	}
	return result
}
