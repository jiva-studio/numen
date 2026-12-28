package pluginhealth

import (
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
)

// ReportSearchSource lists a failed read of the description of the search source as the search item of
// the plugin behind the source.
type ReportSearchSource struct {
	items       Items
	handleError func(error)
}

// NewReportSearchSource returns the use case over the list. handleError receives the error of each failed read.
func NewReportSearchSource(items Items, handleError func(error)) *ReportSearchSource {
	return &ReportSearchSource{items: items, handleError: handleError}
}

// Execute sets the search item of the plugin, with the settings of the plugin as its action, and removes it for a
// read that succeeded.
func (u *ReportSearchSource) Execute(pluginID string, readErr error) {
	if readErr == nil {
		u.items.Remove(pluginID, plugin.HealthKeySearch)
		return
	}
	u.handleError(fmt.Errorf("search source of %s: %w", pluginID, readErr))
	text, params := "health.searchSourceFailed", map[string]string(nil)
	if silent, isSilent := errors.AsType[*searchsource.SilentError](readErr); isSilent {
		text, params = "health.searchSourceSilent", map[string]string{"plugin": silent.PluginID}
	}
	u.items.Set(plugin.HealthItem{
		PluginID: pluginID,
		Key:      plugin.HealthKeySearch,
		Severity: plugin.HealthError,
		Text:     text,
		Params:   params,
		Action: &plugin.HealthAction{
			Command: plugin.AppCommandOpenSettings,
			Values:  map[string]string{plugin.OpenSettingsPlugin: pluginID},
		},
	})
}
