package settingswiring

import (
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
)

// NewHistoryLimits returns the limits of the history the settings file sets. A size other than zero replaces the
// size the file sets.
func NewHistoryLimits(c Parts, size int64) *settingsadapter.HistoryLimits {
	return settingsadapter.NewHistoryLimits(CreateSettingsStore(c), size, c.HandleError)
}
