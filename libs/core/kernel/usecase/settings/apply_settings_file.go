package settings

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// HostSettingsReader reads the settings file for the plugin host.
type HostSettingsReader interface {
	ReadHostSettings() (settingsdomain.HostSettings, error)
}

// ApplySettingsFile reads the settings file, resolves its performance profile on the machine and applies
// the settings to the plugin host.
type ApplySettingsFile struct {
	file    HostSettingsReader
	resolve *ResolveCompute
	apply   *ApplyToPlugins
}

// AppliedSettings is what applying the settings file gave: the compute the profile resolved to and the
// notices reading the file raised.
type AppliedSettings struct {
	Compute machine.ResolvedCompute
	Notices []settingsdomain.Notice
}

// NewApplySettingsFile makes the use case.
func NewApplySettingsFile(file HostSettingsReader, resolve *ResolveCompute, apply *ApplyToPlugins) *ApplySettingsFile {
	return &ApplySettingsFile{file: file, resolve: resolve, apply: apply}
}

// Execute applies the file. A file that cannot be read applies nothing and returns the error.
func (u *ApplySettingsFile) Execute(ctx context.Context) (AppliedSettings, error) {
	read, err := u.file.ReadHostSettings()
	if err != nil {
		return AppliedSettings{}, err
	}
	compute := u.resolve.Execute(read.Profile)
	u.apply.Execute(ctx, read.Plugins, getPluginPerformance(compute, read.Device), read.Providers)
	return AppliedSettings{Compute: compute, Notices: read.Notices}, nil
}

func getPluginPerformance(compute machine.ResolvedCompute, provider string) plugin.Performance {
	return plugin.Performance{Provider: provider, Profile: compute.Profile, Threads: compute.CoreBudget, Nice: compute.Nice}
}
