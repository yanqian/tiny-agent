package llm

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/tiktoken-go/tokenizer"
)

// TokenEstimator estimates the model input before an API request.
type TokenEstimator interface {
	Estimate([]Message, []Tool) (int, error)
}

// TokenizerEstimator counts a JSON representation of messages and tools.
// This is a reproducible proxy, not the provider's internal prompt format.
type TokenizerEstimator struct {
	mu    sync.Mutex // the codec may have mutable internal state
	codec tokenizer.Codec
}

func NewTokenizerEstimator(model string) (*TokenizerEstimator, error) {
	codec, err := tokenizer.ForModel(tokenizer.Model(model))
	if err != nil {
		return nil, fmt.Errorf("tokenizer for %q: %w", model, err)
	}
	return &TokenizerEstimator{codec: codec}, nil
}

func (e *TokenizerEstimator) Estimate(messages []Message, tools []Tool) (int, error) {
	input, err := json.Marshal(struct {
		Messages []Message `json:"messages"`
		Tools    []Tool    `json:"tools,omitempty"`
	}{messages, tools})
	if err != nil {
		return 0, err
	}
	return e.count(string(input))
}

// A shared tokenizer is also used by concurrently running subagents.
func (e *TokenizerEstimator) count(input string) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.codec.Count(input)
}

// EstimateFields counts semantic field values separately and adds explicit
// framing allowances. The allowances are heuristic, not provider guarantees.
func (e *TokenizerEstimator) EstimateFields(messages []Message, tools []Tool) (int, error) {
	return e.estimateFields(messages, tools, true)
}

// EstimateFieldsWithoutIDs excludes correlation IDs from the estimate only.
// The original messages and model request remain unchanged.
func (e *TokenizerEstimator) EstimateFieldsWithoutIDs(messages []Message, tools []Tool) (int, error) {
	return e.estimateFields(messages, tools, false)
}

func (e *TokenizerEstimator) estimateFields(messages []Message, tools []Tool, includeIDs bool) (int, error) {
	const (
		replyOverhead   = 3
		messageOverhead = 3
		callOverhead    = 4
		toolOverhead    = 7
	)
	total := replyOverhead
	add := func(values ...string) error {
		for _, value := range values {
			n, err := e.count(value)
			if err != nil {
				return err
			}
			total += n
		}
		return nil
	}
	for _, message := range messages {
		total += messageOverhead
		if err := add(message.Role, message.Content); err != nil {
			return 0, err
		}
		if includeIDs {
			if err := add(message.ToolCallID); err != nil {
				return 0, err
			}
		}
		for _, call := range message.ToolCalls {
			total += callOverhead
			if err := add(call.Type, call.Function.Name, call.Function.Arguments); err != nil {
				return 0, err
			}
			if includeIDs {
				if err := add(call.ID); err != nil {
					return 0, err
				}
			}
		}
	}
	for _, tool := range tools {
		total += toolOverhead
		schema, err := json.Marshal(tool.Function.Parameters)
		if err != nil {
			return 0, err
		}
		if err := add(tool.Type, tool.Function.Name, tool.Function.Description, string(schema)); err != nil {
			return 0, err
		}
	}
	return total, nil
}

// BudgetEstimator selects the field-based estimate without correlation IDs.
// The caller chooses a conservative input budget; this is not a hard bound
// on provider token usage.
type BudgetEstimator struct {
	Tokenizer *TokenizerEstimator
}

func (e BudgetEstimator) Estimate(messages []Message, tools []Tool) (int, error) {
	if e.Tokenizer == nil {
		return 0, fmt.Errorf("tokenizer required")
	}
	return e.Tokenizer.EstimateFieldsWithoutIDs(messages, tools)
}
