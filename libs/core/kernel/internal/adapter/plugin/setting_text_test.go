package plugin_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func newScanner() manifest.Manifest {
	return manifest.Manifest{
		ID: "org.example.scanner",
		Settings: []manifest.Setting{
			{Key: "provider", Type: "enum", Title: "Provider", Default: "remote",
				Options: manifest.SettingOptions{{Value: "remote"}, {Value: "local"}}},
			{Key: "model", Type: "enum", Title: "Model", OptionsBy: &manifest.OptionsBy{
				Setting: "provider",
				Options: map[string]manifest.SettingOptions{
					"remote": {{Value: "big"}, {Value: "huge"}},
					"local":  {{Value: "small"}},
				},
			}},
			{Key: "url", Type: "string", Title: "URL", Default: "https://example.org",
				When: &manifest.Condition{Setting: "provider", Is: []string{"remote"}}},
		},
	}
}

func TestSettingsAreListedInTheOrderOfTheirDeclaration(t *testing.T) {
	settings := plugin.ListSettings(newScanner(), map[string]any{})

	var keys []string
	for _, one := range settings {
		keys = append(keys, one.Key)
	}
	if want := []string{"provider", "model", "url"}; !slices.Equal(keys, want) {
		t.Errorf("keys = %v, want %v", keys, want)
	}
}

func TestASettingCarriesTheOptionsInForceForTheValues(t *testing.T) {
	declared := newScanner()

	remote := plugin.ListSettings(declared, map[string]any{"provider": "remote"})
	local := plugin.ListSettings(declared, map[string]any{"provider": "local"})

	if got := listValues(remote[1].ActiveOptions); !slices.Equal(got, []string{"big", "huge"}) {
		t.Errorf("options under the remote provider = %v", got)
	}
	if got := listValues(local[1].ActiveOptions); !slices.Equal(got, []string{"small"}) {
		t.Errorf("options under the local provider = %v", got)
	}
}

func TestASettingWithoutOptionsByKeepsItsDeclaredOptions(t *testing.T) {
	settings := plugin.ListSettings(newScanner(), map[string]any{"provider": "local"})

	if got := listValues(settings[0].ActiveOptions); !slices.Equal(got, []string{"remote", "local"}) {
		t.Errorf("options = %v, want the declared ones", got)
	}
}

func TestMissingDependentOptionsUseTheDeclaredFallback(t *testing.T) {
	declared := newScanner()
	declared.Settings[1].Options = manifest.SettingOptions{{Value: "default"}}
	settings := plugin.ListSettings(declared, map[string]any{"provider": "unknown"})
	if got := listValues(settings[1].ActiveOptions); !slices.Equal(got, []string{"default"}) {
		t.Errorf("options = %v, want the declared fallback", got)
	}
}

func TestSettingVisibilityFollowsItsCondition(t *testing.T) {
	declared := newScanner()

	remote := plugin.ListSettings(declared, map[string]any{"provider": "remote"})
	local := plugin.ListSettings(declared, map[string]any{"provider": "local"})

	if !remote[2].IsShown || local[2].IsShown {
		t.Errorf("url shown under remote = %v, under local = %v, want true and false", remote[2].IsShown, local[2].IsShown)
	}
	if !local[0].IsShown {
		t.Error("a setting with no condition is hidden")
	}
}

func TestASettingCarriesItsDefaultAndItsValueAsJSON(t *testing.T) {
	settings := plugin.ListSettings(newScanner(), map[string]any{"provider": "local", "model": "small"})

	if settings[0].DefaultJSON != `"remote"` {
		t.Errorf("default = %s, want \"remote\"", settings[0].DefaultJSON)
	}
	if settings[1].DefaultJSON != "" {
		t.Errorf("default of a setting with none = %s, want empty", settings[1].DefaultJSON)
	}
	if settings[0].ValueJSON != `"local"` || settings[1].ValueJSON != `"small"` {
		t.Errorf("values = %s and %s, want \"local\" and \"small\"", settings[0].ValueJSON, settings[1].ValueJSON)
	}
	if settings[2].ValueJSON != "" {
		t.Errorf("value of a setting that holds none = %s, want empty", settings[2].ValueJSON)
	}
}

func TestSettingValuesAreFormattedAsTextOrJSON(t *testing.T) {
	got := plugin.FormatSettingValues(map[string]any{
		"name":  "scans",
		"depth": 3,
		"flag":  true,
		"tags":  []string{"a", "b"},
	})

	want := map[string]string{"name": "scans", "depth": "3", "flag": "true", "tags": `["a","b"]`}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("%s = %q, want %q", key, got[key], value)
		}
	}
	if len(got) != len(want) {
		t.Errorf("formatted %d values, want %d", len(got), len(want))
	}
}

func TestAValueThatCannotBeEncodedIsFormattedWithItsPrintedForm(t *testing.T) {
	got := plugin.FormatSettingValues(map[string]any{"channel": make(chan int)})

	if got["channel"] == "" {
		t.Error("a value JSON cannot encode was left out")
	}
}

func newChat() manifest.Manifest {
	return manifest.Manifest{
		ID: "org.example.chat",
		Settings: []manifest.Setting{
			{Key: "agents", Type: "connections", Title: "Agents", Operations: []string{"acp.task"}, Max: new(5.0), Discover: true},
			{Key: "models", Type: "connections", Title: "Models", Operations: []string{"llm.chat"}, Max: new(1.0)},
		},
	}
}

func getDiscoveryByKey(values map[string]any) map[string]bool {
	discovering := map[string]bool{}
	for _, one := range plugin.ListSettings(newChat(), values) {
		discovering[one.Key] = one.IsDiscovering
	}
	return discovering
}

func TestASettingThatDeclaresDiscoverDiscoversUntilThePersonTurnsItOff(t *testing.T) {
	if got := getDiscoveryByKey(map[string]any{}); !got["agents"] || got["models"] {
		t.Errorf("with no choice: %v, want agents only", got)
	}
	if got := getDiscoveryByKey(map[string]any{"discover": map[string]any{"agents": false}}); got["agents"] {
		t.Errorf("turned off: %v, want no discovery", got)
	}
	if got := getDiscoveryByKey(map[string]any{"discover": map[string]any{"models": true}}); got["models"] {
		t.Errorf("a setting that does not declare discover discovers: %v", got)
	}
	for _, choices := range []any{map[string]any{"agents": true}, map[string]any{"models": true}, map[string]any{"agents": "invalid"}} {
		if got := getDiscoveryByKey(map[string]any{"discover": choices}); !got["agents"] || got["models"] {
			t.Errorf("choices %v: %v, want discovery for agents only", choices, got)
		}
	}
}
