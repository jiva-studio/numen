package core

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func readListedSettings(t *testing.T) []string {
	t.Helper()
	text, err := os.ReadFile("../ui/src/pages/settings/sections.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Sections []struct {
			Groups []struct {
				Settings []struct {
					Setting string `json:"setting"`
				} `json:"settings"`
			} `json:"groups"`
		} `json:"sections"`
	}
	if err := json.Unmarshal(text, &file); err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, section := range file.Sections {
		for _, group := range section.Groups {
			for _, one := range group.Settings {
				listed = append(listed, one.Setting)
			}
		}
	}
	return listed
}

func TestThePhoneAllowsTheSettingsTheSettingsScreenListsOfItsPlugins(t *testing.T) {
	ids, err := readPhonePlugins()
	if err != nil {
		t.Fatal(err)
	}
	keys := newPhoneSettingKeys(ids)
	listed := readListedSettings(t)
	// The switch of semantic search writes these settings, which sections.json does not list.
	searchSwitchKeys := []string{"enabled", "source", "connections"}

	for _, setting := range listed {
		cut := strings.LastIndex(setting, "/")
		if keys[setting[:cut]] != nil && !slices.Contains(keys[setting[:cut]], setting[cut+1:]) {
			t.Errorf("sections.json lists %s, which the phone does not allow", setting)
		}
	}
	for plugin, allowed := range keys {
		for _, key := range allowed {
			isSwitch := plugin == ids.search && slices.Contains(searchSwitchKeys, key)
			if !isSwitch && !slices.Contains(listed, plugin+"/"+key) {
				t.Errorf("the phone allows %s/%s, which sections.json does not list", plugin, key)
			}
		}
	}
}

func TestThePhoneReadsOnlyTheAllowedSettingsOfAPlugin(t *testing.T) {
	keys := newPhoneSettingKeys(phonePlugins{sync: "md.example.sync", agent: "md.example.agent", search: "md.example.search"})
	settings := `{"v":1,"app":{"theme":"dark"},` +
		`"md.example.sync":{"server":"https://sync.example.test","syncIntervalSeconds":300},` +
		`"md.example.search":{"enabled":true,"model":"small"}}`

	filtered, err := keys.filterSettings(settings)

	if err != nil || filtered != `{"md.example.search":{"enabled":true},"md.example.sync":{"syncIntervalSeconds":300}}` {
		t.Errorf("the phone read %s, %v", filtered, err)
	}
	if _, err := keys.filterSettings(`{"md.example.sync":"https://sync.example.test"}`); err == nil {
		t.Error("the settings of a plugin that are no object were read")
	}
}

func TestThePhoneLetsTheHistoryPluginChangeItsIndexAndListSwitches(t *testing.T) {
	ids, err := readPhonePlugins()
	if err != nil {
		t.Fatal(err)
	}
	keys := newPhoneSettingKeys(ids)
	if !keys.has([]string{ids.history, "searchEnabled"}) || !keys.has([]string{ids.history, "toolsEnabled"}) ||
		keys.has([]string{ids.history, "retentionUnit"}) {
		t.Fatalf("chat history settings: %v", keys[ids.history])
	}
}

func TestThePhoneReadsTheDeclarationsOfTheAllowedSettingsAlone(t *testing.T) {
	plugins := []*v1.PluginInfo{
		{
			Id:            "md.example.sync",
			Settings:      []*v1.PluginSetting{{Key: "server"}, {Key: "downloadOnDemand"}},
			SettingGroups: []*v1.PluginSettingGroup{{}},
		},
		{Id: "md.example.compute", Settings: []*v1.PluginSetting{{Key: "server"}}},
	}

	kept := newPhoneSettingKeys(phonePlugins{sync: "md.example.sync", agent: "md.example.agent", search: "md.example.search"}).
		filterPlugins(plugins)

	if len(kept) != 1 || kept[0].GetId() != "md.example.sync" || len(kept[0].GetSettings()) != 1 ||
		kept[0].GetSettings()[0].GetKey() != "downloadOnDemand" || kept[0].GetSettingGroups() != nil {
		t.Errorf("the phone read the plugins %v", kept)
	}
}
