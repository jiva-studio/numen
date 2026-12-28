package hostsettings_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/hostsettings"
)

func TestApplyReplacesBothAddresses(t *testing.T) {
	var store hostsettings.Store
	store.Apply(map[string]string{hostsettings.SettingServer: "https://compute.example.org", hostsettings.SettingSignInServer: "https://sync.example.org"})

	store.Apply(map[string]string{hostsettings.SettingServer: "http://127.0.0.1:8443"})

	if store.GetServer() != "http://127.0.0.1:8443" || store.GetSignInServer() != "" {
		t.Errorf("addresses %q and %q, want only the server the host sent last", store.GetServer(), store.GetSignInServer())
	}
}

func TestRecordingsAreTranscribedAutomaticallyOnlyWhileComputeIsChosen(t *testing.T) {
	for _, one := range []struct {
		provider, automatic string
		want                bool
	}{
		{"md.numen.compute", "true", true},
		{"md.numen.compute", "false", false},
		{"org.example.heron", "true", false},
		{"", "true", false},
	} {
		var store hostsettings.Store
		store.Apply(map[string]string{hostsettings.SettingSpeechProvider: one.provider, hostsettings.SettingAutomatic: one.automatic})

		if got := store.IsTranscriptionAutomatic(); got != one.want {
			t.Errorf("with the provider %q and the setting %s: %t, want %t", one.provider, one.automatic, got, one.want)
		}
	}
}

func TestTheLanguageIsEnglishUntilTheHostSendsOne(t *testing.T) {
	var store hostsettings.Store
	if got := store.GetLanguage(); got != "en" {
		t.Errorf("language = %q, want en", got)
	}

	store.Apply(map[string]string{hostsettings.SettingSpeechLanguage: "ru"})

	if got := store.GetLanguage(); got != "ru" {
		t.Errorf("language = %q, want ru", got)
	}
}
