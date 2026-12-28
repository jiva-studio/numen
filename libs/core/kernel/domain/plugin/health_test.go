package plugin_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func TestGetHealthAdmission_DecidesWhichItemAPluginKeepsAtTheLimit(t *testing.T) {
	warning := func(key string) plugin.HealthItem {
		return plugin.HealthItem{PluginID: "org.example.sync", Key: key, Severity: plugin.HealthWarning}
	}
	failure := func(key string) plugin.HealthItem {
		return plugin.HealthItem{PluginID: "org.example.sync", Key: key, Severity: plugin.HealthError}
	}
	cases := []struct {
		name    string
		own     []plugin.HealthItem
		item    plugin.HealthItem
		maxKeys int
		want    plugin.HealthAdmission
	}{
		{"below the limit", []plugin.HealthItem{warning("busy")}, warning("slow"), 2, plugin.HealthAdmission{IsAdmitted: true}},
		{"a key the plugin holds", []plugin.HealthItem{warning("busy"), warning("slow")}, failure("busy"), 2, plugin.HealthAdmission{IsAdmitted: true}},
		{"a new warning at the limit", []plugin.HealthItem{warning("busy"), failure("full")}, warning("slow"), 2, plugin.HealthAdmission{IsAdmitted: false}},
		{"a new error at the limit", []plugin.HealthItem{failure("full"), warning("busy"), warning("slow")}, failure("revoked"), 3, plugin.HealthAdmission{IsAdmitted: true, ReplacedKey: "busy"}},
		{"a new error when every item is an error", []plugin.HealthItem{failure("full"), failure("revoked")}, failure("update"), 2, plugin.HealthAdmission{IsAdmitted: false}},
	}
	for _, c := range cases {
		if got := plugin.GetHealthAdmission(c.own, c.item, c.maxKeys); got != c.want {
			t.Errorf("%s: admission = %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestIsSameHealthItem_ComparesTheParams(t *testing.T) {
	item := func(params map[string]string) plugin.HealthItem {
		return plugin.HealthItem{
			PluginID: "org.example.sync", Key: "upload", Severity: plugin.HealthError, Text: "health.upload", Params: params,
			Action: &plugin.HealthAction{Command: plugin.AppCommandOpenSettings},
		}
	}
	three := item(map[string]string{"count": "3"})

	if !plugin.IsSameHealthItem(three, item(map[string]string{"count": "3"})) {
		t.Error("two items with equal params are different")
	}
	for _, params := range []map[string]string{{"count": "4"}, {"count": "3", "vault": "Herbarium"}, nil} {
		if plugin.IsSameHealthItem(three, item(params)) {
			t.Errorf("an item with the params %v is the same as one with %v", params, three.Params)
		}
	}
}
