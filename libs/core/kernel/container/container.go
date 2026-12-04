// Package container is the composition root: the only place that selects which
// concrete adapter satisfies which port.
//
// Use cases above it work with the interfaces in core/port. To replace the index or
// the vault reader, only this package and its parts under internal/ change.
package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vaultabsent"

	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/settingevents"

	windowlogs "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/logs"

	machinedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/machine"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/clock"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwatch"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"

	keyfileusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/keyfile"
	logsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"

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
}

// Scales are the sizes of the interface and of the text; zero means the settings decide.
type Scales struct {
	InterfaceScale, TextScale float64
}

// Machine is what the hardware allows the installation to use.
type Machine struct {
	ResolvedCompute machinedomain.ResolvedCompute
}

// Config holds the launch settings and the resolved machine plan.
type Config struct {
	Paths
	ShouldRebuildIndex bool
	SafeMode           bool
	Absent             bool
	Scales             Scales
	machine            Machine
}

// Resources holds the services shared by the parts of one installation.
type Resources struct {
	PluginCatalog catalog.Config
	KeyFile       keyfileusecase.File
	Stores        identity.Stores
	ErrorHandler  window.ErrorHandler
	Now           vaultwiring.Clock
	Chunks        *note.ChunkTokens
	TextReaders   textport.Readers

	vault         sharedVault
	settingFiles  *settingsadapter.Files
	settingEvents *settingevents.Events
	subscriptions settingsusecase.Subscriptions
	logEntries    *logsusecase.Entries
	identity      sharedIdentity
	absentFiles   vaultport.AbsentFiles
}

// sharedIdentity holds what the identity use cases of one installation share: what they have in progress and the
// gate that lets one of them create the identity at a time.
type sharedIdentity struct {
	progress   *identity.Progress
	createGate identity.CreateGate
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

// GetIdentityProgress returns what the identity use cases of the installation have in progress.
func GetIdentityProgress(res *Resources) *identity.Progress { return res.identity.progress }

func NewResources() *Resources {
	gate := identity.NewCreateGate()
	return &Resources{
		Chunks:        &note.ChunkTokens{},
		vault:         sharedVault{locks: vaultwriter.NewLocks(), watches: vaultwatch.NewHub()},
		settingFiles:  settingsadapter.NewFiles(),
		settingEvents: settingevents.New(),
		subscriptions: settingsusecase.Subscriptions{Changes: settingsusecase.PluginChanges{}, Hosts: settingsusecase.HostSubscriptions{}},
		logEntries:    logsusecase.NewEntries(),
		identity:      sharedIdentity{progress: identity.NewProgressWithGate(gate), createGate: gate},
	}
}

func getLogEntries(res *Resources) *logsusecase.Entries {
	if res.logEntries != nil {
		return res.logEntries
	}
	return logsusecase.NewEntries()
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
		return newAbsentExecution(plugindomain.Disabled, errSafeMode)
	}
	return getPluginExecution(exec)
}

// GetClock returns the clock every use case assembled here is handed.
func GetClock(res *Resources) vaultwiring.Clock {
	if res.Now != nil {
		return res.Now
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
		SettingEvents:   res.settingEvents,
		PluginChanges:   &res.subscriptions.Changes,
		Infos:           runtime.Listing,
		Declarations:    prefs.Configuration.pluginSettingDeclarer,
		ConnectionTypes: prefs.Views.Types,
		PluginInfos:     prefs.Views.Infos,
		Checks:          prefs.Views.Checks,
		Detection:       prefs.Detection,
		HandleError:     getErrorHandler(c.IndexPath, res),
	}
}

func buildVaultSearch(c Config, exec *PluginExecution, prefs *PluginPreferences, res *Resources, texts *vaultwiring.TextVersions) (settingswiring.Parts, vaultwiring.IndexPlan, vaultwiring.Parts) {
	// texts are the text versions the open made over its index, or nil where it makes none.
	exec = getPluginExecution(exec)
	settings := createSettingsWiring(c, exec, prefs, res)
	base := vaultwiring.OpenAccess(getVaultLocations(c.Paths), GetClock(res), res.vault.locks, res.vault.watches, texts)
	base.Readers, base.AbsentFiles = vaultabsent.Wrap(base.Readers, res.absentFiles), res.absentFiles
	plan := vaultwiring.IndexPlan{
		ChunkPolicy:        vaultwiring.ChunkPolicy{Chunks: res.Chunks, Profiles: exec.Runtime.Resolver},
		ShouldRebuildIndex: c.ShouldRebuildIndex,
		VaultReaders:       base.Readers, Writers: base.Writers, TextReaders: vaultwiring.GetTextReaders(res.TextReaders, texts), HandleError: settings.HandleError,
	}
	base.SyncSetting = settingswiring.SyncSetting(settings)
	base = setVaultSearch(base, plan.ChunkPolicy)
	base.RecordLog = openOptionalRecordLog(base.IndexPath, res)
	return settings, plan, base
}

func setVaultSearch(v vaultwiring.Parts, chunks vaultwiring.ChunkPolicy) vaultwiring.Parts {
	v.ChunkPolicy = chunks
	return v
}

func openIndexedVault(plan vaultwiring.IndexPlan, v vaultwiring.Parts, db *vaultwiring.Index, plugins textversion.TextPlugins) (vaultwiring.IndexPlan, vaultwiring.Parts) {
	v = openVaultTextVersions(v, db, plugins, plan.ChunkPolicy)
	plan.TextReaders = vaultwiring.GetTextReaders(plan.TextReaders, v.TextVersions)
	return plan, v
}

func openVaultTextVersions(v vaultwiring.Parts, db *vaultwiring.Index, plugins textversion.TextPlugins, chunks vaultwiring.ChunkPolicy) vaultwiring.Parts {
	v.TextVersions = vaultwiring.NewTextVersions(v.Options, plugins, v.Clock, db)
	return setVaultSearch(v, chunks)
}

func newSourceBinding(exec *PluginExecution, safeMode bool, endpoints *PluginEndpoints, res *Resources) vaultwiring.SourceOpener {
	runtime := getRunningExecution(exec, safeMode).Runtime
	binding := sourcebridge.Binding{
		Activator:    runtime.Activator,
		Plugins:      sourcebridge.PluginAccess{CapabilityResolver: runtime.Resolver, ConfigWatcher: runtime.ConfigWatcher},
		Descriptions: getPluginEndpoints(endpoints).SourceDescriptions,
	}
	return func(ctx context.Context, isWatching bool) (*sourcebridge.Source, func() error, error) {
		open := binding.Open
		if isWatching {
			open = binding.OpenWatching
		}
		source, closeSource, err := open(ctx)
		if source != nil {
			res.Chunks.Follow(source, source.WatchDescription)
			pluginhealth.NewFollowSearchSource(pluginhealth.NewReportSearchSource(exec.Health)).Execute(source)
		}
		return source, closeSource, err
	}
}

func newPluginInstall(c Config, prefs *PluginPreferences, endpoints *PluginEndpoints, res *Resources) pluginInstall {
	prefs = getPluginPreferences(prefs)
	return pluginInstall{
		Licenses: prefs.Views.Declarations, Configuration: prefs.Configuration, OperationTitles: prefs.Views.Operations,
		PluginCachePath: c.PluginCachePath,
		ServiceDir:      c.ServiceDir,
		SafeMode:        c.SafeMode,
		Endpoints:       getPluginEndpoints(endpoints),
		PluginCatalog:   res.PluginCatalog,
		Keys:            identity.SharedKeys{Store: res.Stores.Keys, CreateLock: res.identity.createGate},
	}
}
