// Package settingswiring wires the settings file, its change feed and the themes.
package settingswiring

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/theme"
	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/naming"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	themedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwatch"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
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
		if settingsdomain.IsAppOwner(owner) {
			return settingsadapter.GetAppDeclaration(), true
		}
		return c.Declarations.GetPluginSettingDeclarations(owner)
	}
}

func getRegistries(c Parts) settingsdomain.Registries {
	named := getRegistryOptions(c).GetNames()
	return settingsadapter.AddDetectedRegistries(func(name string) ([]string, bool) {
		if name == settingsdomain.RegistryConnections {
			ids, err := CreateSettingsStore(c).ListConnectionIDs()
			if err != nil {
				c.HandleError(err)
				return nil, false
			}
			return ids, true
		}
		return named(name)
	}, c.ConnectionTypes, c.Detection)
}

func getRegistryOptions(c Parts) settingsadapter.RegistryOptions {
	return settingsadapter.JoinRegistries(getThemeRegistry(c), settingsadapter.BuildSearchSourceRegistry(bridge.CapabilitySearchSource, func() []plugin.Info {
		return c.Infos.GetPluginInfos()
	}))
}

// ReadSearchSource returns the value of the setting search.source: a plugin id, searchsource.NoSource, or empty where
// it is unset. A plugin id that no installed plugin answers to is left out of force with a notice, and reads as unset.
func ReadSearchSource(c Parts) func() (string, error) {
	return func() (string, error) {
		file, err := CreateSettingsStore(c).ReadCheckedFile()
		if err != nil {
			return "", fmt.Errorf("read the search source setting: %w", err)
		}
		return settingsadapter.GetSearchSource(file), nil
	}
}

// ListSearchSources returns the ids of the installed plugins that declare search.source.
func ListSearchSources(c Parts) func() []string {
	return func() []string {
		var ids []string
		for _, info := range c.Infos.GetPluginInfos() {
			if slices.Contains(info.Capabilities, bridge.CapabilitySearchSource) {
				ids = append(ids, info.ID)
			}
		}
		return ids
	}
}

func getThemeRegistry(c Parts) settingsadapter.RegistryOptions {
	folder := themefiles.NewFolder(func() (themefiles.Files, error) { return openThemeFiles(c) }, c.HandleError)
	plugins := themefiles.NewPluginThemes(c.Infos)
	return settingsadapter.BuildThemeRegistry(func() []themedomain.Theme {
		return themedomain.ListThemes(folder.ListPresets(), plugins.ListThemes(), folder.ListOwnThemes())
	})
}

func newListAppSettings(c Parts) *settingsusecase.ListAppSettings {
	return settingsusecase.NewListAppSettings(settingsadapter.JSONCodec{}, newCheckedReader(CreateSettingsStore(c)), getDefaultSettings, settingsadapter.AppDeclaration{}, getRegistryOptions(c))
}

func newCheckedReader(store *settingsadapter.Store) settingsusecase.CheckedReader {
	return func() (settingsusecase.StoredSettings, error) {
		file, err := store.ReadChecked()
		if err != nil {
			return nil, err
		}
		return file, nil
	}
}

func newUncheckedReader(store *settingsadapter.Store) settingsusecase.UncheckedReader {
	return func() (settingsusecase.StoredSettings, error) {
		file, err := store.ReadUnchecked()
		if err != nil {
			return nil, err
		}
		return file, nil
	}
}

func getDefaultSettings() settingsusecase.StoredSettings {
	return settingsadapter.Defaults{}.GetDefaults()
}

func FollowSetting(c Parts) naming.FollowSetting {
	return func() naming.FollowTitle {
		target, err := CreateSettings(c)
		if err != nil {
			c.HandleError(fmt.Errorf("read settings: %w", err))
		}
		return naming.FollowTitle(target.Sync())
	}
}

func WriteLogLevel(c Parts) func(domainlogs.Level) error {
	return settingsusecase.NewWriteLogLevel(OpenWriteSettings(c)).Execute
}

func GetSettingsWriter(c Parts) func(entries []settingsdomain.Setting) error {
	return OpenWriteSettings(c).Execute
}

func GetSettingsFile(c Parts) (string, error) {
	return settingsadapter.LocateFile(c.SettingsPath, c.RegistryPath)
}

func OpenWatchSettings(c Parts) *settingsusecase.WatchSettingChanges {
	return settingsusecase.NewWatchSettingChanges(GetFeed(c).Subscribe)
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

type appearanceReader func() (themedomain.Appearance, error)

func (r appearanceReader) ReadAppearance() (themedomain.Appearance, error) { return r() }

type appearanceWriter func(themedomain.Appearance) error

func (w appearanceWriter) WriteAppearance(selected themedomain.Appearance) error { return w(selected) }

type themeWarnings func(string)

func (w themeWarnings) WarnTheme(text string) {
	if w != nil {
		w(text)
	}
}

func CreateThemeService(c Parts, interfaceScale, textScale float64, say func(string)) (*theme.Service, error) {
	files, err := openThemeFiles(c)
	sources := getThemeSources(c, files)
	read := appearanceReader(settingsusecase.NewReadAppearance(newUncheckedReader(CreateSettingsStore(c))).Execute)
	write := appearanceWriter(settingsusecase.NewWriteAppearance(settingsadapter.JSONCodec{}, OpenWriteSettings(c)).Execute)
	warnings := themeWarnings(say)
	sizes := themeusecase.NewScales(interfaceScale, textScale)
	return theme.NewService(
		themeusecase.NewGetThemes(sources, read, warnings, sizes, themeusecase.Bounds(settingsadapter.GetInterfaceScaleBounds()), themeusecase.Bounds(settingsadapter.GetTextScaleBounds())),
		themeusecase.NewReadTheme(sources), themeusecase.NewWriteAppearance(sources, write, warnings, sizes),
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

func getPluginChangeSubscriber(c Parts) themeusecase.PluginChangeSubscriber {
	if c.PluginChanges == nil {
		return nil
	}
	return c.PluginChanges.Subscribe
}

func GetFeed(c Parts) *settingsusecase.PublishSettingChanges {
	infos := cmp.Or[settingsusecase.PluginInfos](c.PluginInfos, none.PluginInfos{})
	list := settingsusecase.NewListSettingValues(settingsadapter.JSONCodec{}, newCheckedReader(CreateSettingsStore(c)), getDefaultSettings, settingsadapter.AppDeclaration{}, infos)
	return settingsusecase.NewPublishSettingChanges(list, settingsusecase.PublishDeps{
		Broker: c.SettingEvents, Watcher: settingevents.FileWatcher{Hub: c.Watches.GetShared()}, Detected: c.Detection, Report: c.HandleError,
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
		Store:       CreateSettingsStore(settingsDeps),
		ListPlugins: plugins.GetPluginInfos,
	}
}

func OpenGetSettings(s Parts) *settingsusecase.Get {
	return settingsusecase.NewGet(CreateSettingsStore(s).ReadJSON, CreateSettingsStore(s).GetPath, s.Infos.GetPluginInfos, newListAppSettings(s).Execute, settingsadapter.GetAppSettingGroups)
}
