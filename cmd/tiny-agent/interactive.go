package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"tiny-agent/internal/agent"
	"tiny-agent/internal/permission"
	"tiny-agent/internal/tool"
)

// readCommands routes explicit commands. EOF ends input, not the run.
// The reader never mutates model history or waits for a task to complete.
func readCommands(ctx context.Context, input io.Reader, output io.Writer, steering *agent.SteeringQueue, followUp *agent.FollowUpQueue, cancel context.CancelFunc) {
	readCommandsWithApproval(ctx, input, output, steering, followUp, cancel, nil)
}

func readCommandsWithApproval(ctx context.Context, input io.Reader, output io.Writer, steering *agent.SteeringQueue, followUp *agent.FollowUpQueue, cancel context.CancelFunc, approvals *approvalBroker) {
	defer approvals.close()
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
			var invalidated bool
			invalidated, err = approvals.steer(steering, message)
			if err == nil {
				fmt.Fprintln(output, "steering: queued")
				if invalidated {
					fmt.Fprintln(output, "pending approval invalidated by steering")
				}
			}
		case "/revoke":
			if message != "all" {
				err = fmt.Errorf("usage: /revoke all")
				break
			}
			var count int
			var invalidated bool
			count, invalidated, err = approvals.revokeAll()
			if err == nil {
				fmt.Fprintf(output, "grants revoked: count=%d pending_invalidated=%t\n", count, invalidated)
			}
		case "/follow":
			err = followUp.Submit(message)
			if err == nil {
				fmt.Fprintln(output, "follow-up: queued")
			}
		case "/approve", "/reject":
			fields := strings.Fields(message)
			if len(fields) == 0 || len(fields) > 2 || (command == "/reject" && len(fields) != 1) {
				err = fmt.Errorf("usage: /approve ID [once|task|run] or /reject ID")
				break
			}
			id, parseErr := strconv.ParseUint(fields[0], 10, 64)
			if parseErr != nil || id == 0 {
				err = fmt.Errorf("invalid approval ID")
				break
			}
			var scope permission.Scope
			if command == "/approve" {
				scope = permission.Once
				if len(fields) == 2 {
					scope = permission.Scope(fields[1])
				}
			}
			err = approvals.respondScoped(id, scope)
			if err == nil {
				fmt.Fprintf(output, "approval response accepted: id=%d scope=%q\n", id, scope)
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
		if run := result[i].Execute; run != nil {
			result[i].Execute = func(ctx context.Context, args string) (string, error) {
				if err := waitToolDelay(ctx, delay); err != nil {
					return "", err
				}
				return run(ctx, args)
			}
		}
		if run := result[i].ExecuteWithKey; run != nil {
			result[i].ExecuteWithKey = func(ctx context.Context, args, key string) (string, error) {
				if err := waitToolDelay(ctx, delay); err != nil {
					return "", err
				}
				return run(ctx, args, key)
			}
		}
	}
	return result
}


// Both ordinary and keyed dispatch preserve the existing cancellable delay.
func waitToolDelay(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}
