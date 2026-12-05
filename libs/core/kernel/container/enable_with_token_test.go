package container_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

const (
	courierPlugin = "org.example.courier"
	courierToken  = "5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e5ca1ab1e"
)

// disabledCourier is an installation whose courier plugin is disabled: the settings file, the host that records
// the settings applied to the plugin, and the read of the settings of a plugin.
type disabledCourier struct {
	cfg               container.TestInstallation
	path              string
	host              *recordingHost
	getPluginSettings func(string) map[string]any
}

func openDisabledCourier(t *testing.T) disabledCourier {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "courier")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{
		"id": "` + courierPlugin + `",
		"name": "Courier",
		"version": "1.0.0",
		"targets": ["desktop.editor"],
		"settings": [{"key": "token", "type": "string", "title": "Token", "generate": "token"}]
	}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, []byte(`{"`+courierPlugin+`":{"enabled":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	pluginHost := pluginhost.Open(t, "desktop.editor", root)
	lent := container.AdaptTestPlugins(pluginHost.Management, pluginHost.Supervision)
	host := &recordingHost{apply: lent.Preferences.ApplySetting, PluginConfig: lent.Preferences.Configuration.PluginConfig}
	lent.Preferences.ApplySetting, lent.Preferences.Configuration.PluginConfig = host.applySetting, host
	cfg := container.NewTestInstallation(container.Config{Paths: container.Paths{SettingsPath: path}}, lent)
	selected, err := cfg.Settings()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.SetSettings(t, selected)
	t.Cleanup(func() { container.UnsubscribeHost(cfg) })
	if token, ok := pluginHost.Management.Settings.GetPluginSettings(courierPlugin)["token"]; ok {
		t.Fatalf("the disabled plugin holds the token %v after load", token)
	}
	return disabledCourier{cfg: cfg, path: path, host: host, getPluginSettings: pluginHost.Management.Settings.GetPluginSettings}
}

func readCourierToken(t *testing.T, path string) any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("numen.json is no object: %v\n%s", err, raw)
	}
	values, ok := file[courierPlugin].(map[string]any)
	if !ok {
		t.Fatalf("numen.json holds no settings of %s:\n%s", courierPlugin, raw)
	}
	return values["token"]
}

func TestEnablingAPluginTogetherWithATokenKeepsThePersonsToken(t *testing.T) {
	for name, write := range map[string]func(t *testing.T, cfg container.TestInstallation, path string){
		"one write of both settings": func(t *testing.T, cfg container.TestInstallation, _ string) {
			t.Helper()
			if err := container.GetSettingsWriter(cfg)([]settings.Setting{
				{Path: []string{courierPlugin, "enabled"}, JSON: `true`},
				{Path: []string{courierPlugin, "token"}, JSON: `"` + courierToken + `"`},
			}); err != nil {
				t.Fatal(err)
			}
		},
		"an edit of numen.json by hand": func(t *testing.T, _ container.TestInstallation, path string) {
			t.Helper()
			body := `{"` + courierPlugin + `":{"enabled":true,"token":"` + courierToken + `"}}`
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			courier := openDisabledCourier(t)
			cfg, path, host, getPluginSettings := courier.cfg, courier.path, courier.host, courier.getPluginSettings
			applied, stop := cfg.SubscribeAppliedPluginSettings()
			t.Cleanup(stop)

			write(t, cfg, path)
			<-applied

			want := []string{courierPlugin + ".token", courierPlugin + ".enabled"}
			if got := host.listUpdates(); !slices.Equal(got, want) {
				t.Errorf("applied settings = %v, want %v", got, want)
			}
			if got := readCourierToken(t, path); got != courierToken {
				t.Errorf("numen.json holds the token %#v, want the one the person set", got)
			}
			if got := getPluginSettings(courierPlugin)["token"]; got != courierToken {
				t.Errorf("the host holds the token %#v, want the one the person set", got)
			}
		})
	}
}
