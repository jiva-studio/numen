package manifest

import (
	"fmt"
	"slices"
	"strings"
)

// TabSettings is the id of the default tab of the settings page. It always exists, comes first and holds the
// plain settings rows, and a plugin does not declare it.
const TabSettings = "settings"

// SettingsTab is a tab of the settings page besides the default one.
type SettingsTab struct {
	ID    string
	Title string
}

// SettingsTabs are the tabs of the settings page a plugin declares.
type SettingsTabs []SettingsTab

// Has reports whether the tab is the default tab or one the plugin declares.
func (s SettingsTabs) Has(id string) bool {
	return id == TabSettings || slices.ContainsFunc(s, func(tab SettingsTab) bool { return tab.ID == id })
}

// ListIssues returns every rule the tabs break, one error each.
func (s SettingsTabs) ListIssues() []error {
	var issues []error
	declared := map[string]bool{TabSettings: true}
	for _, tab := range s {
		switch {
		case strings.TrimSpace(tab.ID) == "":
			issues = append(issues, fmt.Errorf("%w: a tab has no id", ErrInvalidSettingsView))
		case declared[tab.ID]:
			issues = append(issues, fmt.Errorf("%w: the tab %q is declared twice or is the default tab", ErrInvalidSettingsView, tab.ID))
		}
		declared[tab.ID] = true
		if strings.TrimSpace(tab.Title) == "" {
			issues = append(issues, fmt.Errorf("%w: the tab %q has no title", ErrInvalidSettingsView, tab.ID))
		}
	}
	return issues
}
