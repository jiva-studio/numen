// Package container is the composition root: the only place that selects which
// concrete adapter satisfies which port.
//
// Use cases above it work with the interfaces in core/port. To replace the index or
// the vault reader, only this package and its parts under internal/ change.
package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vaultabsent"

	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/settingevents"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/sourcehealth"
	windowhistory "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/history"
	windowlogs "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/logs"

	machinedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/machine"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/clock"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwatch"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/themefiles"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"

	keyfileusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/keyfile"

	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
)

// Paths are the files and folders the user may point somewhere else. An empty path means the platform's
// own location.
type Paths struct {
	IndexPath       string
	RegistryPath    string
	ServiceDir      string
	SettingsPath    string
	ThemesPath      string
	PluginCachePath string
	SocketPath      string
}

// Scales are the sizes of the interface and of the text; zero means the settings decide.
type Scales struct {
	InterfaceScale, TextScale float64
}

// Machine is what the hardware allows the installation to use.
type Machine struct {
	ResolvedCompute machinedomain.ResolvedCompute
}

// Config holds the launch settings and the resolved machine plan. HasNoTrash is set for a device without a trash that a
// person can open: the folder of an erased vault is deleted.
type Config struct {
	Paths
	ShouldRebuildIndex bool
	SafeMode           bool
	Absent             bool
	HasNoTrash         bool
	Scales             Scales
	HistorySize        int64
	machine            Machine
}

// Resources holds the services shared by the parts of one installation.
type Resources struct {
	PluginCatalog catalog.Config
	KeyFile       keyfileusecase.File
	Stores        identity.Stores
	ErrorHandler  window.ErrorHandler
	now           vaultwiring.Clock
	chunks        *sourcebridge.ChunkTokens
	TextReaders   textport.Readers

	vault         sharedVault
	settingFiles  *settingsadapter.Files
	settingEvents *settingevents.Events
	subscriptions settingsusecase.Subscriptions
	logEntries    *logfiles.Entries
	links         *devicelink.Links
	absentFiles   vaultport.AbsentFiles
}

// sharedVault holds what every vault of one installation shares: the write locks and the watches.
type sharedVault struct {
	locks   *vaultwriter.Locks
	watches *vaultwatch.Hub
}

// SetKeys sets the key store of res. The identity record is read from store once and kept until it is written
// through Resources.Stores.Keys. What depends on the presence of the identity follows the new store once the
// progress GetIdentityProgress returns tells its change.
func SetKeys(res *Resources, store pluginport.KeyStore) {
	res.Stores.Keys = identity.CacheKeys(store)
}

// SetSettingDefaults gives settings of the application, by key, the defaults of the application that is built, such as the
// plugin it ships for an operation. It is called before the settings are read.
func SetSettingDefaults(res *Resources, defaults map[string]string) {
	res.settingFiles.SetDefaults(defaults)
}

// GetIdentityProgress returns what the identity use cases of the installation have in progress.
func GetIdentityProgress(res *Resources) *identity.Progress { return res.Stores.Progress }

func NewResources() *Resources {
	gate := identity.NewCreateGate()
	return &Resources{
		chunks:        &sourcebridge.ChunkTokens{},
		vault:         sharedVault{locks: vaultwriter.NewLocks(), watches: vaultwatch.NewHub()},
		settingFiles:  settingsadapter.NewFiles(),
		settingEvents: settingevents.New(),
		subscriptions: settingsusecase.Subscriptions{Changes: settingsusecase.PluginChanges{}, Hosts: settingsusecase.HostSubscriptions{}},
		logEntries:    logfiles.NewEntries(),
		Stores:        identity.Stores{CreateGate: gate, Progress: identity.NewProgressWithGate(gate)},
		links:         devicelink.NewLinks(),
	}
}

func getLogEntries(res *Resources) *logfiles.Entries {
	if res.logEntries != nil {
		return res.logEntries
	}
	return logfiles.NewEntries()
}

