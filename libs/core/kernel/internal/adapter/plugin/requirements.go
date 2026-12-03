	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, requirement := range backend.Requires {
		if !r.met[requirement] {	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, requirement := range backend.Requires {
		if !r.met[requirement] {package plugin

import (
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Requirements returns the first condition a backend requires that does not hold. A condition holds once it is set met.
type Requirements struct {
	mu  sync.RWMutex
	met map[string]bool
}

// NewRequirements creates the requirements with no condition met.
func NewRequirements() *Requirements { return &Requirements{met: map[string]bool{}} }

// SetMet sets whether the condition holds.
func (r *Requirements) SetMet(requirement string, met bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.met[requirement] = met
}

// GetUnmet returns the first condition the backend requires that does not hold, and "" where all hold or it requires none.
func (r *Requirements) GetUnmet(backend manifest.Backend) string {
	if len(backend.Requires) == 0 {
		return ""
	}
	if r == nil {
		return backend.Requires[0]
	}
	r.mu.RLock()
	source := r.source
	r.mu.RUnlock()
	for _, requirement := range backend.Requires {
		if source == nil || !source.IsRequirementMet(ctx, requirement) {
			return requirement
		}
	}
	return ""
}
