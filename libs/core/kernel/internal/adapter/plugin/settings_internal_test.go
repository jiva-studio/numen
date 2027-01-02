package plugin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestSettingRollbackPreservesSubsequentChanges(t *testing.T) {
	values := NewSettingValues()
	values.replace("reader", "key", "original")
	previous, hadPrevious := values.replace("reader", "key", "temporary")
	values.restore("reader", "key", previous, hadPrevious)
	values.forget("reader", "key", "temporary")
	if got := values.get("reader")["key"]; got != "original" {
		t.Errorf("value = %v, want the original", got)
	}
	values.forget("reader", "key", "original")
	values.restore("reader", "other", "value", false)
	values.restore("missing", "key", "value", true)
	values.forget("missing", "key", "value")
	if len(values.get("reader")) != 0 || values.get("missing") != nil {
		t.Error("rollback created new values")
	}
}

func TestSettingFillReplacesOnlyEmptyValues(t *testing.T) {
	values := NewSettingValues()
	for _, empty := range []any{nil, ""} {
		values.replace("reader", "key", empty)
		if !values.fill("reader", "key", "first") || values.fill("reader", "key", "second") {
			t.Errorf("unexpected fill result for %v", empty)
		}
	}
}

type settingsProbe struct {
	syncCount   int
	portErr     error
	performance plugindomain.Performance
	providers   settingsdomain.ProviderSettings
}

func (p *settingsProbe) checkPort(context.Context, string, string, any) error { return p.portErr }
func (p *settingsProbe) syncAll(context.Context)                              { p.syncCount++ }
func (p *settingsProbe) SetPerformance(_ context.Context, value plugindomain.Performance) {
	p.performance = value
}
func (p *settingsProbe) SetProviderSettings(_ context.Context, value settingsdomain.ProviderSettings) {
	p.providers = value
}

func TestSettingsForwardChangesAndRejectUnencodableValues(t *testing.T) {
	set := newTestPluginSet()
	probe := &settingsProbe{}
	settings := NewSettings(SettingsDeps{Set: set, Values: set.values, Listeners: probe, Profile: probe})
	settings.SetSettings(map[string]map[string]any{"reader": {"key": make(chan int)}})
	settings.SetPerformance(t.Context(), plugindomain.Performance{Nice: 4})
	settings.SetProviderSettings(t.Context(), settingsdomain.ProviderSettings{"chat": {"provider": "reader"}})
	if probe.syncCount != 1 || probe.performance.Nice != 4 || probe.providers["chat"]["provider"] != "reader" {
		t.Errorf("forwarded settings = %+v", probe)
	}
	if _, err := settings.GetPluginConfigJSON("reader"); err == nil {
		t.Error("a channel was encoded as JSON")
	}
}

func TestFileSettingsValidateEachNonemptyPath(t *testing.T) {
	p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Settings: manifest.Settings{
		{Key: "file", Type: manifest.SettingTypeFile, Accept: []string{".txt"}},
		{Key: "any", Type: manifest.SettingTypeFile},
	}}}
	set := newTestPluginSet(p)
	probe := &settingsProbe{}
	settings := NewSettings(SettingsDeps{Set: set, Values: set.values, Listeners: probe})
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.TXT")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"", "\n " + path + "\n\n"} {
		if err := settings.CheckPluginSetting("reader", "file", value); err != nil {
			t.Errorf("valid paths %q = %v", value, err)
		}
	}
	if err := settings.CheckPluginSetting("reader", "any", path); err != nil {
		t.Errorf("unrestricted file = %v", err)
	}
	if err := settings.CheckPluginSetting("reader", "file", 3); !errors.Is(err, settingsdomain.ErrPathNotFound) {
		t.Errorf("numeric path = %v, want an invalid path", err)
	}
	if err := settings.CheckPluginSetting("reader", "file", filepath.Join(dir, "missing")); !errors.Is(err, settingsdomain.ErrPathNotFound) {
		t.Errorf("missing file = %v, want an invalid path", err)
	}
	if err := settings.CheckPluginSetting("reader", "file", path+"\n"+dir); !errors.Is(err, settingsdomain.ErrPathNotAFile) {
		t.Errorf("second path = %v, want a directory error", err)
	}
	for _, id := range []string{"missing", "reader"} {
		if err := settings.CheckPluginSetting(id, "unknown", 1); err != nil {
			t.Errorf("undeclared key = %v", err)
		}
	}
	probe.portErr = errors.New("port unavailable")
	if err := settings.CheckPluginSetting("reader", "file", path); !errors.Is(err, probe.portErr) {
		t.Errorf("port check = %v", err)
	}
}

