// Package hostsettings keeps the settings the host configured the plugin with.
package hostsettings

import (
	"cmp"
	"sync"
)

// PluginID is the identity the manifest gives the plugin.
const PluginID = "md.numen.engines.speech"

const (
	// SettingAutomatic is the setting that turns on Transcribe automatically.
	SettingAutomatic = "transcribeAutomatically"
	// SettingProvider is the setting of the application that names the plugin that recognizes speech.
	SettingProvider = "app.speech.provider"
	// SettingLanguage is the setting of the application of the language of the speech, a BCP-47 tag.
	SettingLanguage = "app.speech.language"
)

const defaultLanguage = "en"

// Store holds the settings in force. The zero value holds none.
type Store struct {
	mu          sync.RWMutex
	language    string
	isChosen    bool
	isAutomatic bool
}

// Apply takes the settings the host sends.
func (s *Store) Apply(sent map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.language = sent[SettingLanguage]
	s.isChosen = sent[SettingProvider] == PluginID
	s.isAutomatic = sent[SettingAutomatic] == "true"
}

// GetLanguage returns the tag of the language of the speech, English where the host sent none.
func (s *Store) GetLanguage() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cmp.Or(s.language, defaultLanguage)
}

// IsChosen reports whether the person chose this plugin to recognize speech.
func (s *Store) IsChosen() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isChosen
}

// IsAutomatic reports whether the plugin transcribes the recordings of the vault on its own: Transcribe automatically
// is on and the plugin is chosen.
func (s *Store) IsAutomatic() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.isChosen && s.isAutomatic
}
