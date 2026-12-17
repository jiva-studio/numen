package pluginhealth_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	pluginadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"
)

func TestEverySourceLeftUnchosenHasASearchItemThatOpensTheSearchSettings(t *testing.T) {
	items := pluginadapter.NewHealthList()
	report := pluginhealth.NewReportUnchosenSearchSources(items)

	report.Execute([]string{atlasID, gazetteID})

	list := items.ListItems()
	if len(list) != 2 {
		t.Fatalf("items = %+v, want one for each source", list)
	}
	for _, item := range list {
		if item.Key != plugin.HealthKeySearch || item.Severity != plugin.HealthWarning || item.Text == "" {
			t.Errorf("item = %+v, want a search warning", item)
		}
		action := item.Action
		if action == nil || action.Command != plugin.AppCommandOpenSettings ||
			action.Values[plugin.OpenSettingsPage] != "search" || action.Values[plugin.OpenSettingsSetting] != "search.source" {
			t.Errorf("action = %+v, want the setting search.source on the search page", action)
		}
	}
}

func TestTheItemsOfUnchosenSourcesGoOnceASourceIsChosen(t *testing.T) {
	items := pluginadapter.NewHealthList()
	report := pluginhealth.NewReportUnchosenSearchSources(items)
	report.Execute([]string{atlasID, gazetteID})

	report.Execute(nil)

	if list := items.ListItems(); len(list) != 0 {
		t.Errorf("items after the choice = %+v, want none", list)
	}
}
