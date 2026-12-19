package settings

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Current is the settings file as JSON and at its current position, with the plugins and the app
// settings that go with the settings.
type Current struct {
	Written   string
	Version   uint64
	Path      string
	Plugins   []plugin.Info
	App       []plugin.Setting
	AppGroups []manifest.SettingGroup
}

// PluginInfosAt lists the plugins with the values in force of their settings resolved from stored, the values of each
// plugin by id and setting key, and not from the values the host applied so far.
type PluginInfosAt func(stored map[string]map[string]any) []plugin.Info

// Get reads every setting, the plugins and the settings the app declares. The plugins carry the values of the state
// the settings were read in, so that the answer stands for its version as a whole.
type Get struct {
	read            func() (settingsdomain.Snapshot, error)
	getPath         func() (string, error)
	listPlugins     PluginInfosAt
	listAppSettings func() []plugin.Setting
	listGroups      func() []manifest.SettingGroup
}

func NewGet(
	read func() (settingsdomain.Snapshot, error),
	getPath func() (string, error),
	listPlugins PluginInfosAt,
	listAppSettings func() []plugin.Setting,
	listGroups func() []manifest.SettingGroup,
) *Get {
	if listPlugins == nil {
		listPlugins = func(map[string]map[string]any) []plugin.Info { return nil }
	}
	if listAppSettings == nil {
		listAppSettings = func() []plugin.Setting { return nil }
	}
	if listGroups == nil {
		listGroups = func() []manifest.SettingGroup { return nil }
	}
	return &Get{
		read:            read,
		getPath:         getPath,
		listPlugins:     listPlugins,
		listAppSettings: listAppSettings,
		listGroups:      listGroups,
	}
}

func (u *Get) Execute() (Current, error) {
	snapshot, err := u.read()
	if err != nil {
		return Current{}, err
	}
	path, err := u.getPath()
	if err != nil {
		return Current{}, err
	}
	pluginInfos := u.listPlugins(snapshot.Plugins)
	app := u.listAppSettings()
	return Current{
		Written:   snapshot.Content,
		Version:   snapshot.Version,
		Path:      path,
		Plugins:   pluginInfos,
		App:       app,
		AppGroups: u.listGroups(),
	}, nil
}
