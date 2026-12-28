package settings_test

import (
	"maps"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func createSpeechChoice() settings.ProviderSettings {
	return settings.ProviderSettings{"speech": {"provider": "org.example.heron", "language": "ru"}}
}

func TestTheProviderIsTheOneChosenForTheContractOfTheOperation(t *testing.T) {
	chosen := createSpeechChoice()

	if got := chosen.GetProvider("speech.dictate"); got != "org.example.heron" {
		t.Errorf("the provider of speech.dictate is %q, want the plugin chosen for speech", got)
	}
	if got := chosen.GetProvider("llm.complete"); got != "" {
		t.Errorf("the provider of llm.complete is %q, want none", got)
	}
}

func TestAPluginIsGivenTheSettingsOfTheContractsItServes(t *testing.T) {
	chosen := createSpeechChoice()

	served := chosen.GetPluginValues([]string{"connections.detected", "speech.dictate"})
	if want := map[string]any{"app.speech.provider": "org.example.heron", "app.speech.language": "ru"}; !maps.Equal(served, want) {
		t.Errorf("a plugin that serves speech.dictate is given %v, want %v", served, want)
	}
	if other := chosen.GetPluginValues([]string{"llm.complete"}); len(other) != 0 {
		t.Errorf("a plugin that serves llm.complete is given %v, want nothing", other)
	}
}
