package settings_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

func setting(json string, path ...string) settingsdomain.Setting {
	return settingsdomain.Setting{Path: path, JSON: json}
}

func newNotifier(host *pluginHost, signal func(), report func(error)) *settings.NotifyPlugins {
	return settings.NewNotifyPlugins(settings.NotifyPluginsDeps{
		Codec: jsonCodec{}, Apply: host.UpdatePluginSetting, Config: host,
		Settings: hostFile{read: settingsdomain.HostSettings{Profile: machine.ProfileHigh, Device: "cuda"}}, Resolve: settings.NewResolveCompute(getEightCores()),
		Signal: signal, Report: report,
	})
}

// A plugin that is enabled in the same batch as its settings receives the settings first, and
// the settings of the shell reach no plugin.
func TestNotifyPluginsUpdatesTheEnabledFlagLast(t *testing.T) {
	host := &pluginHost{}
	signals := 0

	newNotifier(host, func() { signals++ }, nil).Execute(t.Context(), []settingsdomain.Setting{
		setting(`true`, "org.example.scans", "enabled"),
		setting(`3`, "org.example.scans", "depth"),
		setting(`"dark"`, "app", "appearance", "mode"),
	})

	if want := []string{"org.example.scans.depth", "org.example.scans.enabled"}; !slices.Equal(host.updates, want) {
		t.Errorf("updates = %v, want %v", host.updates, want)
	}
	if signals != 1 {
		t.Errorf("signals = %d, want 1", signals)
	}
}

// A change of the performance profile reaches the host as the profile the machine resolves it to,

func TestNotifyPluginsFollowsTheProfile(t *testing.T) {
	host := &pluginHost{}
	var reported []error

	notify := newNotifier(host, nil, func(err error) { reported = append(reported, err) })
	notify.Execute(t.Context(), []settingsdomain.Setting{
		setting(`"high"`, "app", "performance", "profile"),
	})

	resolved := machine.ResolveCompute(machine.ProfileHigh, machine.Specs(getEightCores()))
	want := plugin.Performance{Provider: "cuda", Profile: resolved.Profile, Threads: resolved.CoreBudget, Nice: resolved.Nice}
	if !slices.Equal(host.profiles, []string{machine.ProfileHigh}) || host.latest != want {
		t.Errorf("profiles = %v, latest = %+v, want %+v", host.profiles, host.latest, want)
	}
	if len(reported) != 0 {
		t.Errorf("reported = %v", reported)
	}
}

// A profile change whose settings file cannot be read is reported, and the host keeps its performance.
func TestNotifyPluginsReportsAnUnreadableProfile(t *testing.T) {
	host := &pluginHost{}
	var reported []error
	unreadable := errors.New("settings file unreadable")
	notify := settings.NewNotifyPlugins(settings.NotifyPluginsDeps{
		Codec: jsonCodec{}, Apply: host.UpdatePluginSetting, Config: host,
		Settings: hostFile{err: unreadable}, Resolve: settings.NewResolveCompute(getEightCores()),
		Report: func(err error) { reported = append(reported, err) },
	})

	notify.Execute(t.Context(), []settingsdomain.Setting{setting(`"high"`, "app", "performance", "profile")})

	if len(host.profiles) != 0 || len(reported) != 1 || !errors.Is(reported[0], unreadable) {
		t.Errorf("profiles = %v, reported = %v", host.profiles, reported)
	}
}

// One host is subscribed once, however often the settings are applied to it, and it is delivered
// the batches until it is unsubscribed.
func TestApplyToPluginsSubscribesTheHostOnce(t *testing.T) {
	host := &pluginHost{}
	hosts := &settings.HostSubscriptions{}
	key := &settings.HostKey{}
	var mu sync.Mutex
	subscriptions := 0
	stopCalls := make(chan struct{})
	feed := make(chan []settingsdomain.Setting, 1)
	subscribe := func() (<-chan []settingsdomain.Setting, func()) {
		mu.Lock()
		subscriptions++
		mu.Unlock()
		return feed, func() { close(feed); close(stopCalls) }
	}
	file := &memoryFile{}
	write := settings.NewWriteSettings(settings.NewCheckSettings(jsonCodec{}, declare([]string{"org.example.scans", "depth"}), nil, host), file, refreshRecorder{new([]string)})
	apply := settings.NewApplyToPlugins(settings.ApplyToPluginsDeps{
		Codec: jsonCodec{}, Config: host, Write: write, Notify: newNotifier(host, nil, nil), Subscribe: subscribe, Hosts: hosts, Key: key,
	})

	apply.Execute(t.Context(), map[string]map[string]any{"org.example.scans": {"depth": 2.0}}, plugin.Performance{Profile: "fast"}, nil)
	apply.Execute(t.Context(), nil, plugin.Performance{Profile: "fast"}, nil)
	feed <- []settingsdomain.Setting{setting(`4`, "org.example.scans", "depth")}
	hosts.Unsubscribe(key)

	<-stopCalls
	if subscriptions != 1 {
		t.Errorf("subscriptions = %d, want 1", subscriptions)
	}
	if !slices.Equal(host.updates, []string{"org.example.scans.depth"}) {
		t.Errorf("updates = %v: the batch is delivered before Unsubscribe returns", host.updates)
	}
	if host.settings["org.example.scans"]["depth"] != 2.0 || !slices.Equal(host.profiles, []string{"fast", "fast"}) {
		t.Errorf("settings = %v, profiles = %v", host.settings, host.profiles)
	}
}

