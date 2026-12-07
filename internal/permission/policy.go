package permission

// Decision is a deterministic authorization outcome, not model advice.
type Decision string

const (
	Allow Decision = "ALLOW"
	Deny  Decision = "DENY"
)

// Policy is an immutable, tool-name allowlist for the initial experiment.
// Unlisted tools are denied. Arguments and resource scopes come later.
type Policy struct {
	allowed map[string]struct{}
}

func NewPolicy(allowed ...string) *Policy {
	p := &Policy{allowed: make(map[string]struct{}, len(allowed))}
	for _, name := range allowed {
		p.allowed[name] = struct{}{}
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
