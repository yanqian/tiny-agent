package permission

// Decision is a deterministic authorization outcome, not model advice.
type Decision string

const (
	Allow Decision = "ALLOW"
	Ask   Decision = "ASK"
	Deny  Decision = "DENY"
)

// Operation identifies an action on an exact resource. Trusted tool code
// derives it from the call arguments, not from model-supplied permission claims.
type Operation struct {
	Tool     string
	Action   string
	Resource string
}

// Policy is immutable. Whole-tool allows and exact operation rules are
// alternatives; an unlisted operation is denied.
type Policy struct {
	allowed    map[string]struct{}
	operations map[Operation]Decision
}

func NewPolicy(allowed ...string) *Policy {
	p := &Policy{allowed: make(map[string]struct{}, len(allowed))}
	for _, name := range allowed {
		p.allowed[name] = struct{}{}
	}
	return p
}

// NewResourcePolicy grants only the supplied exact operations.
func NewResourcePolicy(allowed ...Operation) *Policy {
	p := &Policy{operations: make(map[Operation]Decision, len(allowed))}
	for _, op := range allowed {
		if op.Tool != "" && op.Action != "" && op.Resource != "" {
			p.operations[op] = Allow
		}
	}
	return p
}

// NewApprovalPolicy allows the named tools and requires approval for the
// listed exact operations. Do not include an ASK tool in the broad allowlist.
func NewApprovalPolicy(allowed []string, ask ...Operation) *Policy {
	p := NewPolicy(allowed...)
	p.operations = make(map[Operation]Decision, len(ask))
	for _, op := range ask {
		if op.Tool != "" && op.Action != "" && op.Resource != "" {
			// An explicit ASK rule must not be bypassed by a broad allow.
			delete(p.allowed, op.Tool)
			p.operations[op] = Ask
		}
	}
	return p
}

func (p *Policy) Decide(name string) Decision {
	if p != nil {
		if _, ok := p.allowed[name]; ok {
			return Allow
		}
	}
	return Deny
}

func (p *Policy) HasResourceRules(name string) bool {
	if p != nil {
		for op := range p.operations {
			if op.Tool == name {
				return true
			}
		}
	}
	return false
}

func (p *Policy) DecideOperation(op Operation) Decision {
	if p.Decide(op.Tool) == Allow {
		return Allow
	}
	if p != nil {
		if decision, ok := p.operations[op]; ok {
			return decision
		}
	}
	return Deny
}
