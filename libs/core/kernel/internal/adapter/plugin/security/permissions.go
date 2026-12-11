package security

import (
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// Permissions is the security permissions the manifest of a plugin declares.
type Permissions struct {
	mu      sync.Mutex
	granted []string
}

// NewPermissions returns the permissions of a plugin that holds none.
func NewPermissions() Permissions {
	return Permissions{}
}

// Set stores the security permissions declared by the plugin.
func (p *Permissions) Set(permissions []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.granted = slices.Clone(permissions)
}

// Has reports whether the plugin holds the given permission.
func (p *Permissions) Has(permission string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Contains(p.granted, permission)
}

// Check returns an error if the plugin lacks the requested permission.
func (p *Permissions) Check(permission string) error {
	if !p.Has(permission) {
		return plugin.ErrPermissionDenied
	}
	return nil
}
