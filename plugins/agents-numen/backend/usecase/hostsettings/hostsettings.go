// Package hostsettings keeps the settings the host sends to the plugin, for readers and writers on
// different goroutines.
package hostsettings

import (
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-numen/backend/domain/settings"
)

// Store keeps the current settings. The zero value is ready.
type Store struct {
	mu      sync.Mutex
	current settings.Settings
}

// Get returns the current settings.
func (s *Store) Get() settings.Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

// Configure applies the limits of a task. A setting absent from the values keeps its current value.
func (s *Store) Configure(values map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = settings.Apply(s.current, values)
}
