package container

import (
	"context"
	"errors"

	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

// ApplySettings reads the settings file and applies it to the plugin host. It returns the configuration with the
// compute the file resolved, and a notice for each setting of the file that is ignored. An unconfigured installation
// applies the default settings.
func (c Config) ApplySettings(ctx context.Context, exec *PluginExecution, prefs *PluginPreferences, res *Resources) (Config, []string, error) {
	file := settingswiring.CreateSettingsStore(createSettingsWiring(c, exec, prefs, res))
	applied, err := c.openApplySettings(exec, prefs, res, file).Execute(ctx)
	if err != nil {
		return c, nil, err
	}
	return c.withAppliedSettings(exec, prefs, res, applied), applied.Notices, nil
}

// LogSettingNotices writes the notices of ApplySettings to the log beside the index.
func LogSettingNotices(c Config, res *Resources, notices []string) {
	record := NewErrorLog(c, res, "Read settings")
	for _, notice := range notices {
		record(errors.New(notice))
	}
}

func (c Config) openApplySettings(exec *PluginExecution, prefs *PluginPreferences, res *Resources, file settingsusecase.HostSettingsReader) *settingsusecase.ApplySettingsFile {
	prefs = getPluginPreferences(prefs)
	settings := createSettingsWiring(c, exec, prefs, res)
	return settingsusecase.NewApplySettingsFile(file, settingsusecase.NewResolveCompute(machineadapter.SpecsReader{}), openApplyToPlugins(settings, prefs, &res.subscriptions.Hosts))
}

// withAppliedSettings returns the configuration with the compute the settings file resolved, and has the
// activation events of the plugins read the settings.
func (c Config) withAppliedSettings(exec *PluginExecution, prefs *PluginPreferences, res *Resources, applied settingsusecase.AppliedSettings) Config {
	c.machine = Machine{ResolvedCompute: applied.Compute}
	exec = getPluginExecution(exec)
	exec.Runtime.SetWhenConfig(settingswiring.GetWhenConfig(createSettingsWiring(c, exec, prefs, res), exec.Runtime.Listing).GetWhenConfig)
	return c
}

// OpenStopFollowingSettings returns the use case that ends the delivery of setting changes to the plugin host of prefs.
func OpenStopFollowingSettings(prefs *PluginPreferences, res *Resources) *settingsusecase.StopFollowingSettings {
	return settingsusecase.NewStopFollowingSettings(&res.subscriptions.Hosts, &prefs.settingsHost)
}

func openApplyToPlugins(c settingswiring.Parts, prefs *PluginPreferences, hosts *settingsusecase.HostSubscriptions) *settingsusecase.ApplyToPlugins {
	var subscribe settingsusecase.ChangeSubscriber
	if c.SettingEvents != nil {
		subscribe = settingswiring.GetFeed(c).Subscribe
	}
	return settingsusecase.NewApplyToPlugins(settingsusecase.ApplyToPluginsDeps{
		Codec: settingsadapter.JSONCodec{}, Config: prefs.configuration, Write: settingswiring.OpenWriteSettings(c), Notify: notifyPlugins(c, prefs),
		Subscribe: prefs.views.Follow(subscribe), Hosts: hosts, Key: &prefs.settingsHost,
	})
}

func notifyPlugins(c settingswiring.Parts, prefs *PluginPreferences) *settingsusecase.NotifyPlugins {
	return settingsusecase.NewNotifyPlugins(settingsusecase.NotifyPluginsDeps{
		Codec: settingsadapter.JSONCodec{}, Apply: prefs.ApplySetting, Config: prefs.configuration,
		Settings: settingswiring.CreateSettingsStore(c), Resolve: settingsusecase.NewResolveCompute(machineadapter.SpecsReader{}),
		Signal: c.PluginChanges.Signal, Report: c.HandleError,
	})
}

// NewCheckInterfaceScale returns the use case that refuses a scale outside the interface scale bounds.
func NewCheckInterfaceScale() *settingsusecase.CheckScale {
	return settingsusecase.NewCheckScale(settingsadapter.GetInterfaceScaleBounds())
}

// NewCheckTextScale returns the use case that refuses a scale outside the text scale bounds.
func NewCheckTextScale() *settingsusecase.CheckScale {
	return settingsusecase.NewCheckScale(settingsadapter.GetTextScaleBounds())
}

func (c Config) openThemes(settingsDeps settingswiring.Parts, tasks *run.Tasks) *theme.Service {
	service, err := settingswiring.CreateThemeService(settingsDeps, c.Scales.InterfaceScale, c.Scales.TextScale, editor.NewThemeWarning(tasks))
	if err != nil {
		settingsDeps.HandleError(err)
	}
	return service
}
