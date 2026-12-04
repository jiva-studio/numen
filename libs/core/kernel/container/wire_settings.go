package container

import (
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	machinedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

// ApplySettings reads the settings file and returns the configuration with its values applied, and
// the notices that reading it raised. An unconfigured installation applies the default settings.
func (c Config) ApplySettings(exec *PluginExecution, prefs *PluginPreferences, res *Resources) (Config, []string, error) {
	selected, err := settingswiring.CreateSettings(createSettingsWiring(c, exec, prefs, res))
	if err != nil {
		return c, nil, err
	}
	return applySettingsFile(c, exec, prefs, res, selected), selected.Header.Notices, nil
}

func applySettingsFile(c Config, exec *PluginExecution, prefs *PluginPreferences, res *Resources, s settingsadapter.File) Config {
	c.machine = Machine{ResolvedCompute: settingsusecase.NewResolveCompute(machineadapter.SpecsReader{}).Execute(s.Performance.Profile)}
	exec, prefs = getPluginExecution(exec), getPluginPreferences(prefs)
	settings := createSettingsWiring(c, exec, prefs, res)
	exec.Runtime.SetWhenConfig(settingswiring.GetWhenConfig(settings, exec.Runtime.Listing).GetWhenConfig)
	configurePluginHost(settings, prefs, &res.subscriptions.Hosts, s, c.machine.ResolvedCompute)
	return c
}

func configurePluginHost(c settingswiring.Parts, prefs *PluginPreferences, hosts *settingsusecase.HostSubscriptions, s settingsadapter.File, compute machinedomain.ResolvedCompute) {
	var subscribe settingsusecase.ChangeSubscriber
	if c.SettingEvents != nil {
		subscribe = settingswiring.GetFeed(c).Subscribe
	}
	settingsusecase.NewApplyToPlugins(settingsusecase.ApplyToPluginsDeps{
		Codec: settingsadapter.JSONCodec{}, Config: prefs.Configuration, Write: settingswiring.OpenWriteSettings(c), Notify: notifyPlugins(c, prefs),
		Subscribe: prefs.Views.Follow(subscribe), Hosts: hosts,
	}).Execute(s.Plugins, settingswiring.GetPluginPerformance(compute, s.Compute.Device))
}

func notifyPlugins(c settingswiring.Parts, prefs *PluginPreferences) *settingsusecase.NotifyPlugins {
	return settingsusecase.NewNotifyPlugins(settingsusecase.NotifyPluginsDeps{
		Codec: settingsadapter.JSONCodec{}, Apply: prefs.ApplySetting, Config: prefs.Configuration,
		Signal: c.PluginChanges.Signal, Report: c.HandleError,
		ResolveProfile: func() (plugindomain.Performance, error) {
			selected, err := settingswiring.CreateSettings(c)
			if err != nil {
				return plugindomain.Performance{}, err
			}
			return settingswiring.GetPluginPerformance(settingsusecase.NewResolveCompute(machineadapter.SpecsReader{}).Execute(selected.Performance.Profile), selected.Compute.Device), nil
		},
	})
}

// CheckInterfaceScale returns an error when scale is outside the interface scale bounds.
func CheckInterfaceScale(name string, scale float64) error {
	return settingsusecase.NewCheckScale(settingsadapter.GetInterfaceScaleBounds()).Execute(name, scale)
}

// CheckTextScale returns an error when scale is outside the text scale bounds.
func CheckTextScale(name string, scale float64) error {
	return settingsusecase.NewCheckScale(settingsadapter.GetTextScaleBounds()).Execute(name, scale)
}

func (c Config) openThemes(settingsDeps settingswiring.Parts, tasks *run.Tasks) *theme.Service {
	service, err := settingswiring.CreateThemeService(settingsDeps, c.Scales.InterfaceScale, c.Scales.TextScale, editor.NewThemeWarning(tasks))
	if err != nil {
		settingsDeps.HandleError(err)
	}
	return service
}
