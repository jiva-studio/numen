package core

import (
	"encoding/json"
	"slices"
	"strings"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// languageSetting is the setting of the core whose declaration lists the languages the settings screen offers. The
// phone keeps the chosen one itself.
const languageSetting = "appearance.language"

// phonePlugins are the ids, read from their manifests, of the built-in plugins whose settings the settings screen of
// the phone shows: Numen Sync, Numen Agent, Chat History, the Plex graph and semantic search.
type phonePlugins struct {
	sync    string
	agent   string
	plex    string
	search  string
	history string
	editors []string
}

// settingKeys names the settings the window of the phone reads and writes: the keys of each plugin, by plugin id, and those
// of the application, a key of which is its path joined with dots. They
// are the settings ui/src/pages/settings/sections.json lists for the built-in plugins, and the switch of semantic
// search (whether it is on and the connection it embeds through); a test holds them and the file the same. A settings
// JSON keeps of each plugin its allowed keys alone, and a plugin list keeps the plugins with allowed settings, each
// with the declarations of those settings alone, and of every other plugin its locales.
type settingKeys map[string][]string

// appOwner is the owner of the settings of the application.
const appOwner = "app"

func newPhoneSettingKeys(ids phonePlugins) settingKeys {
	keys := settingKeys{
		appOwner:  {speechProviderKey, "speech.language"},
		ids.sync:  {"downloadOnDemand"},
		ids.agent: {"temperature", "maxSteps"},
		ids.plex: {
			"references", "activateCreated", "activateLinked", "showPills", "alignToGrid", "lineThickness", "animationLength",
		},
		ids.search: {"minChunkLength", "chunkTokens", "enabled", "source", "connections"},
	}
	if ids.history != "" {
		keys[ids.history] = []string{"searchEnabled", "toolsEnabled"}
	}
	for _, id := range ids.editors {
		keys[id] = []string{"enabled"}
	}
	return keys
}

func (k settingKeys) has(path []string) bool {
	return len(path) > 1 && slices.Contains(k[path[0]], strings.Join(path[1:], "."))
}

func (k settingKeys) filterSettings(settingsJSON string) (string, error) {
	var owners map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settingsJSON), &owners); err != nil {
		return "", err
	}
	kept := map[string]map[string]json.RawMessage{}
	for plugin, keys := range k {
		// The window reads the settings of the application from their declarations.
		if plugin == appOwner {
			continue
		}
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
	filtered, err := json.Marshal(kept)
	// gomutants:disable-next-line RETURN_ERROR_NIL reason="the maps hold only values json.Unmarshal has just read, so Marshal of them never fails"
	return string(filtered), err
}

func (k settingKeys) filterApp(settings []*v1.PluginSetting) []*v1.PluginSetting {
	return slices.DeleteFunc(settings, func(one *v1.PluginSetting) bool {
		return one.GetKey() != languageSetting && !slices.Contains(k[appOwner], one.GetKey())
	})
}

func (k settingKeys) filterPlugins(plugins []*v1.PluginInfo) []*v1.PluginInfo {
	kept := make([]*v1.PluginInfo, 0, len(plugins))
	for _, one := range plugins {
		if k[one.GetId()] == nil {
			if len(one.GetLocales()) > 0 {
				kept = append(kept, &v1.PluginInfo{Id: one.GetId(), Locales: one.GetLocales()})
			}
			continue
		}
		one.Settings = k.filterDeclarations(one.GetId(), one.GetSettings())
		one.SettingGroups = nil
		kept = append(kept, one)
	}
	return kept
}

func (k settingKeys) filterDeclarations(owner string, settings []*v1.PluginSetting) []*v1.PluginSetting {
	return slices.DeleteFunc(settings, func(one *v1.PluginSetting) bool { return !slices.Contains(k[owner], one.GetKey()) })
}