func TestSettingGenerationSkipsOrdinarySettings(t *testing.T) {
	p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Settings: manifest.Settings{
		{Key: "ordinary", Type: "string"},
		{Key: "generated", Generate: manifest.SettingGenerateToken},
	}}}
	set := newTestPluginSet(p)
	settings := NewSettings(SettingsDeps{Set: set, Values: set.values})
	filled, failed := settings.storeGeneratedSettings()
	if len(failed) != 0 || len(filled) != 1 || filled[0].key != "generated" || len(filled[0].value) != 64 {
		t.Errorf("generated %d settings, errors = %v", len(filled), failed)
	}
	if next, failed := settings.storeGeneratedSettings(); len(next) != 0 || len(failed) != 0 {
		t.Errorf("generated %d duplicates, errors = %v", len(next), failed)
	}
}

func TestPersistentSettingsRequireAWriterAndAPlugin(t *testing.T) {
	p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Backend: manifest.Backend{Lifecycle: manifest.LifecyclePersistent}}}
	set := newTestPluginSet(p)
	settings := NewSettings(SettingsDeps{Set: set, Values: set.values})
	if err := settings.KeepProcess("reader", true); !errors.Is(err, errSettingsNotWritable) {
		t.Errorf("no writer = %v", err)
	}
	if err := settings.KeepProcess("missing", true); !errors.Is(err, plugindomain.ErrNotPersistent) {
		t.Errorf("missing plugin = %v", err)
	}
}

func TestConfigSnapshotsRequireAnActiveSupervisorAndEndpoint(t *testing.T) {
	p := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "reader", Version: "1.0.0"}}
	set := newTestPluginSet(p)
	push := NewConfigPush(ConfigPushDeps{Set: set, Supervisors: set.sups})
	if got := push.GetCodeVersion("reader"); got != "1.0.0" {
		t.Errorf("version = %q", got)
	}
	push.build = "build"
	if got := push.GetCodeVersion("reader"); got != "1.0.0+build" {
		t.Errorf("version with build = %q", got)
	}
	if got := push.GetProcessNice(); got != machine.ResolveCompute(machine.ProfileBalanced, machine.Specs{}).Nice {
		t.Errorf("default priority = %d", got)
	}
	push.SetPerformance(t.Context(), plugindomain.Performance{Profile: "custom", Nice: 3})
	if got := push.GetProcessNice(); got != 3 {
		t.Errorf("custom priority = %d", got)
	}
	sup := set.sups.Register(p)
	sup.ActivateInProcess(useLease(plugindomain.Holder{}), testsupport.GetEpoch())
	if _, ok, err := push.GetSnapshot("reader"); ok || err != nil {
		t.Errorf("without endpoint = %t, %v", ok, err)
	}
	set.sups.SetEndpoint("reader", transport.Endpoint{Token: "current"})
	if _, ok, err := push.GetSnapshot("reader"); !ok || err != nil {
		t.Errorf("active = %t, %v", ok, err)
	}
	sup.SetDormant(nil)
	if _, ok, err := push.GetSnapshot("reader"); ok || err != nil {
		t.Errorf("dormant = %t, %v", ok, err)
	}
	set.sups.Forget("reader")
	if _, ok, err := push.GetSnapshot("reader"); ok || err != nil {
		t.Errorf("without supervisor = %t, %v", ok, err)
	}
}

func TestConfigurationRespectsCancellationBeforeDelivery(t *testing.T) {
	set := newTestPluginSet()
	push := NewConfigPush(ConfigPushDeps{Set: set, Supervisors: set.sups})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := push.NotifyPluginConfig(ctx, "reader"); !errors.Is(err, context.Canceled) {
		t.Errorf("notification = %v, want cancellation", err)
	}
	if err := push.configureActivated(ctx, "reader"); !errors.Is(err, context.Canceled) {
		t.Errorf("activation = %v, want cancellation", err)
	}
}
