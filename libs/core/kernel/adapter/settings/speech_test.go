package settings_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	domainsettings "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func openSpeechStore(t *testing.T, body string) *settings.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "numen.json")
	if body != "" {
		path = write(t, body)
	}
	files := settings.NewFiles()
	files.SetDefaults(map[string]string{"speech.provider": "org.example.kite", "speech.unknown": "x"})
	return settings.NewStore(files, func() (string, error) { return path, nil }, nil, nil)
}

func TestTheProviderIsTheDefaultOfTheApplicationUntilThePersonChooses(t *testing.T) {
	providers, err := openSpeechStore(t, "").ReadProviderSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got := providers.GetProvider("speech.dictate"); got != "org.example.kite" {
		t.Errorf("the provider is %q, want the default", got)
	}
	if language, isSet := providers["speech"]["language"]; isSet {
		t.Errorf("the language is %v before anyone wrote it", language)
	}
}

func TestTheLanguageStaysAbsentFromAFileThatNeverHadOne(t *testing.T) {
	store := openSpeechStore(t, `{"app":{"appearance":{"mode":"dark"}}}`)
	if err := store.Write([]domainsettings.Setting{{Path: []string{"app", "appearance", "mode"}, JSON: `"light"`}}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := store.ReadJSON()
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		App struct {
			Speech map[string]any `json:"speech"`
		} `json:"app"`
	}
	if err := json.Unmarshal([]byte(snapshot.Content), &file); err != nil {
		t.Fatal(err)
	}
	if value, isThere := file.App.Speech["language"]; isThere {
		t.Errorf("the file gives the language %v", value)
	}
}

func TestTheHostIsGivenTheSpeechSettingsOfTheFile(t *testing.T) {
	store := openSpeechStore(t, `{"app":{"speech":{"provider":"org.example.ibis","language":"ru"}}}`)

	read, err := store.ReadHostSettings()
	if err != nil {
		t.Fatal(err)
	}
	if speech := read.Providers["speech"]; speech["provider"] != "org.example.ibis" || speech["language"] != "ru" {
		t.Errorf("the host is given %v", speech)
	}
}
