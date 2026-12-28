package container_test

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	windowsettings "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
)

func writeLocalePlugin(t *testing.T, root, folder, id string, locales map[string]string) {
	t.Helper()
	files := map[string]string{
		"manifest.json": `{"id": "` + id + `", "name": "Garden", "version": "1.0.0", "targets": ["desktop.notes"]}`,
	}
	for language, text := range locales {
		files[filepath.Join("locales", language+".json")] = text
	}
	for name, text := range files {
		path := filepath.Join(root, folder, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func readPluginsOfSettings(t *testing.T, root, settingsJSON string) map[string]*v1.PluginInfo {
	t.Helper()
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, []byte(settingsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	host := pluginhost.Open(t, "desktop.notes", root)
	cfg := container.NewTestInstallation(
		container.Config{Paths: container.Paths{SettingsPath: path}},
		container.AdaptTestPlugins(host.Management, host.Supervision),
	)
	selected, err := cfg.Settings()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.SetSettings(t, selected)
	t.Cleanup(func() { container.UnsubscribeHost(cfg) })
	if host.Management.Registry.IsPluginEnabled("org.example.disabled") {
		t.Fatal("the plugin the settings disable is enabled")
	}

	values := windowsettings.NewValues(cfg.OpenGetSettings(), nil, nil)
	answer, err := values.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	plugins := make(map[string]*v1.PluginInfo)
	for _, one := range answer.Msg.GetPlugins() {
		plugins[one.GetId()] = one
	}
	return plugins
}

func TestGetSettingsHoldsTheLocaleFilesOfEachPluginAsTheyAreOnDisk(t *testing.T) {
	t.Parallel()
	enabled := map[string]string{
		"en": "{\n  \"beds.title\": \"Beds\"\n}\n",
		"ru": "{\n  \"beds.title\": \"Грядки\"\n}\n",
	}
	disabled := map[string]string{"ru": `{"manifest.description": "Сад"}`}
	root := t.TempDir()
	writeLocalePlugin(t, root, "enabled", "org.example.enabled", enabled)
	writeLocalePlugin(t, root, "disabled", "org.example.disabled", disabled)
	writeLocalePlugin(t, root, "plain", "org.example.plain", nil)

	plugins := readPluginsOfSettings(t, root, `{"org.example.disabled":{"enabled":false}}`)

	for id, want := range map[string]map[string]string{
		"org.example.enabled":  enabled,
		"org.example.disabled": disabled,
		"org.example.plain":    nil,
	} {
		info, isListed := plugins[id]
		if !isListed {
			t.Errorf("the settings list no plugin %s", id)
			continue
		}
		if got := info.GetLocales(); !maps.Equal(got, want) {
			t.Errorf("the locales of %s are %q, want %q", id, got, want)
		}
	}
}
