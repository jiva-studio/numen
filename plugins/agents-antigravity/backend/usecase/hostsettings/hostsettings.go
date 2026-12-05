// Package hostsettings keeps the settings the host sends to the plugin, for the requests that read
// them on other goroutines.
package hostsettings

import (
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/domain/settings"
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

// ExecutablePath returns the program the person set, or empty.
func (s *Store) ExecutablePath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values.ExecutablePath
}

// RequestTimeout returns how long a request of a connection may take, or zero when the setting holds no valid value.
func (s *Store) RequestTimeout() time.Duration {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values.RequestTimeout
}
