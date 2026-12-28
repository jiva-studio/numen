package pluginhealth_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	pluginadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/locales"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"
)

func TestAFailedReadOfTheSearchSourceIsTheSearchItemUntilAReadSucceeds(t *testing.T) {
	items := pluginadapter.NewHealthList()
	var handled error
	report := pluginhealth.NewReportSearchSource(items, func(err error) { handled = err })

	unset := errors.New("choose a connection in the settings of Atlas")
	report.Execute(atlasID, unset)
	list := items.ListItems()
	if len(list) != 1 || list[0].Key != plugin.HealthKeySearch || list[0].PluginID != atlasID || list[0].Text != "health.searchSourceFailed" {
		t.Fatalf("items = %+v, want the search item of the plugin", list)
	}
	if !errors.Is(handled, unset) {
		t.Errorf("handled %v, want %v", handled, unset)
	}
	if action := list[0].Action; action == nil || action.Command != plugin.AppCommandOpenSettings || action.Values[plugin.OpenSettingsPlugin] != atlasID {
		t.Fatalf("action = %+v, want the settings of the plugin", list[0].Action)
	}

	silent := &searchsource.SilentError{PluginID: atlasID}
	report.Execute(atlasID, errors.Join(silent, errors.New("the process of Atlas ended")))
	silence := items.ListItems()[0]
	if got := locales.GetEnglishText(silence.Text, silence.Params); got != silent.Error() {
		t.Errorf("text = %q, want %q", got, silent.Error())
	}

	report.Execute(atlasID, nil)
	if list := items.ListItems(); len(list) != 0 {
		t.Errorf("items after a good read = %+v, want none", list)
	}
}
