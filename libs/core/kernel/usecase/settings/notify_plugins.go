package settings

import (
	"context"
	"fmt"
	"slices"
	"strings"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// NotifyPlugins gives the plugins the settings that changed.
type NotifyPlugins struct {
	codec    ValueCodec
	apply    PluginSettingApplier
	config   PluginConfig
	settings HostSettingsReader
	resolve  *ResolveCompute
	signal   func()
	report   func(error)
}

// NotifyPluginsDeps is what NotifyPlugins is made of. Signal is called once the plugins have received the
// batch. It is optional.
type NotifyPluginsDeps struct {
	Codec    ValueCodec
	Apply    PluginSettingApplier
	Config   PluginConfig
	Settings HostSettingsReader
	Resolve  *ResolveCompute
	Signal   func()
	Report   func(error)
}

// NewNotifyPlugins makes the use case.
func NewNotifyPlugins(deps NotifyPluginsDeps) *NotifyPlugins {
	signal := deps.Signal
	if signal == nil {
		signal = func() {}
	}
	return &NotifyPlugins{
		codec: deps.Codec, apply: deps.Apply, config: deps.Config,
		settings: deps.Settings, resolve: deps.Resolve, signal: signal, report: deps.Report,
	}
}

// Execute gives the plugins a batch of changed settings: their own settings and the
// performance profile. A failure is reported and the rest of the batch is still given.
func (u *NotifyPlugins) Execute(ctx context.Context, batch []settingsdomain.Setting) {
	u.updatePluginSettings(ctx, batch)
	defer u.signal()
	for _, one := range batch {
		if len(one.Path) != 3 || one.Path[0] != settingsdomain.AppOwner || one.Path[1] != "performance" {
			continue
		}
		performance, err := u.readPerformance()
		if err != nil {
			u.report(fmt.Errorf("read performance settings: %w", err))
			return
		}
		u.config.SetPerformance(ctx, performance)
		return
	}
}

func (u *NotifyPlugins) updatePluginSettings(ctx context.Context, entries []settingsdomain.Setting) {
	// The enabled entries go last: enabling a plugin generates the values of its settings that hold
	// none, and a value in the same batch is in memory by then.
	isEnabledEntry := func(one settingsdomain.Setting) bool {
		return len(one.Path) == 2 && one.Path[1] == settingsdomain.HostFieldEnabled
	}
	ordered := slices.Concat(
		slices.DeleteFunc(slices.Clone(entries), isEnabledEntry),
		slices.DeleteFunc(slices.Clone(entries), func(one settingsdomain.Setting) bool { return !isEnabledEntry(one) }),
	)
	for _, one := range ordered {
		if !settingsdomain.IsPluginSetting(one.Path) {
			continue
		}
		value, err := u.codec.Decode(one.JSON)
		if err != nil {
			continue
		}
		if err := u.apply(ctx, one.Path[0], one.Path[1], value); err != nil {
			u.report(fmt.Errorf("update plugin setting %s: %w", strings.Join(one.Path, "."), err))
		}
	}
}

func (u *NotifyPlugins) readPerformance() (plugindomain.Performance, error) {
	read, err := u.settings.ReadHostSettings()
	if err != nil {
		return plugindomain.Performance{}, err
	}
	return getPluginPerformance(u.resolve.Execute(read.Profile), read.Device), nil
}
