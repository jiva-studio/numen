package pluginhealth

import (
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
)

// ReportSearchSource lists a failed read of the description of the search source as the search item of
// the plugin behind the source.
type ReportSearchSource struct {
	items Items
}

// NewReportSearchSource returns the use case over the list.
func NewReportSearchSource(items Items) *ReportSearchSource {
	return &ReportSearchSource{items: items}
}

// Execute sets the search item of the plugin, with the error as its text and the settings of the plugin
// as its action, and removes it for a read that succeeded.
func (u *ReportSearchSource) Execute(pluginID string, readErr error) {
	if readErr == nil {
		u.items.Remove(pluginID, plugin.HealthKeySearch)
		return
	}
	text, detail := plugin.FitHealthText(readErr.Error())
	var params map[string]string
	if silent, isSilent := errors.AsType[*searchsource.SilentError](readErr); isSilent {
		text, detail, params = "health.searchSourceSilent", "", map[string]string{"plugin": silent.PluginID}
	}
	u.items.Set(plugin.HealthItem{
		PluginID: pluginID,
		Key:      plugin.HealthKeySearch,
		Severity: plugin.HealthError,
		Text:     text,
		Detail:   detail,
		Params:   params,
		Action: &plugin.HealthAction{
			Command: plugin.AppCommandOpenSettings,
			Values:  map[string]string{plugin.OpenSettingsPlugin: pluginID},
		},
	})
}
