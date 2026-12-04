// Package settingshook runs the use cases the adapters of the settings call back: the themes the theme
// setting offers, the settings of the application the when conditions of the plugins read, and the
// refresh of the setting changes after a change of the connections.
package settingshook

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	themedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	themeusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/theme"
)

// Themes lists the themes for the options of the theme setting.
type Themes struct {
	list *themeusecase.ListThemes
}

// NewThemes returns the hook over the list of the themes.
func NewThemes(list *themeusecase.ListThemes) Themes {
	return Themes{list: list}
}

// ListThemes returns every theme the installation offers.
func (t Themes) ListThemes() []themedomain.Theme {
	return t.list.Execute()
}

// AppSettings lists the settings of the application for the when conditions of the plugins.
type AppSettings struct {
	list *settingsusecase.ListAppSettings
}

// NewAppSettings returns the hook over the list of the settings of the application.
func NewAppSettings(list *settingsusecase.ListAppSettings) AppSettings {
	return AppSettings{list: list}
}

// ListAppSettings returns the settings of the application with the values in force.
func (a AppSettings) ListAppSettings() []plugin.Setting {
	return a.list.Execute()
}

// Changes tells the readers of the setting changes what changed after a change of the connections.
type Changes struct {
	publish *settingsusecase.PublishSettingChanges
}

// NewChanges returns the hook over the setting changes.
func NewChanges(publish *settingsusecase.PublishSettingChanges) Changes {
	return Changes{publish: publish}
}

// RefreshChanges delivers every setting that differs from what the readers were last told.
func (c Changes) RefreshChanges() {
	c.publish.Refresh()
}
