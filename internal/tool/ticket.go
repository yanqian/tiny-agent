package tool

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"tiny-agent/internal/llm"
	"tiny-agent/internal/permission"
)

type ticket struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// TicketDemo simulates a separate, persistent idempotent service. The ticket
// and key-to-result record are the same atomic file replacement. It is for
// trusted synthetic data, one sequential writer, and a stable file path only.
func TicketDemo(path string) Entry {
	return Entry{
		Definition: llm.Tool{Type: "function", Function: llm.Definition{
			Name: "create_ticket", Description: "Create a synthetic incident ticket with a title and return its ID.",
			Parameters: json.RawMessage(`{"type":"object","properties":{"title":{"type":"string"}},"required":["title"],"additionalProperties":false}`),
		}},
		Resolve: func(raw string) (permission.Operation, error) {
			if _, err := singleArgument(raw, "title"); err != nil {
				return permission.Operation{}, err
			}
			return permission.Operation{Tool: "create_ticket", Action: "create", Resource: "tickets"}, nil
		},
		ExecuteWithKey: func(ctx context.Context, raw, key string) (string, error) {
			if key == "" {
				return "", errors.New("idempotency key required")
			}
			if err := ctx.Err(); err != nil {
				return "", err
			}
			title, err := singleArgument(raw, "title")
			if err != nil {
				return "", err
			}
			tickets := make(map[string]ticket)
			data, err := os.ReadFile(path)
			if err == nil {
				if err := json.Unmarshal(data, &tickets); err != nil {
					return "", fmt.Errorf("decode tickets: %w", err)
				}
				if tickets == nil {
					return "", errors.New("invalid ticket store")
				}
			} else if !errors.Is(err, os.ErrNotExist) {
				return "", fmt.Errorf("read tickets: %w", err)
			}
			if previous, ok := tickets[key]; ok {
				if previous.ID == "" || previous.Title == "" {
					return "", errors.New("invalid saved ticket")
				}
				if previous.Title != title {
					return "", &Failure{Code: "IDEMPOTENCY_CONFLICT", Message: "same key used with a different title"}
				}
				return ticketResult(previous), nil
			}
			current := ticket{ID: rand.Text(), Title: title}
			tickets[key] = current
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if err := saveTickets(path, tickets); err != nil {
				return "", err
			}
			return ticketResult(current), nil
		},
	}
}

func ticketResult(t ticket) string {
	return fmt.Sprintf("Created ticket %s: %s", t.ID, t.Title)
}

func saveTickets(path string, tickets map[string]ticket) error {
	data, err := json.MarshalIndent(tickets, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".tickets-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err := file.Write(append(data, '\n')); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
