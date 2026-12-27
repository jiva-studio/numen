package settings

import (
	"context"
	"errors"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// PluginSourceRemover removes the sources a plugin has published to the index of every vault.
type PluginSourceRemover interface {
	RemovePluginSources(ctx context.Context, pluginID string) error
}

type PluginHealth interface {
	RemovePlugin(pluginID string)
}

// EnabledAnnouncer notifies the windows that the host has switched a plugin on or off.
type EnabledAnnouncer interface {
	AnnounceEnabled(pluginID string, isEnabled bool)
}

// ApplyPluginSetting makes a plugin follow a setting that changed: it stores the value in memory,
// stops the plugin when its dependencies are others, and syncs its listeners and sends it its
// configuration. A listener that cannot be bound puts the previous value back. A plugin switched off
// loses its health items and its indexed sources. A plugin that asks to be kept is kept, and one that no longer asks is
// released. The windows are notified that a plugin is on after it is served, and that it is off before it is stopped.
type ApplyPluginSetting struct {
	values    PluginSettingValues
	stopper   PluginStopper
	failures  FailureClearer
	listeners PluginListeners
	push      PluginConfigPush
	health    PluginHealth
	keeper    PluginKeeper
	sources   PluginSourceRemover
	announcer EnabledAnnouncer
}

// ApplyPluginSettingDeps is what ApplyPluginSetting is made of.
type ApplyPluginSettingDeps struct {
	Values    PluginSettingValues
	Stopper   PluginStopper
	Failures  FailureClearer
	Listeners PluginListeners
	Push      PluginConfigPush
	Health    PluginHealth
	Keeper    PluginKeeper
	Sources   PluginSourceRemover
	Announcer EnabledAnnouncer
}

// NewApplyPluginSetting makes the use case.
func NewApplyPluginSetting(deps ApplyPluginSettingDeps) *ApplyPluginSetting {
	return &ApplyPluginSetting{
		values: deps.Values, stopper: deps.Stopper, failures: deps.Failures, listeners: deps.Listeners, push: deps.Push,
		health: deps.Health, keeper: deps.Keeper, sources: deps.Sources, announcer: deps.Announcer,
	}
}

func (u *ApplyPluginSetting) Execute(ctx context.Context, pluginID, key string, value any) error {
	previous, hadPrevious, changesDependencies := u.values.ReplaceSetting(pluginID, key, value)
	if key == settingsdomain.HostFieldKept {
		u.applyKeptFlag(ctx, pluginID, value)
		return nil
	}

	if changesDependencies && key != settingsdomain.HostFieldEnabled {
		if err := u.stopper.StopPlugin(ctx, pluginID); err != nil {
			return err
		}
	}

	if key == settingsdomain.HostFieldEnabled {
		if err := u.applyEnabledFlag(ctx, pluginID, value); err != nil {
			return err
		}
		return u.push.NotifyPluginConfig(ctx, pluginID)
	}
	if err := u.listeners.SyncListeners(ctx, pluginID); err != nil {
		u.values.RestoreSetting(pluginID, key, previous, hadPrevious)
		u.listeners.RefreshListeners(ctx, pluginID)
		return err
	}
	return u.push.NotifyPluginConfig(ctx, pluginID)
}

func (u *ApplyPluginSetting) applyEnabledFlag(ctx context.Context, pluginID string, value any) error {
	enabled, ok := value.(bool)
	if !ok {
		return nil
	}
	var stopErr error
	if !enabled {
		u.announcer.AnnounceEnabled(pluginID, false)
		u.dropKept(ctx, pluginID)
		stopErr = errors.Join(u.stopper.StopPlugin(ctx, pluginID), u.removeSources(ctx, pluginID))
		u.health.RemovePlugin(pluginID)
	} else {
		u.values.FillGeneratedSettings()
	}
	u.failures.ClearFailure(pluginID)
	u.listeners.RefreshListeners(ctx, pluginID)
	if enabled && u.keeper != nil {
		u.keeper.Keep(ctx, pluginID)
	}
	if enabled {
		u.announcer.AnnounceEnabled(pluginID, true)
	}
	return stopErr
}

func (u *ApplyPluginSetting) removeSources(ctx context.Context, pluginID string) error {
	if u.sources == nil {
		return nil
	}
	return u.sources.RemovePluginSources(ctx, pluginID)
}

func (u *ApplyPluginSetting) dropKept(ctx context.Context, pluginID string) {
	if u.keeper != nil {
		u.keeper.Drop(ctx, pluginID)
	}
}

func (u *ApplyPluginSetting) applyKeptFlag(ctx context.Context, pluginID string, value any) {
	if u.keeper == nil {
		return
	}
	if kept, isBool := value.(bool); isBool && kept {
		u.keeper.Keep(ctx, pluginID)
		return
	}
	u.keeper.Release(ctx, pluginID)
}
