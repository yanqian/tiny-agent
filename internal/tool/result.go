package tool

import (
	"encoding/json"
	"errors"
	"fmt"

	"tiny-agent/internal/llm"
)

// Failure is a tool-level error, not a request to terminate the agent.
type Failure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (f *Failure) Error() string { return f.Message }

// ResultFormat controls the representation of failed observations only.
// Successful observations remain unchanged for the comparison.
type ResultFormat string

const (
	TextResult       ResultFormat = "text"
	StructuredResult ResultFormat = "structured"
)

func ParseResultFormat(value string) (ResultFormat, error) {
	switch ResultFormat(value) {
	case TextResult, StructuredResult:
		return ResultFormat(value), nil
	default:
		return "", fmt.Errorf("invalid tool result format %q: expected text or structured", value)
	}
}

type errorObservation struct {
	Status    string  `json:"status"`
	Tool      string  `json:"tool"`
	Arguments string  `json:"arguments"`
	Error     Failure `json:"error"`
}

// ExecutionResult separates the model-facing observation from execution metadata.
// FailureCode is empty for success and is independent of the observation format.
type ExecutionResult struct {
	Observation string
	FailureCode string
}

func formatFailure(format ResultFormat, call llm.Call, err error) (ExecutionResult, error) {
	failure := Failure{Code: "TOOL_FAILED", Message: err.Error()}
	var typed *Failure
	if errors.As(err, &typed) {
		failure = *typed
	}
	if format != StructuredResult {
		return ExecutionResult{Observation: "error: " + err.Error(), FailureCode: failure.Code}, nil
	}
	data, marshalErr := json.Marshal(errorObservation{
		Status:    "error",
		Tool:      call.Function.Name,
		Arguments: call.Function.Arguments,
		Error:     failure,
	})
	return ExecutionResult{Observation: string(data), FailureCode: failure.Code}, marshalErr
}
