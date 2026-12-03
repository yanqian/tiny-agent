package llm

import (
	"encoding/json"
	"fmt"

	"github.com/tiktoken-go/tokenizer"
)

// TokenEstimator estimates the model input before an API request.
type TokenEstimator interface {
	Estimate([]Message, []Tool) (int, error)
}

// TokenizerEstimator counts a JSON representation of messages and tools.
// This is a reproducible proxy, not the provider's internal prompt format.
type TokenizerEstimator struct {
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
	return e.codec.Count(string(input))
}
