package contextmanager

import (
	"errors"
	"fmt"

	"tiny-agent/internal/llm"
)

var ErrInvalidHistory = errors.New("invalid interaction history")

// Group is a half-open range in the original history.
type Group struct {
	Start int
	End   int
}

// Groups validates the single-run history and returns complete tool batches.
// User instructions and tool-free assistant replies are allowed between batches.
func Groups(history []llm.Message) ([]Group, error) {
	if len(history) < 2 || history[0].Role != "system" || history[1].Role != "user" {
		return nil, fmt.Errorf("%w: expected system and user prefix", ErrInvalidHistory)
	}
	for _, message := range history[:2] {
		if len(message.ToolCalls) != 0 || message.ToolCallID != "" {
			return nil, fmt.Errorf("%w: unexpected tool metadata in prefix", ErrInvalidHistory)
		}
	}
	var groups []Group
	for i := 2; i < len(history); {
		start := i
		reply := history[i]
		if reply.Role == "user" || (reply.Role == "assistant" && len(reply.ToolCalls) == 0) {
			if reply.ToolCallID != "" || len(reply.ToolCalls) != 0 {
				return nil, fmt.Errorf("%w: unexpected tool metadata at message %d", ErrInvalidHistory, i)
			}
			i++
			continue
		}
		if reply.Role != "assistant" || reply.ToolCallID != "" || len(reply.ToolCalls) == 0 {
			return nil, fmt.Errorf("%w: expected assistant tool calls at message %d", ErrInvalidHistory, i)
		}
		pending := make(map[string]bool, len(reply.ToolCalls))
		for _, call := range reply.ToolCalls {
			if call.ID == "" || call.Type != "function" || pending[call.ID] {
				return nil, fmt.Errorf("%w: invalid tool call at message %d", ErrInvalidHistory, i)
			}
			pending[call.ID] = true
		}
		i++
		for len(pending) > 0 {
			if i == len(history) {
				return nil, fmt.Errorf("%w: missing tool results for message %d", ErrInvalidHistory, start)
			}
			result := history[i]
			if result.Role != "tool" || len(result.ToolCalls) != 0 || !pending[result.ToolCallID] {
				return nil, fmt.Errorf("%w: unexpected tool result at message %d", ErrInvalidHistory, i)
			}
			delete(pending, result.ToolCallID)
			i++
		}
		groups = append(groups, Group{Start: start, End: i})
	}
	return groups, nil
}

// selectHistory keeps the system prompt and every user message at their
// original relative positions. Other messages before start are omitted.
func selectHistory(history []llm.Message, start int) []llm.Message {
	var selected []llm.Message
	for i, message := range history {
		if i == 0 || message.Role == "user" || i >= start {
			selected = append(selected, message)
		}
	}
	return selected
}