// A setting a plugin changes itself is saved through the same write as every other setting.
func TestApplyToPluginsSavesWhatAPluginChanges(t *testing.T) {
	host := &pluginHost{}
	file := &memoryFile{}
	write := settings.NewWriteSettings(settings.NewCheckSettings(jsonCodec{}, declare([]string{"org.example.scans", "depth"}), nil, host), file, refreshRecorder{new([]string)})
	apply := settings.NewApplyToPlugins(settings.ApplyToPluginsDeps{
		Codec: jsonCodec{}, Config: host, Write: write, Notify: newNotifier(host, nil, nil), Hosts: &settings.HostSubscriptions{},
	})
	apply.Execute(t.Context(), nil, plugin.Performance{Profile: "fast"}, nil)

	err := host.persist("org.example.scans", "depth", 5)

	if err != nil || len(file.writes) != 1 || file.writes[0].JSON != "5" {
		t.Fatalf("err = %v, writes = %+v", err, file.writes)
	}
}

func TestAValueAPluginChangesThatHasNoJSONIsNotSaved(t *testing.T) {
	host := &pluginHost{}
	file := &memoryFile{}
	write := settings.NewWriteSettings(settings.NewCheckSettings(jsonCodec{}, declare([]string{"org.example.scans", "depth"}), nil, host), file, refreshRecorder{new([]string)})
	apply := settings.NewApplyToPlugins(settings.ApplyToPluginsDeps{
		Codec: failingCodec{}, Config: host, Write: write, Notify: newNotifier(host, nil, nil), Hosts: &settings.HostSubscriptions{},
	})
	apply.Execute(t.Context(), nil, plugin.Performance{Profile: "fast"}, nil)

	err := host.persist("org.example.scans", "depth", unencodable)

	if !errors.Is(err, errUnencodable) || len(file.writes) != 0 {
		t.Errorf("the error is %v and the writes %+v, want the reason and nothing written", err, file.writes)
	}
}

func TestOnlyAChangeOfThePerformanceOfTheAppReachesThePerformanceOfTheHost(t *testing.T) {
	cases := map[string][]settingsdomain.Setting{
		"a section of the app":               {setting(`{}`, "app", "performance")},
		"a setting of the app":               {setting(`"dark"`, "app", "appearance", "mode")},
		"a plugin setting named performance": {setting(`"high"`, "org.example.scans", "performance", "profile")},
	}

	for name, batch := range cases {
		host := &pluginHost{}

		newNotifier(host, nil, nil).Execute(t.Context(), batch)

		if len(host.profiles) != 0 {
			t.Errorf("%s: the host was given the profiles %v", name, host.profiles)
		}
	}
}

func TestAPerformanceChangeAfterAnotherSettingReachesTheHost(t *testing.T) {
	host := &pluginHost{}

	newNotifier(host, nil, nil).Execute(t.Context(), []settingsdomain.Setting{
		setting(`"dark"`, "app", "appearance", "mode"),
		setting(`"high"`, "app", "performance", "profile"),
	})

	if len(host.profiles) != 1 {
		t.Errorf("the host was given the profiles %v, want one", host.profiles)
	}
}

func TestAPluginSettingThatIsNoJSONIsSkippedAndTheRestIsGiven(t *testing.T) {
	host := &pluginHost{}

	newNotifier(host, nil, nil).Execute(t.Context(), []settingsdomain.Setting{
		setting(`{`, "org.example.scans", "depth"),
		setting(`3`, "org.example.scans", "width"),
	})

	if !slices.Equal(host.updates, []string{"org.example.scans.width"}) {
		t.Errorf("the updates are %v, want the width only", host.updates)
	}
}

func TestAPluginSettingThePluginRejectsIsReported(t *testing.T) {
	var reported []error
	notify := settings.NewNotifyPlugins(settings.NotifyPluginsDeps{
		Codec: jsonCodec{}, Apply: func(context.Context, string, string, any) error { return errRead }, Config: &pluginHost{},
		Report: func(err error) { reported = append(reported, err) },
	})

	notify.Execute(t.Context(), []settingsdomain.Setting{setting(`3`, "org.example.scans", "depth"), setting(`4`, "org.example.scans", "width")})

	if len(reported) != 2 || !errors.Is(reported[0], errRead) {
		t.Errorf("the reports are %v, want both rejections", reported)
	}
}

func TestAChangeOfTheChosenProviderReachesTheHost(t *testing.T) {
	host := &pluginHost{}
	chosen := settingsdomain.ProviderSettings{"speech": {"provider": "org.example.heron"}}
	notify := settings.NewNotifyPlugins(settings.NotifyPluginsDeps{
		Codec: jsonCodec{}, Apply: host.UpdatePluginSetting, Config: host,
		Settings: hostFile{read: settingsdomain.HostSettings{Providers: chosen}}, Resolve: settings.NewResolveCompute(getEightCores()),
	})

	notify.Execute(t.Context(), []settingsdomain.Setting{setting(`"org.example.heron"`, "app", "speech", "provider")})

	if len(host.providers) != 1 || host.providers[0].GetProvider("speech.dictate") != "org.example.heron" {
		t.Errorf("the host was given %v, want the chosen provider", host.providers)
	}
}
