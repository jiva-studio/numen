package container

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

const (
	ibisPlugin = "org.example.ibis"
	kitePlugin = "org.example.kite"
)

func buildSpeechManifest(id, title, languages string) string {
	return `{
		"id": "` + id + `", "name": "Birds", "version": "1.0.0", "protocol": 1,
		"capabilities": ["tools"], "targets": ["desktop.notes"], "backend": {"entrypoint": "bin/x"},
		"contributes": {
			"operations": [{"name": "speech.dictate", "title": "dictate speech"}],
			"connectionTypes": [{"id": "voice", "title": "` + title + `", "operations": ["speech.dictate"], "languages": [` + languages + `], "fields": []}]
		}
	}`
}

func openSpeechInstallation(t *testing.T, defaultProvider, settings string) TestInstallation {
	t.Helper()
	plugins := t.TempDir()
	path := filepath.Join(t.TempDir(), "numen.json")
	for file, content := range map[string]string{
		filepath.Join(plugins, "ibis", "manifest.json"): buildSpeechManifest(ibisPlugin, "Ibis voice", `"de", "en", "ru"`),
		filepath.Join(plugins, "kite", "manifest.json"): buildSpeechManifest(kitePlugin, "Kite voice", `"en", "pt-BR", "ru"`),
		filepath.Join(plugins, "rows", "manifest.json"): rowsManifest,
		path: settings,
	} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	installation := NewTestInstallation(Config{Paths: Paths{SettingsPath: path}}, newPluginHost(t, "desktop.notes", plugins))
	SetSettingDefaults(installation.Resources, map[string]string{"speech.provider": defaultProvider})
	return installation
}

func getAppSetting(t *testing.T, installation TestInstallation, key string) plugin.Setting {
	t.Helper()
	got, err := installation.OpenGetSettings().Execute()
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(got.App, func(one plugin.Setting) bool { return one.Key == key })
	if index < 0 {
		t.Fatalf("the application has no setting %s", key)
	}
	return got.App[index]
}

func listOptions(setting plugin.Setting) []string {
	var options []string
	for _, one := range setting.ActiveOptions {
		options = append(options, one.Value+"="+one.Title)
	}
	return options
}

func TestSpeechIsOfferedWithTheInstalledPluginsThatRecognizeItAndTheirLanguages(t *testing.T) {
	t.Parallel()
	installation := openSpeechInstallation(t, kitePlugin, `{}`)

	if got, want := listOptions(getAppSetting(t, installation, "speech.provider")), []string{ibisPlugin + "=Ibis voice", kitePlugin + "=Kite voice"}; !slices.Equal(got, want) {
		t.Errorf("the plugins offered are %v, want %v", got, want)
	}
	want := []string{"pt-BR=Brazilian Portuguese", "en=English", "de=German", "ru=Russian"}
	if got := listOptions(getAppSetting(t, installation, "speech.language")); !slices.Equal(got, want) {
		t.Errorf("the languages offered are %v, want %v", got, want)
	}
}

func TestTheProviderInForceIsTheChosenOneOrTheDefaultOfTheApplication(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct{ defaultProvider, settings, want string }{
		"no choice":                             {kitePlugin, `{}`, kitePlugin},
		"a choice":                              {kitePlugin, `{"app":{"speech":{"provider":"` + ibisPlugin + `"}}}`, ibisPlugin},
		"a plugin that is not installed":        {kitePlugin, `{"app":{"speech":{"provider":"org.example.gone"}}}`, kitePlugin},
		"a plugin that recognizes no speech":    {kitePlugin, `{"app":{"speech":{"provider":"` + rowsPlugin + `"}}}`, kitePlugin},
		"no choice and no default":              {"", `{}`, ""},
		"no choice, and the default is gone":     {"org.example.gone", `{}`, ibisPlugin},
		"a choice, and the default is gone":      {"org.example.gone", `{"app":{"speech":{"provider":"` + kitePlugin + `"}}}`, kitePlugin},
		"a plugin and the default are gone":      {"org.example.gone", `{"app":{"speech":{"provider":"org.example.far"}}}`, ibisPlugin},
		"a plugin that is gone, and no default": {"", `{"app":{"speech":{"provider":"org.example.gone"}}}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			installation := openSpeechInstallation(t, one.defaultProvider, one.settings)

			got, err := settingswiring.GetProviderReader(installation.buildSettingsWiring())("speech.dictate")

			if err != nil || got != one.want {
				t.Errorf("the provider is %q (%v), want %q", got, err, one.want)
			}
		})
	}
}

func TestAnUndeclaredLanguageIsRefused(t *testing.T) {
	t.Parallel()
	installation := openSpeechInstallation(t, kitePlugin, `{}`)

	err := GetSettingsWriter(installation)([]settingsdomain.Setting{{Path: []string{"app", "speech", "language"}, JSON: `"ja"`}})

	if err == nil {
		t.Error("a language no plugin declares was written")
	}
}
