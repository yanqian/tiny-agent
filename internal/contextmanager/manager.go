package contextmanager

import (
	"errors"
	"fmt"

	"tiny-agent/internal/llm"
)

var ErrBudget = errors.New("estimated context budget exceeded")

type Manager struct {
	InputBudget int
	Estimator   llm.TokenEstimator
}

// Build retains all user instructions and the longest fitting contiguous suffix
// encountered by walking backward through complete groups. It never mutates
// history. The budget applies to estimates, not provider-reported token counts.
func (m Manager) Build(history []llm.Message, tools []llm.Tool) ([]llm.Message, error) {
	if m.InputBudget <= 0 || m.Estimator == nil {
		return nil, errors.New("positive input budget and estimator required")
	}
	groups, err := Groups(history)
	if err != nil {
		return nil, err
	}
	pinned := selectHistory(history, len(history))
	fixed, err := m.estimate(pinned, tools)
	if err != nil {
		return nil, err
	}
	if fixed > m.InputBudget {
		return nil, fmt.Errorf("%w: fixed input %d > %d", ErrBudget, fixed, m.InputBudget)
	}
	selected := pinned
	// Preserve all messages when they fit, including superseded answers.
	full := append([]llm.Message(nil), history...)
	count, err := m.estimate(full, tools)
	if err != nil {
		return nil, err
	}
	if count <= m.InputBudget {
		return full, nil
	}
	for i := len(groups) - 1; i >= 0; i-- {
		candidate := selectHistory(history, groups[i].Start)
		count, err := m.estimate(candidate, tools)
		if err != nil {
			return nil, err
		}
		if count > m.InputBudget {
			if i == len(groups)-1 {
				return nil, fmt.Errorf("%w: fixed input plus latest group %d > %d", ErrBudget, count, m.InputBudget)
			}
			break
		}
		selected = candidate
	}
	return selected, nil
}

func (m Manager) estimate(messages []llm.Message, tools []llm.Tool) (int, error) {
	count, err := m.Estimator.Estimate(messages, tools)
	if err != nil {
		return 0, fmt.Errorf("estimate context: %w", err)
	}
	if count < 0 {
		return 0, errors.New("negative context estimate")
	}
	return count, nil
}
