package settings_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

func newWriter(file *memoryFile, plugins settings.PluginSettings, events *[]string) *settings.WriteSettings {
	declared := declare([]string{"app", "appearance", "theme"}, []string{"org.example.scans", "isAutomatic"})
	return settings.NewWriteSettings(settings.NewCheckSettings(jsonCodec{}, declared, nil, plugins), file, refreshRecorder{events})
}

// The file is writes first, and the readers of the changes are notified after it.
func TestWriteSettingsWritesTheFileThenRefreshesTheEvents(t *testing.T) {
	var events []string
	file := &memoryFile{events: &events}

	err := newWriter(file, none.PluginSettings{}, &events).Execute([]settingsdomain.Setting{{Path: []string{"app", "appearance", "theme"}, JSON: `"preset:night"`}})

	if err != nil || !slices.Equal(events, []string{"write file", "refresh events"}) {
		t.Fatalf("err = %v, events = %v", err, events)
	}
	if len(file.writes) != 1 || file.writes[0].JSON != `"preset:night"` {
		t.Errorf("writes = %+v", file.writes)
	}
}

// A setting no owner declares, a value that is no JSON and a value its plugin refuses all leave the
// file as it was and notify no reader.
func TestWriteSettingsRefusesWhatCannotBeReadBack(t *testing.T) {
	reason := errors.New("not a boolean")
	cases := map[string]struct {
		entries []settingsdomain.Setting
		host    settings.PluginSettings
	}{
		"undeclared": {[]settingsdomain.Setting{{Path: []string{"app", "nothing"}, JSON: `1`}}, nil},
		"not JSON":   {[]settingsdomain.Setting{{Path: []string{"app", "appearance", "theme"}, JSON: `{`}}, nil},
		"one of two": {[]settingsdomain.Setting{
			{Path: []string{"app", "appearance", "theme"}, JSON: `"preset:night"`},
			{Path: []string{"app", "nothing"}, JSON: `1`},
		}, nil},
		"plugin refuses": {[]settingsdomain.Setting{{Path: []string{"org.example.scans", "isAutomatic"}, JSON: `"yes"`}}, &pluginHost{reason: reason}},
	}
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			var events []string
			file := &memoryFile{events: &events}

			err := newWriter(file, one.host, &events).Execute(one.entries)

			if !errors.Is(err, settingsdomain.ErrNotASetting) {
				t.Errorf("err = %v, want ErrNotASetting", err)
			}
			if len(events) != 0 {
				t.Errorf("events = %v, want none", events)
			}
		})
	}
}

// A plugin setting is checked by the plugin that owns it, with the value decoded.
func TestCheckSettingsAsksThePluginThatOwnsTheSetting(t *testing.T) {
	host := &pluginHost{}
	check := settings.NewCheckSettings(jsonCodec{}, declare([]string{"org.example.scans", "isAutomatic"}), nil, host)

	err := check.Execute([]settingsdomain.Setting{{Path: []string{"org.example.scans", "isAutomatic"}, JSON: `true`}})

	if err != nil || !slices.Equal(host.checks, []string{"org.example.scans.isAutomatic"}) {
		t.Fatalf("err = %v, checks = %v", err, host.checks)
	}
}

// A write that was persisted and cannot be read back answers an error that says the settings are
// written, and the plugins are notified all the same.
func TestWriteSettingsFailsWhenThePersistedFileCannotBeRead(t *testing.T) {
	var events []string
	reason := errors.New("the file is not valid")
	file := &memoryFile{events: &events, readFailure: reason}

	_, err := newWriter(file, none.PluginSettings{}, &events).Write([]settingsdomain.Setting{{Path: []string{"app", "appearance", "theme"}, JSON: `"preset:night"`}})

	if !errors.Is(err, reason) || !strings.Contains(err.Error(), "are written") {
		t.Errorf("err = %v, want one that says the settings are written and wraps %v", err, reason)
	}
	if !slices.Equal(events, []string{"write file", "refresh events"}) {
		t.Errorf("events = %v, want the write and the refresh", events)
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
