package settings_test

import (
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func TestTheConfigOfAConditionIsTheResolvedValueOrTheDefaultOfEachSetting(t *testing.T) {
	t.Parallel()
	app := []plugin.Setting{
		{Key: "editor.lineNumbers", DefaultJSON: "false", ValueJSON: "true"},
		{Key: "nothing"},
		{Key: "invalid", ValueJSON: "{"},
		{Key: "theme", DefaultJSON: `"dusk"`},
	}
	plugins := []plugin.Info{{ID: "org.example.scans", Settings: []plugin.Setting{
		{Key: "isAutomatic", DefaultJSON: "false", ValueJSON: "true"},
		{Key: "pages", DefaultJSON: "3"},
	}}}

	got := settings.BuildWhenConfig(app, plugins)

	want := map[string]any{
		"app": map[string]any{"editor": map[string]any{"lineNumbers": true}, "theme": "dusk"},
		"org": map[string]any{"example": map[string]any{"scans": map[string]any{"isAutomatic": true, "pages": float64(3)}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("config = %v, want %v", got, want)
	}
}

func TestWhenConfigReadsApplicationAndPluginValues(t *testing.T) {
	t.Parallel()
	path := write(t, `{"app":{"appearance":{"mode":"dark"},"naming":{"syncTitleAndFilename":false}}}`)
	source := settings.WhenConfig{
		Store: newStoreAt(path),
		ListPlugins: func() []plugin.Info {
			return []plugin.Info{{ID: "org.example", Settings: []plugin.Setting{
				{Key: "enabled", ValueJSON: "true"},
			}}}
		},
	}
	config := source.GetWhenConfig()
	app, ok := config["app"].(map[string]any)
	if !ok {
		t.Fatalf("application config = %v", config["app"])
	}
	if appearance, ok := app["appearance"].(map[string]any); !ok || appearance["mode"] != "dark" {
		t.Errorf("appearance = %v, want dark mode", app["appearance"])
	}
	if naming, ok := app["naming"].(map[string]any); !ok || naming["syncTitleAndFilename"] != false {
		t.Errorf("naming = %v, want title sync disabled", app["naming"])
	}
	want := map[string]any{"example": map[string]any{"enabled": true}}
	if !reflect.DeepEqual(config["org"], want) {
		t.Errorf("plugin config = %v, want %v", config["org"], want)
	}
}

func TestWhenConfigUsesDefaultsAfterAReadError(t *testing.T) {
	t.Parallel()
	source := settings.WhenConfig{Store: newStoreAt(write(t, `{"app":`))}
	config := source.GetWhenConfig()
	app, ok := config["app"].(map[string]any)
	if !ok {
		t.Fatalf("application config = %v", config["app"])
	}
	if appearance, ok := app["appearance"].(map[string]any); !ok || appearance["mode"] != "system" {
		t.Errorf("appearance = %v, want the default mode", app["appearance"])
	}
	if naming, ok := app["naming"].(map[string]any); !ok || naming["syncTitleAndFilename"] != true {
		t.Errorf("naming = %v, want title sync enabled", app["naming"])
	}
}

func TestWhenConfigWithoutSourcesIsEmpty(t *testing.T) {
	t.Parallel()
	if config := (settings.WhenConfig{}).GetWhenConfig(); len(config) != 0 {
		t.Errorf("config = %v, want none", config)
	}
}
