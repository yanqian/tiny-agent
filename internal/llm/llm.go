package llm

import (
	"context"
	"encoding/json"
)

type Function struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Call struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Function Function `json:"function"`
}

type Message struct {
	Role       string `json:"role"`
	Content    string `json:"content"`
	ToolCalls  []Call `json:"tool_calls,omitempty"`
	ToolCallID string `json:"tool_call_id,omitempty"`
}

type Definition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type Tool struct {
	Type     string     `json:"type"`
	Function Definition `json:"function"`
}

// Usage reports provider-observed token counts, not a preflight estimate.
// CachedTokens is nil when the provider does not report cache usage.
type Usage struct {
	InputTokens  int  `json:"input_tokens"`
	OutputTokens int  `json:"output_tokens"`
	CachedTokens *int `json:"cached_tokens,omitempty"`
}

type Response struct {
	Message Message
	Model   string
	Usage   *Usage
}

type Model interface {
	Generate(context.Context, []Message, []Tool) (Response, error)
}
