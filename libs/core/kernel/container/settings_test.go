package container

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	machinedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

func writeSettings(t *testing.T, output string) (TestInstallation, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, []byte(output), 0o600); err != nil {
		t.Fatal(err)
	}
	return NewTestInstallation(Config{Paths: Paths{SettingsPath: path}}, nil), path
}

// What the window is given is every setting, so a setting the file leaves out
// is read out as what this installation is doing about it.
func TestTheSettingsReadOutHoldWhatTheFilePreservesOut(t *testing.T) {
	t.Parallel()
	cfg, path := writeSettings(t, `{"app": {"appearance": {"theme": "mine:sea"}}}`)

	store := settingswiring.CreateSettingsStore(cfg.buildSettingsWiring())
	snapshot, err := store.ReadJSON()
	response, pathErr := store.GetPath()
	content := snapshot.Content
	if err != nil || pathErr != nil {
		t.Fatal(err, pathErr)
	}
	if response != path {
		t.Errorf("the settings stand at %q, not %q", response, path)
	}

	var target settings.File
	if err := json.Unmarshal([]byte(content), &target); err != nil {
		t.Fatal(err)
	}
	if target.Appearance.Theme != "mine:sea" {
		t.Errorf("the theme reads %q", target.Appearance.Theme)
	}
	if target.Appearance.Mode != theme.SchemeSystem {
		t.Errorf("the mode reads %q", target.Appearance.Mode)
	}
}

// Several settings are written together.
func TestSettingsSavedTogetherAllArrive(t *testing.T) {
	t.Parallel()
	cfg, path := writeSettings(t, `{}`)

	err := settingswiring.GetSettingsWriter(cfg.buildSettingsWiring())([]settingsdomain.Setting{
		{Path: []string{"app", "appearance", "mode"}, JSON: `"dark"`},
		{Path: []string{"app", "naming", "syncTitleAndFilename"}, JSON: `false`},
	})
	if err != nil {
		t.Fatal(err)
	}

	target, err := settingsGetSettingsAt(cfg.buildSettingsWiring(), path)
	if err != nil {
		t.Fatal(err)
	}
	if target.Appearance.Mode != "dark" || target.Sync() {
		t.Errorf("the settings read %+v and %+v", target.Appearance, target.Sections)
	}
}

func TestASettingsFileThatIsNotReadableIsRefused(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	cfg, _ := writeSettings(t, `{"app": {"appearance": `)

	target, why := cfg.Settings()
	if why == nil {
		t.Fatal("no reason")
	}
	if !reflect.DeepEqual(target, settings.File{}) {
		t.Errorf("got settings: %+v", target)
	}
}

// profileHost records the profiles the container gives the plugin host.
type profileHost struct {
	settingsusecase.PluginConfig
	profiles []string
}

func (p *profileHost) SetPerformance(_ context.Context, performance plugindomain.Performance) {
	p.profiles = append(p.profiles, performance.Profile)
}

func TestWritingAnotherSettingSendsNoProfile(t *testing.T) {
	t.Parallel()
	cfg, _ := writeSettings(t, `{}`)
	host := &profileHost{}
	cfg.TestPlugins = &TestPlugins{Preferences: &PluginPreferences{configuration: pluginConfiguration{PluginConfig: host}}}

	err := settingswiring.GetSettingsWriter(cfg.buildSettingsWiring())([]settingsdomain.Setting{{Path: []string{"app", "appearance", "mode"}, JSON: `"dark"`}})
	if err != nil {
		t.Fatal(err)
	}
	if len(host.profiles) != 0 {
		t.Errorf("profiles sent to the host = %v, want none", host.profiles)
	}
}

// A configuration copied before the settings were applied keeps the plan it had.
func TestApplySettingsKeepsTheOriginalConfiguration(t *testing.T) {
	t.Parallel()
	response := DefaultSettings()
	response.Performance = settings.Performance{Profile: machinedomain.ProfileEco}
	before := NewTestInstallation(Config{}, nil)

	after := before.SetSettings(t, response)

	if got := after.GetMachine().ResolvedCompute; got.Workers != 1 || got.Profile != machinedomain.ProfileEco {
		t.Fatalf("the applied configuration plans %+v", got)
	}
	if got := before.GetMachine().ResolvedCompute; got.Workers != 0 || got.Profile != "" {
		t.Errorf("the configuration the call was made on changed to %+v", got)
	}
}
