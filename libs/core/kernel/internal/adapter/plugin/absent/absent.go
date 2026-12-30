package absent

import (
	"context"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Runtime is the runtime of a plugin host that runs nothing: every plugin is unavailable for Reason, with
// Cause alongside, and what is set on it is accepted and kept nowhere.
type Runtime struct {
	Reason plugindomain.UnavailableReason
	Cause  error
}

func (r Runtime) createUnavailableError(capability, pluginID string) error {
	return &plugindomain.UnavailableError{Capability: capability, PluginID: pluginID, Reason: r.Reason, Err: r.Cause}
}

// CanServe reports that no plugin can be called.
func (r Runtime) CanServe(string) bool { return false }

// EnsureActive reports that the plugin is unavailable.
func (r Runtime) EnsureActive(_ context.Context, pluginID string, _ plugindomain.Holder) (transport.Endpoint, error) {
	return transport.Endpoint{}, r.createUnavailableError("", pluginID)
}

// EnsureActiveForQuestion reports that the plugin is unavailable.
func (r Runtime) EnsureActiveForQuestion(
	ctx context.Context, pluginID string, holder plugindomain.Holder,
) (transport.Endpoint, error) {
	return r.EnsureActive(ctx, pluginID, holder)
}

// EnsureRunning reports that the plugin is unavailable.
func (r Runtime) EnsureRunning(ctx context.Context, pluginID string, holder plugindomain.Holder) (transport.Endpoint, bool, error) {
	endpoint, err := r.EnsureActive(ctx, pluginID, holder)
	return endpoint, false, err
}

// RetryPlugin reports that the plugin is unavailable.
func (r Runtime) RetryPlugin(_ context.Context, pluginID string) (*plugindomain.Failure, error) {
	return nil, r.createUnavailableError("", pluginID)
}

// ResolveCapability reports that no plugin answers for the capability.
func (r Runtime) ResolveCapability(capability string) (manifest.DiscoveredPlugin, error) {
	return manifest.DiscoveredPlugin{}, r.createUnavailableError(capability, "")
}

// ResolveService finds no plugin.
func (Runtime) ResolveService(string) (manifest.DiscoveredPlugin, bool) {
	return manifest.DiscoveredPlugin{}, false
}

func (Runtime) GetPlugin(string) (manifest.DiscoveredPlugin, bool) {
	return manifest.DiscoveredPlugin{}, false
}

// ResolveNoteProfile finds no plugin that defines the type.
func (Runtime) ResolveNoteProfile(domain.NoteType) (domain.NoteProfile, bool) {
	return domain.NoteProfile{}, false
}

// Release has no plugin to release.
func (Runtime) Release(string, string, plugindomain.Holder) {}

// ReleaseQuestion does nothing: EnsureActiveForQuestion takes no lease here.
func (Runtime) ReleaseQuestion(string, string, plugindomain.Holder) {}

// GetPluginInfos lists no plugin.
func (Runtime) GetPluginInfos() []plugindomain.Info { return nil }

// IsPluginEnabled reports that no plugin is enabled.
func (Runtime) IsPluginEnabled(string) bool { return false }

// IsEnabled reports that no plugin is enabled.
func (Runtime) IsEnabled(string) bool { return false }

// Events are the events of a plugin host that runs nothing: they reach no plugin.
type Events struct{}

// EmitEvent has no plugin to tell.
func (Events) EmitEvent(string) {}

// EmitFilesChanged has no plugin to tell.
func (Events) EmitFilesChanged(string, []domain.FileType) {}

// SetWhenConfig is accepted and ignored: no event starts a plugin.
func (Events) SetWhenConfig(func() map[string]any) {}

// SetOnFailureCleared is accepted and ignored: no failure is cleared.
func (Runtime) SetOnFailureCleared(func(string)) {}

// SetSafeMode is accepted and ignored.
func (Runtime) SetSafeMode(bool) {}

// SetVaultPath is accepted and ignored.
func (Runtime) SetVaultPath(string) {}

// IsPluginSuspended reports that no plugin is suspended.
func (Runtime) IsPluginSuspended(string) bool { return false }

// WatchPluginConfig never calls fn, and returns a stop that does nothing.
func (Runtime) WatchPluginConfig(string, func()) func() { return func() {} }

// Settings is the configuration and the watch of a plugin host that runs nothing: they accept and keep
// nothing.
type Settings struct{}

func (Settings) GetPluginSettingDeclarations(string) ([]manifest.Setting, bool) {
	return nil, false
}

// ListPluginsOfOtherTargets lists none: no plugin is installed.
func (Settings) ListPluginsOfOtherTargets() []string { return nil }

// Refresh configures no plugin.
func (Settings) Refresh(context.Context, ...string) error { return nil }

// SetSettings is accepted and ignored.
func (Settings) SetSettings(map[string]map[string]any) {}

// SetPerformance is accepted and ignored.
func (Settings) SetPerformance(context.Context, plugindomain.Performance) {}

// SetProviderSettings is accepted and ignored.
func (Settings) SetProviderSettings(context.Context, settingsdomain.ProviderSettings) {}

// CheckPluginSetting accepts every value: no plugin declares the setting.
func (Settings) CheckPluginSetting(string, string, any) error { return nil }

// SetPersistHandler is accepted and ignored.
func (Settings) SetPersistHandler(plugindomain.PersistHandler) {}

// StopPlugin has no plugin to stop.
func (Settings) StopPlugin(context.Context, string) error { return nil }

// TeardownAll has no plugin to stop.
func (Settings) TeardownAll(context.Context, time.Duration) error { return nil }

// ObserveDependencies is accepted and ignored: no plugin declares a dependency.
func (Settings) ObserveDependencies(func(manifest.DependencyRequirement, plugindomain.DependencyStatus)) {
}

// CancelDependency has no download to stop.
func (Settings) CancelDependency(manifest.DependencyRequirement) {}

// CancelDependencies has no download to stop.
func (Settings) CancelDependencies() {}

// Processes is the processes of a plugin host that runs nothing.
type Processes struct{}

// ListProcesses is empty: a host that runs nothing starts no process.
func (Processes) ListProcesses() []plugindomain.Process { return nil }

// WatchProcesses never signals: nothing runs to change.
func (Processes) WatchProcesses(context.Context) <-chan struct{} { return nil }

// PluginLister lists the plugins of a plugin host that runs nothing: none are installed and none are enabled.
type PluginLister struct{}

func (PluginLister) ListPlugins() []manifest.DiscoveredPlugin { return nil }

func (PluginLister) GetPlugin(string) (manifest.DiscoveredPlugin, bool) {
	return manifest.DiscoveredPlugin{}, false
}

func (PluginLister) GetPluginInfos() []plugindomain.Info { return nil }

// IsPluginEnabled reports that no plugin is enabled.
func (PluginLister) IsPluginEnabled(string) bool { return false }

// IsEnabled reports that no plugin is enabled.
func (PluginLister) IsEnabled(string) bool { return false }

// KeepAll has no plugin to keep.
func (Settings) KeepAll(context.Context) {}
