// Package hostsettings keeps the settings the host sends to the plugin, for the requests that read
// them on other goroutines.
package hostsettings

import (
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-claude/backend/domain/settings"
)

// Store holds the settings in force; the zero value holds none.
type Store struct {
	mu     sync.RWMutex
	values settings.Values
}

// Apply takes the settings the host sends.
func (s *Store) Apply(sent map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = settings.Apply(s.values, sent)
}

// Get returns the values in force.
func (s *Store) Get() settings.Values {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values
}
