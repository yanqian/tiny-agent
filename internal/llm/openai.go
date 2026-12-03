package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type OpenAI struct {
	APIKey string
	Model  string
	Client *http.Client
	// SingleToolCall disables multiple function calls per model response.
	SingleToolCall bool
	// Endpoint can be overridden for HTTP tests.
	Endpoint string
}

func (o OpenAI) Generate(ctx context.Context, messages []Message, tools []Tool) (Message, error) {
	var parallel *bool
	if o.SingleToolCall && len(tools) > 0 {
		disabled := false
		parallel = &disabled
	}
	body, err := json.Marshal(struct {
		Model             string    `json:"model"`
		Messages          []Message `json:"messages"`
		Tools             []Tool    `json:"tools,omitempty"`
		ParallelToolCalls *bool     `json:"parallel_tool_calls,omitempty"`
	}{o.Model, messages, tools, parallel})
	if err != nil {
		return Message{}, err
	}
	endpoint := o.Endpoint
	if endpoint == "" {
		endpoint = "https://api.openai.com/v1/chat/completions"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	req.Header.Set("Authorization", "Bearer "+o.APIKey)
	req.Header.Set("Content-Type", "application/json")
	client := o.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Message{}, fmt.Errorf("model HTTP status %d", resp.StatusCode)
	}
	var result struct {
		Choices []struct {
			Message      Message `json:"message"`
			FinishReason string  `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return Message{}, err
	}
	if len(result.Choices) != 1 {
		return Message{}, fmt.Errorf("expected one model choice")
	}
	c := result.Choices[0]
	if c.FinishReason != "stop" && c.FinishReason != "tool_calls" {
		return Message{}, fmt.Errorf("unexpected finish reason: %s", c.FinishReason)
	}
	if (c.FinishReason == "tool_calls") != (len(c.Message.ToolCalls) > 0) {
		return Message{}, fmt.Errorf("inconsistent finish reason")
	}
	if o.SingleToolCall && len(c.Message.ToolCalls) > 1 {
		return Message{}, fmt.Errorf("single tool call policy violated: got %d calls", len(c.Message.ToolCalls))
	}
	return c.Message, nil
}
