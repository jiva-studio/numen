package settings_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

func newApplySettingsFile(host *pluginHost, file hostFile, specs machineOf) *settings.ApplySettingsFile {
	apply := settings.NewApplyToPlugins(settings.ApplyToPluginsDeps{
		Codec: jsonCodec{}, Config: host, Notify: newNotifier(host, nil, nil), Hosts: &settings.HostSubscriptions{},
	})
	return settings.NewApplySettingsFile(file, settings.NewResolveCompute(specs), apply)
}

// The host is given the settings of the plugins and the performance the profile of the file resolves to on
// the machine, and the caller the compute and the notices of the file.
func TestApplySettingsFileAppliesTheResolvedProfileToTheHost(t *testing.T) {
	host := &pluginHost{}
	file := hostFile{read: settingsdomain.HostSettings{
		Plugins: map[string]map[string]any{"org.example.scans": {"depth": 2.0}},
		Profile: machine.ProfileEco, Device: "cpu", Providers: settingsdomain.ProviderSettings{"speech": {"language": "ru"}}, Notices: []settingsdomain.Notice{{Text: "settings.connectionsNotList"}},
	}}

	applied, err := newApplySettingsFile(host, file, getEightCores()).Execute(t.Context())

	resolved := machine.ResolveCompute(machine.ProfileEco, machine.Specs(getEightCores()))
	want := plugin.Performance{Provider: "cpu", Profile: resolved.Profile, Threads: resolved.CoreBudget, Nice: resolved.Nice}
	if err != nil || applied.Compute != resolved || !reflect.DeepEqual(applied.Notices, file.read.Notices) {
		t.Fatalf("applied = %+v, err = %v", applied, err)
	}
	if host.latest != want || host.settings["org.example.scans"]["depth"] != 2.0 || host.persist == nil {
		t.Errorf("performance = %+v, want %+v; settings = %v", host.latest, want, host.settings)
	}
	if len(host.providers) != 1 || host.providers[0]["speech"]["language"] != "ru" {
		t.Errorf("providers = %v, want the ones of the file", host.providers)
	}
}

// A settings file that cannot be read gives the host nothing.
func TestApplySettingsFileAppliesNothingFromAnUnreadableFile(t *testing.T) {
	host := &pluginHost{}
	unreadable := errors.New("settings file unreadable")

	_, err := newApplySettingsFile(host, hostFile{err: unreadable}, getEightCores()).Execute(t.Context())

	if !errors.Is(err, unreadable) || len(host.profiles) != 0 || host.settings != nil || host.persist != nil {
		t.Errorf("err = %v, profiles = %v, settings = %v", err, host.profiles, host.settings)
	}
}

// The plugins run on the share of the performance threads the profile grants, at the niceness it sets.
func TestThePluginsReceiveTheBudgetAndTheNicenessTheHostResolved(t *testing.T) {
	cases := map[string]struct {
		specs machineOf
		file  settingsdomain.HostSettings
		want  plugin.Performance
	}{
		"high": {
			specs: machineOf{LogicalCPUs: 16, PhysicalCPUs: 8, PerformanceCPUs: 8},
			file:  settingsdomain.HostSettings{Profile: machine.ProfileHigh, Device: "cuda"},
			want:  plugin.Performance{Provider: "cuda", Profile: "high", Threads: 12, Nice: 5},
		},
		"eco on an unknown machine": {
			specs: machineOf{},
			file:  settingsdomain.HostSettings{Profile: machine.ProfileEco, Device: "cpu"},
			want:  plugin.Performance{Provider: "cpu", Profile: "eco", Threads: 1, Nice: 19},
		},
	}
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			host := &pluginHost{}

			if _, err := newApplySettingsFile(host, hostFile{read: one.file}, one.specs).Execute(t.Context()); err != nil {
				t.Fatal(err)
			}

			if host.latest != one.want {
				t.Errorf("the plugins receive %+v, want %+v", host.latest, one.want)
			}
		})
	}
}
