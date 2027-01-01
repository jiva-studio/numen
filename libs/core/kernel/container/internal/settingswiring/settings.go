// Package settingswiring wires the settings file, its change feed and the themes.
package settingswiring

import (
	"cmp"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/theme"
	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/naming"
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

// PluginInfos lists plugins with their applied settings or the values in the settings file.
type PluginInfos interface {
	settingsusecase.PluginInfos
	settingsusecase.PluginStates
}

// Parts wires the settings, setting change events and themes of an installation.
type Parts struct {
	SettingsPath  string
	ThemesPath    string
	RegistryPath  string
	Watches       *vaultwatch.Hub
	SettingsFiles *settingsadapter.Files
	Feeds         settingevents.Feeds

	PluginChanges   *settingsusecase.PluginChanges
	Infos           pluginmanifest.PluginLister
	PluginThemes    themefiles.PluginThemes
	Declarations    SettingDeclarer
	ConnectionTypes connectionport.Types
	PluginInfos     PluginInfos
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
			return c.SettingsFiles.GetDeclaration().GetAppDeclaration(), true
		}
		return c.Declarations.GetPluginSettingDeclarations(owner)
	}
}

func getRegistries(c Parts) settingsdomain.Registries {
	options := getOptionRegistry(c).GetNames()
	detected := settingsadapter.AddDetectedRegistries(func(name string) ([]string, bool) {
		if name == settingsdomain.RegistryConnections {
			ids, err := CreateSettingsStore(c).ListConnectionIDs()
			if err != nil {
				c.HandleError(err)
				return nil, false
			}
			return ids, true
		}
		return options(name)
	}, c.ConnectionTypes, c.Detection)
	return settingsadapter.AddOtherTargetsRegistry(detected, func() []string { return c.Declarations.ListPluginsOfOtherTargets() })
}

func getOptionRegistry(c Parts) settingsadapter.RegistryOptions {
	return getThemeRegistry(c).AddFallback(settingsadapter.BuildProviderRegistry(c.ConnectionTypes))
}

func getThemeRegistry(c Parts) settingsadapter.RegistryOptions {
	folder := themefiles.NewFolder(func() (themefiles.Files, error) { return openThemeFiles(c) }, c.HandleError)
	return settingsadapter.BuildThemeRegistry(func() []themedomain.Theme {
		return themedomain.ListThemes(folder.ListPresets(), c.PluginThemes.ListThemes(), folder.ListOwnThemes())
	})
}

func newListAppSettings(c Parts) *settingsusecase.ListAppSettings {
	return settingsusecase.NewListAppSettings(settingsadapter.JSONCodec{}, newCheckedReader(CreateSettingsStore(c)), newDefaults(c), c.SettingsFiles.GetDeclaration(), getOptionRegistry(c))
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

func reportReadErrors(read settingsusecase.UncheckedReader, report func(error)) settingsusecase.UncheckedReader {
	return func() (settingsusecase.StoredSettings, error) {
		stored, err := read()
		if err != nil {
			report(err)
		}
		return stored, err
	}
}

func newDefaults(c Parts) settingsusecase.Defaults {
	return func() settingsusecase.StoredSettings { return c.SettingsFiles.GetDeclaration().GetDefaults() }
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
	var enabled settingsusecase.ChangeSubscriber
	if c.Feeds.Host != nil {
		enabled = c.Feeds.Host.Subscribe
	}
	return settingsusecase.NewWatchSettingChanges(GetFeed(c).Subscribe, enabled)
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

type themeWarnings func(text string, params map[string]string)

func (w themeWarnings) WarnTheme(text string, params map[string]string) {
	if w != nil {
		w(text, params)
	}
}

func CreateThemeService(c Parts, interfaceScale, textScale float64, warn func(text string, params map[string]string)) (*theme.Service, error) {
	files, err := openThemeFiles(c)
	sources := getThemeSources(c, files)
	stored := reportReadErrors(newUncheckedReader(CreateSettingsStore(c)), c.HandleError)
	read := appearanceReader(settingsusecase.NewReadAppearance(stored).Execute)
	write := appearanceWriter(settingsusecase.NewWriteAppearance(settingsadapter.JSONCodec{}, OpenWriteSettings(c)).Execute)
	warnings := themeWarnings(warn)
	sizes := themeusecase.NewScales(interfaceScale, textScale)
	declaration := c.SettingsFiles.GetDeclaration()
	return theme.NewService(
		themeusecase.NewGetThemes(sources, read, warnings, sizes, themeusecase.Bounds(declaration.GetInterfaceScaleBounds()), themeusecase.Bounds(declaration.GetTextScaleBounds())),
		themeusecase.NewReadTheme(sources), themeusecase.NewWriteAppearance(sources, write, warnings, sizes),
		themeusecase.NewWatchThemes(sources, files, 0, getPluginChangeSubscriber(c)),
	), err
}
func getThemeSources(c Parts, files themefiles.Files) themeusecase.Sources {
	return themeusecase.Sources{Presets: files, Own: files, Plugins: c.PluginThemes}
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
	list := settingsusecase.NewListSettingValues(settingsadapter.JSONCodec{}, newCheckedReader(CreateSettingsStore(c)), newDefaults(c), c.SettingsFiles.GetDeclaration(), infos)
	return settingsusecase.NewPublishSettingChanges(list, settingsusecase.PublishDeps{
		Broker: c.Feeds.File, Watcher: settingevents.FileWatcher{Hub: c.Watches.GetShared()}, Detected: c.Detection, Report: c.HandleError,
		GetPath:     func() (string, error) { return GetSettingsFile(c) },
		AddDetected: func(values settingsdomain.Values) { settingsadapter.AddDetectedConnectionIDs(values, c.Detection) },
	})
}

// SettingDeclarer names the settings the manifests of the plugins declare.
type SettingDeclarer interface {
	// GetPluginSettingDeclarations returns the settings the manifest of the plugin declares, and
	// false for a plugin the host does not know.
	GetPluginSettingDeclarations(pluginID string) ([]manifest.Setting, bool)
	// ListPluginsOfOtherTargets returns the ids of the installed plugins that do not run in this application.
	ListPluginsOfOtherTargets() []string
}

func GetWhenConfig(settingsDeps Parts, plugins pluginmanifest.PluginLister) pluginport.WhenConfig {
	return settingsadapter.WhenConfig{
		Store:       CreateSettingsStore(settingsDeps),
		ListPlugins: plugins.GetPluginInfos,
	}
}

func OpenGetSettings(s Parts) *settingsusecase.Get {
	var listPlugins settingsusecase.PluginInfosAt
	if s.PluginInfos != nil {
		listPlugins = s.PluginInfos.GetPluginInfosAt
	}
	return settingsusecase.NewGet(CreateSettingsStore(s).ReadJSON, CreateSettingsStore(s).GetPath, listPlugins, newListAppSettings(s).Execute, s.SettingsFiles.GetDeclaration().GetAppSettingGroups)
}

// GetProviderReader returns the reading of the plugin the person chose for an operation of the application.
func GetProviderReader(c Parts) func(operation string) (string, error) {
	store := CreateSettingsStore(c)
	return func(operation string) (string, error) {
		providers, err := store.ReadProviderSettings()
		return providers.GetProvider(operation), err
	}
}
