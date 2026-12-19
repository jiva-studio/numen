package container_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

const embedderPlugin = "org.example.embedder"

// openBusyEmbedder is an installation whose embedder plugin takes its texts from a local model, and whose host does
// not get to apply a setting change until the test ends, as a host still stopping the plugin for the change before.
func openBusyEmbedder(t *testing.T) container.TestInstallation {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "embedder")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "` + embedderPlugin + `",
		"name": "Embedder",
		"version": "1.0.0",
		"targets": ["desktop.notes"],
		"settings": [
			{"key": "source", "type": "enum", "title": "Source", "default": "local", "options": [
				{"value": "local", "title": "Local model"},
				{"value": "connection", "title": "Connection"}
			]},
			{"key": "model", "type": "string", "title": "Model", "default": "small", "when": {"setting": "source", "is": ["local"]}},
			{"key": "address", "type": "string", "title": "Address", "when": {"setting": "source", "is": ["connection"]}}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, []byte(`{"`+embedderPlugin+`":{"source":"local"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	pluginHost := pluginhost.Open(t, "desktop.notes", root)
	lent := container.AdaptTestPlugins(pluginHost.Management, pluginHost.Supervision)
	released := make(chan struct{})
	apply := lent.Preferences.ApplySetting
	lent.Preferences.ApplySetting = func(ctx context.Context, pluginID, key string, value any) error {
		<-released
		return apply(ctx, pluginID, key, value)
	}
	cfg := container.NewTestInstallation(container.Config{Paths: container.Paths{SettingsPath: path}}, lent)
	selected, err := cfg.Settings()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.SetSettings(t, selected)
	t.Cleanup(func() { container.UnsubscribeHost(cfg) })
	t.Cleanup(func() { close(released) })
	return cfg
}

func findSetting(t *testing.T, infos []plugindomain.Info, pluginID, key string) plugindomain.Setting {
	t.Helper()
	for _, info := range infos {
		if info.ID != pluginID {
			continue
		}
		for _, one := range info.Settings {
			if one.Key == key {
				return one
			}
		}
	}
	t.Fatalf("the settings name no setting %s of %s", key, pluginID)
	return plugindomain.Setting{}
}

// The settings page reads the settings again on each change and shows the source and the settings under it from the
// plugins of the answer. Those stand for the version the answer carries, even while the host is still applying the
// change: otherwise the page shows the source before the change, with the settings of that source, and keeps it.
func TestGetSettingsAnswersThePluginsAsTheFileStandsBeforeTheHostAppliesIt(t *testing.T) {
	cfg := openBusyEmbedder(t)

	if err := container.GetSettingsWriter(cfg)([]settings.Setting{
		{Path: []string{embedderPlugin, "source"}, JSON: `"connection"`},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := cfg.OpenGetSettings().Execute()
	if err != nil {
		t.Fatal(err)
	}

	if source := findSetting(t, got.Plugins, embedderPlugin, "source"); source.ValueJSON != `"connection"` {
		t.Errorf("the source is %s, want the connection the file holds", source.ValueJSON)
	}
	if address := findSetting(t, got.Plugins, embedderPlugin, "address"); !address.IsShown {
		t.Error("the address of the connection is hidden")
	}
	if model := findSetting(t, got.Plugins, embedderPlugin, "model"); model.IsShown {
		t.Error("the model of the local source is shown")
	}
}
