// Package hostsettings keeps the settings the host sends to the plugin, for the calls that read them on other
// goroutines.
package hostsettings

import (
	"cmp"
	"sync"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
)

const (
	// SettingServer is the setting of the address of the Compute server.
	SettingServer = "server"
	// SettingSignInServer is the setting of the address of the server this device signs in to.
	SettingSignInServer = "signInServer"
	// SettingAutomatic is the setting that turns on Transcribe automatically.
	SettingAutomatic = "transcribeAutomatically"
	// SettingSpeechProvider is the setting of the application that names the plugin that recognizes speech.
	SettingSpeechProvider = "app.speech.provider"
	// SettingSpeechLanguage is the setting of the application of the language of the speech, a BCP-47 tag.
	SettingSpeechLanguage = "app.speech.language"

	pluginID        = "md.numen.compute"
	defaultLanguage = "en"
)

// Store holds the settings in force; the zero value holds none.
type Store struct {
	mu          sync.RWMutex
	server      string
	signInAt    string
	language    string
	isChosen    bool
	isAutomatic bool
}

// Apply takes the settings the host sends.
func (s *Store) Apply(sent map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.server, s.signInAt = sent[SettingServer], sent[SettingSignInServer]
	s.language = sent[SettingSpeechLanguage]
	s.isChosen = sent[SettingSpeechProvider] == pluginID
	s.isAutomatic = sent[SettingAutomatic] == "true"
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

// GetLanguage returns the language of the speech, English where the host sent none.
func (s *Store) GetLanguage() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cmp.Or(s.language, defaultLanguage)
}

// IsChosenForSpeech reports whether the person chose Numen Compute to recognize speech.
func (s *Store) IsChosenForSpeech() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isChosen
}

// IsTranscriptionAutomatic reports whether Numen Compute transcribes the recordings of the vault on its own: Transcribe
// automatically is on and the person chose Numen Compute to recognize speech.
func (s *Store) IsTranscriptionAutomatic() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isChosen && s.isAutomatic
}
