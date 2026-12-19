// Package hostsettings keeps the settings the host sends to the plugin, for the calls that read them on other
// goroutines.
package hostsettings

import (
	"sync"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
)

const (
	// SettingServer is the setting of the address of the Compute server.
	SettingServer = "server"
	// SettingSignInServer is the setting of the address of the server this device signs in to.
	SettingSignInServer = "signInServer"
	// SettingOfferTranscriptionToAgent lists transcript_create for the agent while "true"; the manifest has it off.
	SettingOfferTranscriptionToAgent = "offerTranscriptionToAgent"
)

// Store holds the settings in force; the zero value holds none.
type Store struct {
	mu                     sync.RWMutex
	server                 string
	signInAt               string
	isTranscriptionOffered bool
}

// Apply takes the settings the host sends.
func (s *Store) Apply(sent map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.server, s.signInAt = sent[SettingServer], sent[SettingSignInServer]
	s.isTranscriptionOffered = sent[SettingOfferTranscriptionToAgent] == "true"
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

// GetAddresses returns both addresses at once, as one session is opened for them.
func (s *Store) GetAddresses() session.Addresses {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return session.Addresses{Server: s.server, SignInServer: s.signInAt}
}

// IsTranscriptionOffered reports whether the agent is offered the transcription of recordings.
func (s *Store) IsTranscriptionOffered() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isTranscriptionOffered
}
