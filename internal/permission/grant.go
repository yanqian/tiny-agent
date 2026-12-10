package permission

import "sync"

// Scope controls lifetime, not the set of authorized arguments.
type Scope string

const (
	Once Scope = "once"
	Task Scope = "task"
	Run  Scope = "run"
)

func (s Scope) Valid() bool {
	return s == Once || s == Task || s == Run
}

// GrantKey deliberately uses the entire immutable raw argument string.
// Equivalent JSON with different formatting requires fresh approval.
type GrantKey struct {
	Operation Operation
	Arguments string
}

func (r ApprovalRequest) Key() GrantKey {
	return GrantKey{Operation: r.Operation, Arguments: r.Arguments}
}

// GrantStore belongs to one Runtime/run. Task transitions remove task grants;
// Close removes everything and prevents future use. Once is never retained:
// its approval is consumed by the current invocation at dispatch.
type GrantStore struct {
	mu      sync.Mutex
	grants  map[GrantKey]Scope
	epoch   uint64
	closed  bool
}

func (s *GrantStore) Allows(key GrantKey) bool {
	allowed, _ := s.Check(key)
	return allowed
}

// Check atomically admits an existing grant or captures the epoch for a new
// approval. A successful check is the grant-based admission boundary.
func (s *GrantStore) Check(key GrantKey) (bool, uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.grants[key]
	return !s.closed && ok, s.epoch
}

// RevokeAll removes reusable grants and invalidates approvals started in an
// earlier epoch. It cannot undo an already admitted handler invocation.
func (s *GrantStore) RevokeAll() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := len(s.grants)
	clear(s.grants)
	s.epoch++
	return count
}

// Authorize records only reusable grants. Once authorizes the caller's
// current stack invocation without creating transferable authorization.
func (s *GrantStore) Authorize(key GrantKey, scope Scope) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.authorize(key, scope)
}

// AuthorizeAt checks the approval epoch and consumes the response in the
// same critical section. A stale approval cannot recreate revoked grants.
func (s *GrantStore) AuthorizeAt(key GrantKey, scope Scope, epoch uint64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if epoch != s.epoch {
		return false
	}
	return s.authorize(key, scope)
}

func (s *GrantStore) authorize(key GrantKey, scope Scope) bool {
	if s.closed || !scope.Valid() || key.Operation.Tool == "" ||
		key.Operation.Action == "" || key.Operation.Resource == "" || key.Arguments == "" {
		return false
	}
	if scope == Once {
		return true
	}
	if s.grants == nil {
		s.grants = make(map[GrantKey]Scope)
	}
	// Do not shorten a previously approved run grant.
	if s.grants[key] != Run {
		s.grants[key] = scope
	}
	return true
}

func (s *GrantStore) EndTask() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, scope := range s.grants {
		if scope == Task {
			delete(s.grants, key)
		}
	}
}

func (s *GrantStore) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	clear(s.grants)
}
