package permission

import (
	"context"
	"errors"
)

// ErrApprovalInvalidated distinguishes a superseded approval from a rejection.
var ErrApprovalInvalidated = errors.New("approval invalidated")

// ApprovalRequest describes the exact pending invocation. Arguments are the
// immutable raw arguments already validated by the trusted resolver.
type ApprovalRequest struct {
	CallID    string
	Operation Operation
	Arguments string
}

// Approver is a trusted caller callback. A positive result authorizes only
// this invocation, not a later call. The callback should observe ctx.
type Approver func(context.Context, ApprovalRequest) (bool, error)

// ScopedApprover returns an explicit scope chosen by the trusted caller.
// An empty scope means rejection. Unknown scopes are rejected by Runtime.
type ScopedApprover func(context.Context, ApprovalRequest) (Scope, error)
