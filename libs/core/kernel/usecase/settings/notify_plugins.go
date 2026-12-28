package settings

import (
	"context"
	"fmt"
	"slices"
	"strings"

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

// Execute gives the plugins a batch of changed settings: their own settings, the performance profile and
// the chosen providers. A failure is reported and the rest of the batch is still given.
func (u *NotifyPlugins) Execute(ctx context.Context, batch []settingsdomain.Setting) {
	u.updatePluginSettings(ctx, batch)
	defer u.signal()
	if !slices.ContainsFunc(batch, isAppEntry) {
		return
	}
	read, err := u.settings.ReadHostSettings()
	if err != nil {
		u.report(fmt.Errorf("read the settings of the application: %w", err))
		return
	}
	if slices.ContainsFunc(batch, isPerformanceEntry) {
		u.config.SetPerformance(ctx, getPluginPerformance(u.resolve.Execute(read.Profile), read.Device))
	}
	u.config.SetProviderSettings(ctx, read.Providers)
}

func (u *NotifyPlugins) updatePluginSettings(ctx context.Context, entries []settingsdomain.Setting) {
	// The enabled entries go last: enabling a plugin generates the values of its settings that hold
	// none, and a value in the same batch is in memory by then.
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

func isEnabledEntry(one settingsdomain.Setting) bool {
	return len(one.Path) == 2 && one.Path[1] == settingsdomain.HostFieldEnabled
}

func isAppEntry(one settingsdomain.Setting) bool {
	return len(one.Path) == 3 && settingsdomain.IsAppPath(one.Path)
}

func isPerformanceEntry(one settingsdomain.Setting) bool {
	return isAppEntry(one) && one.Path[1] == "performance"
}
