package settings_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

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
