package pluginhealth

import (
	"slices"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// The settings page and the setting where a person chooses the search source.
const (
	searchSettingsPage = "search"
	searchSourceKey    = "search.source"
)

// unchosenSearchSourceText is the text of the search item of each plugin left unchosen.
const unchosenSearchSourceText = "Several plugins offer search by meaning. Choose one in Settings › Search."

// ReportUnchosenSearchSources lists, as the search item of each, the plugins that offer a search source while the
// setting search.source is unset and more than one does, and removes the items it listed once they are no longer
// unchosen.
type ReportUnchosenSearchSources struct {
	items  Items
	mu     sync.Mutex
	listed []string
}

// NewReportUnchosenSearchSources returns the use case over the list.
func NewReportUnchosenSearchSources(items Items) *ReportUnchosenSearchSources {
	return &ReportUnchosenSearchSources{items: items}
}

// Execute sets the search item of every plugin of unchosen, with the settings of the search source as its action, and
// removes the item of every plugin it listed before that unchosen does not hold.
func (u *ReportUnchosenSearchSources) Execute(unchosen []string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, pluginID := range u.listed {
		if !slices.Contains(unchosen, pluginID) {
			u.items.Remove(pluginID, plugin.HealthKeySearch)
		}
	}
	for _, pluginID := range unchosen {
		u.items.Set(plugin.HealthItem{
			PluginID: pluginID,
			Key:      plugin.HealthKeySearch,
			Severity: plugin.HealthWarning,
			Text:     unchosenSearchSourceText,
			Action: &plugin.HealthAction{
				Command: plugin.AppCommandOpenSettings,
				Values:  map[string]string{plugin.OpenSettingsPage: searchSettingsPage, plugin.OpenSettingsSetting: searchSourceKey},
			},
		})
	}
	u.listed = slices.Clone(unchosen)
}
