package plugin

import (
	"encoding/json"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// listSettings returns the settings the manifest declares as a window draws them, in the order of
// the declaration. The options in force, whether the setting is shown and the stored value are
// resolved under values, the values the plugin has now.
func listSettings(declared manifest.Manifest, values map[string]any) []plugindomain.Setting {
	settings := make([]plugindomain.Setting, 0, len(declared.Settings))
	for _, one := range declared.Settings {
		defaultJSON := ""
		if one.Default != nil {
			if encoded, err := json.Marshal(one.Default); err == nil {
				defaultJSON = string(encoded)
			}
		}
		setting := plugindomain.NewSetting(one, defaultJSON, one.Options)
		setting.ActiveOptions = declared.Settings.GetOptions(one, values)
		if len(setting.ActiveOptions) == 0 {
			setting.ActiveOptions = setting.Options
		}
		setting.IsShown = declared.Settings.IsShown(one, values)
		setting.IsDiscovering = isDiscovering(one, values)
		if value, ok := values[one.Key]; ok {
			if encoded, err := json.Marshal(value); err == nil {
				setting.ValueJSON = string(encoded)
			}
		}
		settings = append(settings, setting)
	}
	return settings
}

// formatSettingValues returns the values as text: a string stays as it is and any other value is
// its JSON.
func formatSettingValues(values map[string]any) map[string]string {
	formatted := make(map[string]string, len(values))
	for key, value := range values {
		if text, ok := value.(string); ok {
			formatted[key] = text
			continue
		}
		if encoded, err := json.Marshal(value); err == nil {
			formatted[key] = string(encoded)
		} else {
			formatted[key] = fmt.Sprint(value)
		}
	}
	return formatted
}

func isDiscovering(declared manifest.Setting, values map[string]any) bool {
	if !declared.Discover {
		return false
	}
	choices, isObject := values[manifest.SettingDiscover].(map[string]any)
	if !isObject {
		return true
	}
	if choice, isSet := choices[declared.Key].(bool); isSet {
		return choice
	}
	return true
}
