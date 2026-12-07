package permission

// Decision is a deterministic authorization outcome, not model advice.
type Decision string

const (
	Allow Decision = "ALLOW"
	Deny  Decision = "DENY"
)

// Operation identifies an action on an exact resource. Trusted tool code
// derives it from the call arguments, not from model-supplied permission claims.
type Operation struct {
	Tool     string
	Action   string
	Resource string
}

// Policy is an immutable allowlist. Whole-tool grants and exact operation
// grants are alternatives; an unlisted operation is denied.
type Policy struct {
	allowed    map[string]struct{}
	operations map[Operation]struct{}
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
	p := &Policy{operations: make(map[Operation]struct{}, len(allowed))}
	for _, op := range allowed {
		if op.Tool != "" && op.Action != "" && op.Resource != "" {
			p.operations[op] = struct{}{}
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
		if _, ok := p.operations[op]; ok {
			return Allow
		}
	}
	return Deny
}
