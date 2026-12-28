package settings_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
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
	return settings.NewStore(settings.NewFiles(), func() (string, error) { return path, nil }, nil, nil)
}

func TestSpeechIsRecognizedOnThisDeviceUntilThePersonChoosesOtherwise(t *testing.T) {
	providers, err := openSpeechStore(t, "").ReadProviderSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got := providers.GetProvider("speech.dictate"); got != "md.numen.engines.speech" {
		t.Errorf("the provider is %q, want the one of this device", got)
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
	store := openSpeechStore(t, `{"app":{"speech":{"provider":"md.numen.compute","language":"ru"}}}`)

	read, err := store.ReadHostSettings()
	if err != nil {
		t.Fatal(err)
	}
	if speech := read.Providers["speech"]; speech["provider"] != "md.numen.compute" || speech["language"] != "ru" {
		t.Errorf("the host is given %v", speech)
	}
}

func TestALanguageTheApplicationDoesNotKnowIsLeftOutWithANotice(t *testing.T) {
	store := openSpeechStore(t, `{"app":{"speech":{"language":"auto"}}}`)

	read, err := store.ReadHostSettings()
	if err != nil {
		t.Fatal(err)
	}
	if language, isSet := read.Providers["speech"]["language"]; isSet {
		t.Errorf("the language is %v", language)
	}
	if !strings.Contains(strings.Join(read.Notices, "\n"), "app.speech.language") {
		t.Errorf("the notices are %q", read.Notices)
	}
}
