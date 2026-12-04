// Package settingswiring wires the settings file, its change feed and the themes.
package settingswiring

import (
	"cmp"
	"fmt"
	"strconv"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/theme"
	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	machinedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/naming"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	themedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwatch"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/settingevents"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/themefiles"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginmanifest"
	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	themeusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/theme"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Parts wires the settings, setting change events and themes of an installation.
type Parts struct {
	SettingsPath  string
	ThemesPath    string
	RegistryPath  string
	Watches       *vaultwatch.Hub
	SettingsFiles *settingsadapter.Files
	SettingEvents *settingevents.Events

	PluginChanges   *settingsusecase.PluginChanges
	Infos           themefiles.PluginHost
	Declarations    SettingDeclarer
	ConnectionTypes connectionport.Types
	PluginInfos     settingsusecase.PluginInfos
	Checks          settingsusecase.PluginSettings
	Detection       connectionport.DetectedConnections
	HandleError     func(error)
}

func CreateSettings(c Parts) (settingsadapter.File, error) {
	path, err := GetSettingsFile(c)
	if err != nil {
		return settingsadapter.File{}, err
	}
	return CreateSettingsStore(c).ReadCheckedAt(path)
}
func GetDeclarations(c Parts) settingsdomain.Declarations {
	return func(owner string) ([]manifest.Setting, bool) {
		if owner == settingsdomain.AppOwner {
			return settingsadapter.GetAppDeclaration(), true
		}
		return c.Declarations.GetPluginSettingDeclarations(owner)
	}
}

func getRegistries(c Parts) settingsdomain.Registries {
	themes := getThemeRegistry(c).GetNames()
	return settingsadapter.AddDetectedRegistries(func(name string) ([]string, bool) {
		if name == settingsdomain.RegistryConnections {
			ids, err := CreateSettingsStore(c).ListConnectionIDs()
			if err != nil {
				c.HandleError(err)
				return nil, false
			}
			return ids, true
		}
		return themes(name)
	}, c.ConnectionTypes, c.Detection)
}

func getThemeRegistry(c Parts) settingsadapter.RegistryOptions {
	return settingsadapter.BuildThemeRegistry(func() []themedomain.Theme { return listThemes(c) })
}

func listThemes(c Parts) []themedomain.Theme {
	files, err := openThemeFiles(c)
	if err != nil {
		c.HandleError(err)
	}
	return themeusecase.NewListThemes(getThemeSources(c, files)).Execute()
}

func ListAppSettings(c Parts) []plugindomain.Setting {
	return settingsusecase.NewListAppSettings(settingsadapter.JSONCodec{}, CreateSettingsStore(c), settingsadapter.Defaults{}, settingsadapter.AppDeclaration{}, getThemeRegistry(c)).Execute()
}

func SyncSetting(c Parts) naming.SyncSetting {
	return func() naming.SyncTitleAndFilename {
		target, err := CreateSettings(c)
		if err != nil {
			c.HandleError(fmt.Errorf("read settings: %w", err))
		}
		return naming.SyncTitleAndFilename(target.Sync())
	}
}

func WriteLogLevel(c Parts) func(domainlogs.Level) error {
	write := OpenWriteSettings(c)
	return func(level domainlogs.Level) error {
		return write.Execute([]settingsdomain.Setting{{Path: []string{settingsdomain.AppOwner, "logging", "level"}, JSON: strconv.Quote(level.String())}})
	}
}

func GetSettingsWriter(c Parts) func(entries []settingsdomain.Setting) error {
	return OpenWriteSettings(c).Execute
}

func GetSettingsFile(c Parts) (string, error) {
	return settingsadapter.LocateFile(c.SettingsPath, c.RegistryPath)
}

func OpenWatchSettings(c Parts) *settingsusecase.WatchSettingChanges {
	return settingsusecase.NewWatchSettingChanges(func() (<-chan []settingsdomain.Setting, func()) { return GetFeed(c).Subscribe() })
}

func CreateSettingsStore(c Parts) *settingsadapter.Store {
	var declared settingsdomain.Declarations
	if c.PluginInfos != nil {
		declared = GetDeclarations(c)
	}
	return settingsadapter.NewStore(c.SettingsFiles, func() (string, error) { return GetSettingsFile(c) }, declared, getRegistries(c))
}

func OpenWriteSettings(c Parts) *settingsusecase.WriteSettings {
	check := settingsusecase.NewCheckSettings(settingsadapter.JSONCodec{}, GetDeclarations(c), getRegistries(c), cmp.Or[settingsusecase.PluginSettings](c.Checks, none.PluginSettings{}))
	return settingsusecase.NewWriteSettings(check, CreateSettingsStore(c), GetFeed(c))
}
func CreateThemeService(c Parts, interfaceScale, textScale float64, say func(string)) (*theme.Service, error) {
	files, err := openThemeFiles(c)
	sources := getThemeSources(c, files)
	read := settingsusecase.NewReadAppearance(CreateSettingsStore(c)).Execute
	write := settingsusecase.NewWriteAppearance(settingsadapter.JSONCodec{}, OpenWriteSettings(c)).Execute
	store := settingsadapter.NewAppearanceStore(read, write, say)
	sizes := themeusecase.NewScales(interfaceScale, textScale)
	return theme.NewService(
		themeusecase.NewGetThemes(sources, store, store, sizes, themeusecase.Bounds(settingsadapter.GetInterfaceScaleBounds()), themeusecase.Bounds(settingsadapter.GetTextScaleBounds())),
		themeusecase.NewReadTheme(sources), themeusecase.NewWriteAppearance(sources, store, store, sizes),
		themeusecase.NewWatchThemes(sources, files, 0, getPluginChangeSubscriber(c)),
	), err
}
func getThemeSources(c Parts, files themefiles.Files) themeusecase.Sources {
	return themeusecase.Sources{Presets: files, Own: files, Plugins: themefiles.NewPluginThemes(c.Infos)}
}

func openThemeFiles(c Parts) (themefiles.Files, error) {
	if folder, isSet := settingsadapter.LocateThemes(c.ThemesPath, c.RegistryPath); isSet {
		return themefiles.OpenAt(folder, c.Watches.GetShared())
	}
	return themefiles.Open(c.Watches.GetShared())
}

func GetPluginPerformance(compute machinedomain.ResolvedCompute, provider string) plugindomain.Performance {
	return plugindomain.Performance{Provider: provider, Profile: compute.Profile, Threads: compute.CoreBudget, Nice: compute.Nice}
}
func getPluginChangeSubscriber(c Parts) themeusecase.PluginChangeSubscriber {
	if c.PluginChanges == nil {
		return nil
	}
	return c.PluginChanges.Subscribe
}

func GetFeed(c Parts) *settingsusecase.PublishSettingChanges {
	infos := cmp.Or[settingsusecase.PluginInfos](c.PluginInfos, none.PluginInfos{})
	list := settingsusecase.NewListSettingValues(settingsadapter.JSONCodec{}, CreateSettingsStore(c), settingsadapter.Defaults{}, settingsadapter.AppDeclaration{}, infos)
	return settingsusecase.NewPublishSettingChanges(list, settingsusecase.PublishDeps{
		Broker: c.SettingEvents, Watcher: settingevents.FileWatcher{Hub: c.Watches.GetShared()}, Report: c.HandleError,
		GetPath:     func() (string, error) { return GetSettingsFile(c) },
		AddDetected: func(values settingsdomain.Values) { settingsadapter.AddDetectedConnectionIDs(values, c.Detection) },
	})
}

// SettingDeclarer names the settings the manifests of the plugins declare.
type SettingDeclarer interface {
	// GetPluginSettingDeclarations returns the settings the manifest of the plugin declares, and
	// false for a plugin the host does not know.
	GetPluginSettingDeclarations(pluginID string) ([]manifest.Setting, bool)
}

func GetWhenConfig(settingsDeps Parts, plugins pluginmanifest.PluginLister) pluginport.WhenConfig {
	return settingsadapter.WhenConfig{
		ListAppSettings: func() []plugindomain.Setting { return ListAppSettings(settingsDeps) },
		ListPlugins:     plugins.GetPluginInfos,
	}
}

func OpenGetSettings(s Parts) *settingsusecase.Get {
	return settingsusecase.NewGet(CreateSettingsStore(s).ReadJSON, s.Infos.GetPluginInfos, func() []plugindomain.Setting { return ListAppSettings(s) }, settingsadapter.GetAppSettingGroups)
}
