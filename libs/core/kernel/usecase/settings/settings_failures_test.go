package settings_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	themedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

const unencodable = "unencodable"

var errUnencodable = errors.New("the value has no JSON")

// failingCodec is JSON that has no text for the string unencodable.
type failingCodec struct{ jsonCodec }

func (c failingCodec) Encode(value any) (string, error) {
	if value == any(unencodable) {
		return "", errUnencodable
	}
	return c.jsonCodec.Encode(value)
}

type fontRegistry map[string]manifest.SettingOptions

func (r fontRegistry) ListRegistryOptions(name string) (manifest.SettingOptions, bool) {
	options, found := r[name]
	return options, found
}

func newAppSettings(file *memoryFile, defaults stored) *settings.ListAppSettings {
	declared := appDeclarations{
		{Key: "appearance.theme", Default: "preset:day", Options: manifest.SettingOptions{{Value: "preset:day"}, {Value: "preset:night"}}},
		{Key: "editor.font", OptionsFrom: "fonts"},
	}
	fonts := fontRegistry{"fonts": {{Value: "Inter"}, {Value: "Lora"}}}
	return settings.NewListAppSettings(jsonCodec{}, file.ReadChecked, func() settings.StoredSettings { return defaults }, declared, fonts)
}

func TestTheAppSettingsAreListedInTheirOrderWithTheValueTheDefaultAndTheOptions(t *testing.T) {
	file := &memoryFile{current: stored{values: map[string]any{"app.appearance.theme": "preset:night"}}}
	defaults := stored{values: map[string]any{"app.appearance.theme": "preset:day", "app.editor.font": "Inter"}}

	got := newAppSettings(file, defaults).Execute()

	if len(got) != 2 || got[0].Key != "appearance.theme" || got[1].Key != "editor.font" {
		t.Fatalf("the settings are %+v, want the theme then the font", got)
	}
	theme, font := got[0], got[1]
	if theme.ValueJSON != `"preset:night"` || theme.DefaultJSON != `"preset:day"` || !theme.IsShown || len(theme.ActiveOptions) != 2 {
		t.Errorf("the theme is %+v, want preset:night over preset:day with its two options shown", theme)
	}
	if font.ValueJSON != "" || font.DefaultJSON != "" || len(font.ActiveOptions) != 2 || font.ActiveOptions[1].Value != "Lora" {
		t.Errorf("the font is %+v, want no value, no default and the options of the registry", font)
	}
}

func TestTheAppSettingsOfAFileThatCannotBeReadAreTheDefaults(t *testing.T) {
	file := &memoryFile{current: stored{values: map[string]any{"app.appearance.theme": "preset:night"}}, failure: errRead}
	defaults := stored{values: map[string]any{"app.appearance.theme": "preset:day"}}

	got := newAppSettings(file, defaults).Execute()

	if len(got) != 2 || got[0].ValueJSON != `"preset:day"` {
		t.Errorf("the settings are %+v, want the theme of the defaults", got)
	}
}

func TestTheAppearanceOfAFileThatCannotBeReadIsAnError(t *testing.T) {
	file := &memoryFile{failure: errRead}

	got, err := settings.NewReadAppearance(file.ReadUnchecked).Execute()

	if !errors.Is(err, errRead) || got != (themedomain.Appearance{}) {
		t.Errorf("the appearance is %+v and the error %v, want none and the reason", got, err)
	}
}

func TestAnAppearanceWithAValueThatHasNoJSONWritesNothing(t *testing.T) {
	file := &memoryFile{}
	declared := [][]string{{"app", "appearance", "theme"}, {"app", "appearance", "mode"}}
	write := settings.NewWriteSettings(settings.NewCheckSettings(jsonCodec{}, declare(declared...), nil, none.PluginSettings{}), file, refreshRecorder{new([]string)})

	err := settings.NewWriteAppearance(failingCodec{}, write).Execute(themedomain.Appearance{ThemeName: unencodable, Mode: themedomain.Light})

	if !errors.Is(err, errUnencodable) {
		t.Errorf("the error is %v, want the one of the codec", err)
	}
	if len(file.writes) != 0 {
		t.Errorf("the file took %+v", file.writes)
	}
}

func TestAValueAPluginChangesThatHasNoJSONIsNotSaved(t *testing.T) {
	host := &pluginHost{}
	file := &memoryFile{}
	write := settings.NewWriteSettings(settings.NewCheckSettings(jsonCodec{}, declare([]string{"org.example.scans", "depth"}), nil, host), file, refreshRecorder{new([]string)})
	apply := settings.NewApplyToPlugins(settings.ApplyToPluginsDeps{
		Codec: failingCodec{}, Config: host, Write: write, Notify: newNotifier(host, nil, nil), Hosts: &settings.HostSubscriptions{},
	})
	apply.Execute(t.Context(), nil, plugin.Performance{Profile: "fast"})

	err := host.persist("org.example.scans", "depth", unencodable)

	if !errors.Is(err, errUnencodable) || len(file.writes) != 0 {
		t.Errorf("the error is %v and the writes %+v, want the reason and nothing written", err, file.writes)
	}
}

// connectionsUnreadable is a settings file whose connections section cannot be read.
type connectionsUnreadable struct{ stored }

func (connectionsUnreadable) GetConnectionsJSON() (string, error) { return "", errRead }