// PreparePluginHost selects the installation's roles and applies its launch mode.
func PreparePluginHost(exec *PluginExecution, prefs *PluginPreferences, endpoints *PluginEndpoints, safeMode bool) (*PluginExecution, *PluginPreferences, *PluginEndpoints) {
	exec = getPluginExecution(exec)
	exec.Runtime.SetSafeMode(safeMode)
	return exec, getPluginPreferences(prefs), getPluginEndpoints(endpoints)
}

// GetMachine returns the machine plan resolved from the settings.
func (c Config) GetMachine() Machine { return c.machine }

func getPluginExecution(exec *PluginExecution) *PluginExecution {
	if exec == nil {
		return newAbsentExecution(plugindomain.NotInstalled, nil)
	}
	return exec
}

func getPluginPreferences(prefs *PluginPreferences) *PluginPreferences {
	if prefs == nil {
		return newAbsentPreferences()
	}
	return prefs
}

func getPluginEndpoints(endpoints *PluginEndpoints) *PluginEndpoints {
	if endpoints == nil {
		return newAbsentEndpoints()
	}
	return endpoints
}

func getRunningExecution(exec *PluginExecution, safeMode bool) *PluginExecution {
	if safeMode {
		return newAbsentExecution(plugindomain.Disabled, plugindomain.ErrSafeMode)
	}
	return getPluginExecution(exec)
}

// GetClock returns the clock every use case assembled here is handed.
func GetClock(res *Resources) vaultwiring.Clock {
	if res.now != nil {
		return res.now
	}
	return clock.System{}
}

// NewErrorLog returns the function that writes an error to the log beside the index as an error record with
// message. A failure to write it goes to the ErrorHandler of res.
func NewErrorLog(c Config, res *Resources, message string) func(error) {
	return windowlogs.ReportError(openOptionalRecordLog(c.IndexPath, res), nil, message)
}

func getErrorHandler(indexPath string, res *Resources) window.ErrorHandler {
	return windowlogs.ReportError(openOptionalRecordLog(indexPath, res), res.ErrorHandler, "Background operation failed")
}

func createSettingsWiring(c Config, exec *PluginExecution, prefs *PluginPreferences, res *Resources) settingswiring.Parts {
	runtime := getPluginExecution(exec).Runtime
	prefs = getPluginPreferences(prefs)
	return settingswiring.Parts{
		SettingsPath:    c.SettingsPath,
		ThemesPath:      c.ThemesPath,
		RegistryPath:    c.RegistryPath,
		Watches:         res.vault.watches,
		SettingsFiles:   res.settingFiles,
		Feeds:           settingevents.Feeds{File: res.settingEvents, Host: prefs.views.Enabled},
		PluginChanges:   &res.subscriptions.Changes,
		PluginThemes:    themefiles.NewPluginThemes(runtime.Listing, prefs.views.LinkedFiles),
		Declarations:    prefs.configuration.pluginSettingDeclarer,
		ConnectionTypes: prefs.views.Connections,
		PluginInfos:     prefs.views.Infos,
		PluginStates:    prefs.views.Infos,
		Checks:          prefs.views.Checks,
		Detection:       prefs.detection,
		HandleError:     getErrorHandler(c.IndexPath, res),
	}
}

func buildVaultSearch(c Config, exec *PluginExecution, prefs *PluginPreferences, res *Resources, texts *vaultwiring.TextVersions) (settingswiring.Parts, vaultwiring.IndexPlan, vaultwiring.Parts) {
	// texts are the text versions the open made over its index, or nil where it makes none.
	exec = getPluginExecution(exec)
	settings := createSettingsWiring(c, exec, prefs, res)
	base := vaultwiring.OpenAccess(getVaultLocations(c.Paths), GetClock(res), res.vault.locks, res.vault.watches, texts, settings.HandleError)
	base.Readers, base.AbsentFiles = vaultabsent.Wrap(base.Readers, res.absentFiles, exec.Runtime.Resolver.CanServe), res.absentFiles
	plan := vaultwiring.IndexPlan{
		ChunkPolicy:        vaultwiring.ChunkPolicy{Chunks: res.chunks, Profiles: exec.Runtime.Resolver},
		ShouldRebuildIndex: c.ShouldRebuildIndex,
		VaultReaders:       base.Readers, Writers: base.Writers, TextReaders: vaultwiring.GetTextReaders(res.TextReaders, texts), HandleError: settings.HandleError,
	}
	base.FollowSetting = settingswiring.FollowSetting(settings)
	base = setVaultSearch(base, plan.ChunkPolicy)
	base.RecordLog = openOptionalRecordLog(base.IndexPath, res)
	return settings, plan, base
}

