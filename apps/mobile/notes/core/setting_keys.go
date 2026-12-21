package core

import (
	"encoding/json"
	"slices"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// listedSettingKeys are the settings the settings screen of the phone lists in ui/src/pages/settings/sections.json,
// by plugin id; a test holds the two the same.
var listedSettingKeys = settingKeys{
	"md.numen.views.plex.graph": {
		"references", "activateCreated", "activateLinked", "showPills", "alignToGrid", "lineThickness", "animationLength",
	},
	"md.numen.sync":               {"downloadOnDemand", "syncIntervalSeconds", "removalDelaySeconds"},
	"md.numen.engines.embeddings": {"minChunkLength", "chunkTokens"},
	"md.numen.agents.numen":       {"temperature", "maxTokens", "maxSteps"},
}

// searchSettingKeys are the settings of the search plugin the window writes to turn semantic search on and off: whether
// it is on and the connection it embeds through.
var searchSettingKeys = []string{"enabled", "source", "connections"}

// settingKeys names the settings the window of the phone reads and writes: the keys of each plugin, by plugin id.
type settingKeys map[string][]string

// newPhoneSettingKeys is what the settings screen lists and the switch of semantic search of the plugin searchPluginID.
func newPhoneSettingKeys(searchPluginID string) settingKeys {
	keys := settingKeys{}
	for plugin, listed := range listedSettingKeys {
		keys[plugin] = slices.Clone(listed)
	}
	keys[searchPluginID] = append(keys[searchPluginID], searchSettingKeys...)
	return keys
}

// has reports whether the key path names one allowed setting of a plugin.
func (k settingKeys) has(path []string) bool {
	return len(path) == 2 && slices.Contains(k[path[0]], path[1])
}

// narrowSettings keeps of the settings JSON only the allowed settings of each plugin.
func (k settingKeys) narrowSettings(settingsJSON string) (string, error) {
	var owners map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settingsJSON), &owners); err != nil {
		return "", err
	}
	kept := map[string]map[string]json.RawMessage{}
	for plugin, keys := range k {
		raw, isSet := owners[plugin]
		if !isSet {
			continue
		}
		var values map[string]json.RawMessage
		if err := json.Unmarshal(raw, &values); err != nil {
			return "", err
		}
		own := map[string]json.RawMessage{}
		for _, key := range keys {
			if value, isSet := values[key]; isSet {
				own[key] = value
			}
		}
		kept[plugin] = own
	}
	narrowed, err := json.Marshal(kept)
	// gomutants:disable-next-line RETURN_ERROR_NIL reason="the maps hold only values json.Unmarshal has just read, so Marshal of them never fails"
	return string(narrowed), err
}

// narrowPlugins keeps the plugins with allowed settings, each with the declarations of those settings alone.
func (k settingKeys) narrowPlugins(plugins []*v1.PluginInfo) []*v1.PluginInfo {
	kept := slices.DeleteFunc(plugins, func(one *v1.PluginInfo) bool { return k[one.GetId()] == nil })
	for _, one := range kept {
		one.Settings = slices.DeleteFunc(one.GetSettings(), func(setting *v1.PluginSetting) bool {
			return !slices.Contains(k[one.GetId()], setting.GetKey())
		})
		one.SettingGroups = nil
	}
	return kept
}