func TestTheValuesThatCanBeListedAreListedWithTheFailuresOfTheRest(t *testing.T) {
	values := stored{values: map[string]any{
		"app.appearance.theme":       "preset:night",
		"org.example.scans.depth":    unencodable,
		"org.example.scans.discover": true,
	}}
	app := appDeclarations{{Key: "appearance.theme"}}
	plugins := pluginInfos{{ID: "org.example.scans", Settings: []plugin.Setting{{Key: "depth"}}}}
	list := settings.NewListSettingValues(failingCodec{}, func() (settings.StoredSettings, error) {
		return connectionsUnreadable{values}, nil
	}, nil, app, plugins)

	got, err := list.Execute()

	if !errors.Is(err, errUnencodable) || !errors.Is(err, errRead) {
		t.Errorf("the error is %v, want the value with no JSON and the unreadable connections", err)
	}
	want := settingsdomain.Values{
		key("app", "appearance", "theme"):    `"preset:night"`,
		key("org.example.scans", "enabled"):  `true`,
		key("org.example.scans", "discover"): `true`,
	}
	if len(got) != len(want) {
		t.Errorf("the values are %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%q = %q, want %q", k, got[k], v)
		}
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

func TestGetFailsWhenThePathOfTheFileCannotBeFound(t *testing.T) {
	get := settings.NewGet(read, func() (string, error) { return "", errRead }, nil, nil, nil)

	got, err := get.Execute()

	if !errors.Is(err, errRead) || got.Written != "" {
		t.Errorf("the settings are %+v and the error %v, want none and the reason", got, err)
	}
}

func TestAWriteThatFailsRefreshesNoReader(t *testing.T) {
	var events []string
	file := &memoryFile{failure: errRead}

	_, err := newWriter(file, none.PluginSettings{}, &events).Write([]settingsdomain.Setting{{Path: []string{"app", "appearance", "theme"}, JSON: `"preset:night"`}})

	if !errors.Is(err, errRead) || slices.Contains(events, "refresh events") {
		t.Errorf("the error is %v and the events %v, want the reason and no refresh", err, events)
	}
}

func TestEverySubscriberOfThePluginChangesIsSignaled(t *testing.T) {
	var changes settings.PluginChanges
	first, endFirst := changes.Subscribe()
	second, endSecond := changes.Subscribe()
	defer endSecond()

	changes.Signal()

	for name, signals := range map[string]<-chan struct{}{"first": first, "second": second} {
		select {
		case <-signals:
		default:
			t.Errorf("the %s subscriber got no signal", name)
		}
	}
	endFirst()
	changes.Signal()
	select {
	case <-second:
	default:
		t.Error("the second subscriber got no signal after the first ended")
	}
}

func TestSignalsBeforeASubscriberReadsArriveAsOne(t *testing.T) {
	var changes settings.PluginChanges
	signals, end := changes.Subscribe()
	defer end()

	changes.Signal()
	changes.Signal()

	<-signals
	select {
	case <-signals:
		t.Error("the subscriber got a second signal for the same wait")
	default:
	}
}

// keeper records what the plugin host is asked to keep, in the events of the runtime.
type keeper struct{ runtime *pluginRuntime }

func (k keeper) Keep(context.Context, string) { k.runtime.events = append(k.runtime.events, "keep") }

func (k keeper) Drop(context.Context, string) { k.runtime.events = append(k.runtime.events, "drop") }

func (k keeper) Release(context.Context, string) {
	k.runtime.events = append(k.runtime.events, "release")
}

func newKeepingApplier(r *pluginRuntime) *settings.ApplyPluginSetting {
	return settings.NewApplyPluginSetting(settings.ApplyPluginSettingDeps{
		Values: r, Stopper: r, Failures: r, Listeners: r, Push: r, Health: r.health, Keeper: keeper{runtime: r}, Sources: r, Announcer: r,
	})
}

func TestDisablingAPluginDropsItFromTheKeeperFirst(t *testing.T) {
	runtime := newPluginRuntime()

	if err := newKeepingApplier(runtime).Execute(t.Context(), "org.example.scans", settingsdomain.HostFieldEnabled, false); err != nil {
		t.Fatal(err)
	}

	want := []string{"replace enabled", "announce off", "drop", "stop", "remove sources", "clear failure", "refresh listeners", "notify"}
	if !slices.Equal(runtime.events, want) {
		t.Errorf("events = %v, want %v", runtime.events, want)
	}
}

func TestAnEnabledFlagThatChangesTheDependenciesDoesNotStopThePlugin(t *testing.T) {
	runtime := newPluginRuntime()
	runtime.changesDeps = true

	if err := newKeepingApplier(runtime).Execute(t.Context(), "org.example.scans", settingsdomain.HostFieldEnabled, true); err != nil {
		t.Fatal(err)
	}

	if slices.Contains(runtime.events, "stop") {
		t.Errorf("events = %v, want no stop", runtime.events)
	}
}

func TestTheKeepFlagWithoutAKeeperIsOnlyStored(t *testing.T) {
	runtime := newPluginRuntime()

	if err := newApplier(runtime).Execute(t.Context(), "org.example.scans", settingsdomain.HostFieldKept, true); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(runtime.events, []string{"replace kept"}) {
		t.Errorf("events = %v, want the value stored only", runtime.events)
	}
}

func TestTheKeepFlagTurnedOffReleasesThePlugin(t *testing.T) {
	runtime := newPluginRuntime()

	if err := newKeepingApplier(runtime).Execute(t.Context(), "org.example.scans", settingsdomain.HostFieldKept, false); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(runtime.events, "release") || slices.Contains(runtime.events, "keep") {
		t.Errorf("events = %v, want the plugin released", runtime.events)
	}
}