func recordHistory(plan vaultwiring.IndexPlan, v vaultwiring.Parts, db *vaultwiring.Index, limits history.Limits) (vaultwiring.IndexPlan, vaultwiring.Parts) {
	v = vaultwiring.RecordHistory(v, db, limits)
	plan.Writers = v.Writers
	return plan, v
}

func newHistoryTrims(c Config, res *Resources, v vaultwiring.Parts, db *vaultwiring.Index, limits history.Limits) *windowhistory.Trims {
	return windowhistory.NewTrims(vaultwiring.NewKeepHistoryTrimmed(v, db, limits), getErrorHandler(c.IndexPath, res))
}

func setVaultSearch(v vaultwiring.Parts, chunks vaultwiring.ChunkPolicy) vaultwiring.Parts {
	v.ChunkPolicy = chunks
	return v
}

func openIndexedVault(plan vaultwiring.IndexPlan, v vaultwiring.Parts, db *vaultwiring.Index, exec *PluginExecution) (vaultwiring.IndexPlan, vaultwiring.Parts) {
	v = openVaultTextVersions(v, db, exec, plan.ChunkPolicy)
	plan.TextReaders = vaultwiring.GetTextReaders(plan.TextReaders, v.TextVersions)
	plan.DeleteLostTexts = vaultwiring.NewDeleteLostTexts(v, db, exec.Runtime.Listing)
	return plan, v
}

func openVaultTextVersions(v vaultwiring.Parts, db *vaultwiring.Index, exec *PluginExecution, chunks vaultwiring.ChunkPolicy) vaultwiring.Parts {
	v.TextVersions = vaultwiring.NewTextVersions(vaultwiring.TextVersionDeps{
		Options: v.Options, Clock: v.Clock, AbsentFiles: v.AbsentFiles, Report: getDataWake(exec),
	}, exec.Runtime.Listing, db)
	return setVaultSearch(v, chunks)
}

func newSourceBinding(exec *PluginExecution, safeMode bool, endpoints *PluginEndpoints, res *Resources, handleError func(error)) vaultwiring.SourceOpener {
	runtime := getRunningExecution(exec, safeMode).Runtime
	binding := sourcebridge.Binding{
		Activator:    runtime.Starter,
		Plugins:      sourcebridge.PluginAccess{CapabilityResolver: runtime.Resolver, PluginLister: runtime.Listing, ConfigWatcher: runtime.ConfigWatcher},
		Descriptions: getPluginEndpoints(endpoints).sourceDescriptions,
		Chunks:       res.chunks,
		Clock:        GetClock(res),
	}
	follow := pluginhealth.NewFollowSearchSource(pluginhealth.NewReportSearchSource(exec.Health, handleError))
	return sourcehealth.NewOpener(binding.OpenSource, follow).OpenSource
}

func newPluginInstall(c Config, prefs *PluginPreferences, endpoints *PluginEndpoints, res *Resources) pluginInstall {
	prefs = getPluginPreferences(prefs)
	return pluginInstall{
		Licenses: prefs.views.Declarations, Configuration: prefs.configuration, OperationTitles: prefs.views.Connections,
		PluginCachePath: c.PluginCachePath,
		ServiceDir:      c.ServiceDir,
		SafeMode:        c.SafeMode,
		Endpoints:       getPluginEndpoints(endpoints),
		PluginCatalog:   res.PluginCatalog,
		Keys:            identity.SharedKeys{Store: res.Stores.Keys, CreateLock: res.Stores.CreateGate},
	}
}
