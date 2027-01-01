package plugin

import (
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
)

const (
	activationCall       = "call"
	activationBackground = "background"
)

// Requirements returns the first condition a backend requires that does not hold. A condition holds once it is set met.
type Requirements struct {
	mu         sync.RWMutex
	met        map[string]bool
	target     string
	conditions *when.Conditions
}

// NewRequirements creates the requirements with no condition met.
func NewRequirements(target string) *Requirements {
	return &Requirements{met: map[string]bool{}, target: target, conditions: when.NewActivationConditions()}
}

// SetMet sets whether the condition holds.
func (r *Requirements) SetMet(requirement string, met bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.met[requirement] = met
}

// GetUnmet returns the first condition the backend requires that does not hold, and "" where all hold or it requires none.
func (r *Requirements) GetUnmet(backend manifest.Backend, kind string) string {
	if len(backend.Requires) == 0 {
		return ""
	}
	if r == nil {
		return backend.Requires[0].Name
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, requirement := range backend.Requires {
		if !r.met[requirement.Name] && r.isRequired(requirement, kind) {
			return requirement.Name
		}
	}
	return ""
}

func (r *Requirements) isRequired(requirement manifest.BackendRequirement, kind string) bool {
	if requirement.When == "" {
		return true
	}
	condition, err := r.conditions.Parse(requirement.When)
	return err != nil || condition.EvaluateActivation(r.target, kind) != when.False
}

// IsMet reports whether the condition holds.
func (r *Requirements) IsMet(requirement string) bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.met[requirement]
}
