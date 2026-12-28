package hostsettings_test

import (
	"encoding/json"
	"testing"

	enginesspeech "github.com/jiva-studio/numen/plugins/engines-speech"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/hostsettings"
)

func TestTheAutomaticTranscriptionNeedsTheSettingAndTheChoiceOfThisPlugin(t *testing.T) {
	for _, one := range []struct {
		provider, automatic   string
		isChosen, isAutomatic bool
	}{
		{hostsettings.PluginID, "true", true, true},
		{hostsettings.PluginID, "false", true, false},
		{"org.example.other", "true", false, false},
		{"", "true", false, false},
	} {
		store := &hostsettings.Store{}
		store.Apply(map[string]string{
			hostsettings.SettingProvider: one.provider, hostsettings.SettingAutomatic: one.automatic, hostsettings.SettingLanguage: "ru",
		})
		if store.IsChosen() != one.isChosen || store.IsAutomatic() != one.isAutomatic || store.GetLanguage() != "ru" {
			t.Errorf("with %+v the store holds chosen %v, automatic %v, language %q", one, store.IsChosen(), store.IsAutomatic(), store.GetLanguage())
		}
	}
}

func TestTheLanguageIsEnglishUntilOneIsSet(t *testing.T) {
	store := &hostsettings.Store{}
	store.Apply(map[string]string{hostsettings.SettingProvider: hostsettings.PluginID})
	if got := store.GetLanguage(); got != "en" {
		t.Errorf("the language is %q, want en", got)
	}
}

func TestThePluginIDIsThatOfTheManifest(t *testing.T) {
	var declared struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(enginesspeech.Manifest, &declared); err != nil || declared.ID != hostsettings.PluginID {
		t.Errorf("the manifest names %q (%v), want %q", declared.ID, err, hostsettings.PluginID)
	}
}
