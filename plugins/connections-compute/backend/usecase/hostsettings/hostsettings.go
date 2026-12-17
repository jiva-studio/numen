// Package hostsettings keeps the server addresses the host sends to the plugin, for the calls that read them on
// other goroutines.
package hostsettings

import "sync"

const (
	// SettingServer is the setting of the address of the Compute server.
	SettingServer = "server"
	// SettingSignInServer is the setting of the address of the server this device signs in to.
	SettingSignInServer = "signInServer"
)

// Store holds the addresses in force; the zero value holds none.
type Store struct {
	mu       sync.RWMutex
	server   string
	signInAt string
}

// Apply takes the settings the host sends.
func (s *Store) Apply(sent map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.server, s.signInAt = sent[SettingServer], sent[SettingSignInServer]
}

// GetServer returns the address of the Compute server.
func (s *Store) GetServer() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.server
}

// GetSignInServer returns the address of the server this device signs in to.
func (s *Store) GetSignInServer() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.signInAt
}
