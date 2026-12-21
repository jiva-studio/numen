package core

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestThePhoneAllowsTheSettingsTheSettingsScreenLists(t *testing.T) {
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
	listed := settingKeys{}
	for _, section := range file.Sections {
		for _, group := range section.Groups {
			for _, one := range group.Settings {
				cut := strings.LastIndex(one.Setting, "/")
				listed[one.Setting[:cut]] = append(listed[one.Setting[:cut]], one.Setting[cut+1:])
			}
		}
	}
	if !maps.EqualFunc(listed, listedSettingKeys, slices.Equal) {
		t.Errorf("sections.json lists %v, the phone allows %v", listed, listedSettingKeys)
	}
}

func TestThePhoneReadsOnlyTheAllowedSettingsOfAPlugin(t *testing.T) {
	keys := newPhoneSettingKeys("md.example.search")

	narrowed, err := keys.narrowSettings(`{"v":1,"app":{"theme":"dark"},"md.numen.sync":{"server":"https://sync.example.test","syncIntervalSeconds":300},"md.example.search":{"enabled":true,"model":"small"}}`)

	if err != nil || narrowed != `{"md.example.search":{"enabled":true},"md.numen.sync":{"syncIntervalSeconds":300}}` {
		t.Errorf("the phone read %s, %v", narrowed, err)
	}
	if _, err := keys.narrowSettings(`{"md.numen.sync":"https://sync.example.test"}`); err == nil {
		t.Error("the settings of a plugin that are no object were read")
	}
}

func TestThePhoneReadsTheDeclarationsOfTheAllowedSettingsAlone(t *testing.T) {
	plugins := []*v1.PluginInfo{
		{Id: "md.numen.sync", Settings: []*v1.PluginSetting{{Key: "server"}, {Key: "downloadOnDemand"}}, SettingGroups: []*v1.PluginSettingGroup{{}}},
		{Id: "md.numen.compute", Settings: []*v1.PluginSetting{{Key: "server"}}},
	}

	kept := newPhoneSettingKeys("md.example.search").narrowPlugins(plugins)

	if len(kept) != 1 || kept[0].GetId() != "md.numen.sync" || len(kept[0].GetSettings()) != 1 ||
		kept[0].GetSettings()[0].GetKey() != "downloadOnDemand" || kept[0].GetSettingGroups() != nil {
		t.Errorf("the phone read the plugins %v", kept)
	}
}
