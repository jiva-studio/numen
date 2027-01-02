package container

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/audiosession"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/help"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/searchwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	searchquerydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/collectionbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/providerbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/servicebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/toolbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/settingevents"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/themefiles"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	audiousecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/audio"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/license"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugindependency"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhelp"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginmanifest"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginprocess"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	settingsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func installCurrentVault(
	install pluginInstall, vaultDeps vaultwiring.Parts, db *vaultwiring.Index, v domain.Vault, hooks pluginVaultHooks,
) error {
	registry, err := vaultwiring.OpenRegistry(vaultDeps.RegistryPath)
	if err != nil {
		return err
	}
	current := func() (domain.Vault, bool) { return v, true }
	return installPluginVault(install, vaultDeps, registry, db, current, hooks)
}

type installedPlugins interface {
	plugin.PluginEnablement
	textversion.TextPlugins
	pluginmanifest.PluginLister
	pluginport.PluginManifests
	ListPlugins() []manifest.DiscoveredPlugin
}

// pluginResolver supplies the plugin lookups used during host assembly and the answer whether a call to a plugin starts
// its process.
type pluginResolver interface {
	servicebridge.ServiceResolver
	sourcebridge.CapabilityResolver
	pluginmanifest.PluginLookup
	ResolveNoteProfile(noteType domain.NoteType) (domain.NoteProfile, bool)
	CanServe(pluginID string) bool
}

// pluginRuntime is what runs, finds and addresses the plugins.
type pluginRuntime struct {
	servicebridge.Starter
	pluginRetrier
	Listing   installedPlugins
	Resolver  pluginResolver
	Manifests pluginmanifest.Manifests
	pluginEventEmitter
	pluginBinding
	transport.ClientLookup
	pluginmanifest.PluginFailures
	sourcebridge.ConfigWatcher
}

// pluginConfiguration is what carries the settings to the plugins.
type pluginConfiguration struct {
	pluginSettingDeclarer
	configRefresher
	settingsusecase.PluginConfig
	settingsusecase.PluginSettings
}

type checkedPlugins struct {
	settingDeclarations
	otherTargets
}

// PluginWatch is what ends and keeps the plugins, reports their dependencies and names the content types they give.
type PluginWatch struct {
	pluginLifecycle
	dependencyReporter
	contenttypeport.ContentTypeTable
}

// connectionViews reads the types and operation titles from the same registry of connections.
type connectionViews interface {
	connectionport.Types
	connection.OperationTitles
}

// pluginViews are the parts of the host that the settings take as they are, and that stay unset where the host runs
// nothing: the settings then accept every plugin value and list no plugin, and no connection type exists. A host that sets
// Enabled follows the setting changes.
type pluginViews struct {
	Connections  connectionViews
	LinkedFiles  *themefiles.LinkedFiles
	Declarations license.Declarations
	Infos        settingswiring.PluginInfos
	Checks       settingsusecase.PluginSettings
	Enabled      *settingevents.EnabledPlugins
}

// PluginExecution runs plugins and tracks their processes.
type PluginExecution struct {
	Runtime   pluginRuntime
	Watch     PluginWatch
	Health    *supervision.HealthList
	Processes pluginprocess.Processes
}

// PluginPreferences applies settings and storage locations to the installation's plugins.
type PluginPreferences struct {
	configuration pluginConfiguration
	views         pluginViews
	ApplySetting  settingsusecase.PluginSettingApplier
	SetStorage    func(cacheRoot, dataRoot string)
	SetRunMode    func(mode string)
	detection     connectionport.DetectedConnections
	settingsHost  settingsusecase.HostKey
}

// pluginProviders connects plugin providers to search and model clients.
type pluginProviders struct {
	detection          *providerbridge.Detection
	rowOptions         *connection.Lists
	runningProviders   *providerbridge.RunningSource
	sourceDescriptions *sourcebridge.Descriptions
}

// PluginEndpoints connects the host RPC services and the providers served by plugins.
type PluginEndpoints struct {
	workLock run.Lock
	lender   *hostendpoint.Lender
	audio    *audiosession.Sessions
	pluginProviders
}

// CreatePluginHost connects the process and management roles to their consumers.
func CreatePluginHost(management *PluginManagement, roles *PluginSupervision) (*PluginExecution, *PluginPreferences, *PluginEndpoints) {
	audio := audiosession.New()
	reader := collectionbridge.NewReader(management.Activation, management.Registry)
	lender := hostendpoint.NewLenderWith(hostendpoint.Lent{
		Audio:       audiousecase.NewSessions(audio, audio),
		Collections: pluginindex.CollectionAccess{Sources: nil, Read: reader.Read},
		Help:        newHelpUseCases(management),
	})
	lendHostEndpoint(management, roles, lender)
	types := providerbridge.NewConnectionTypes(management.Registry, management.Config)
	background := providerbridge.NewBackground()
	detection := providerbridge.NewDetection(types, providerbridge.NewQuestionSource(management.Activation), roles.clock, background.RunDetection)
	management.Activation.SetOnStart(detection.DetectInBackground)
	var stopPresence func()
	if roles.presence != nil {
		stopPresence = roles.presence.Close
	}
	exec := &PluginExecution{
		Runtime: pluginRuntime{
			Starter:            management.Activation,
			pluginRetrier:      management.Retry,
			Listing:            management.Registry,
			Resolver:           plugin.NewServingLookups(management.Registry, management.Requirements),
			Manifests:          pluginmanifest.Open(management.Registry, plugin.NewServingLookups(management.Registry, management.Requirements), roles.Failures),
			pluginEventEmitter: management.Events,
			pluginBinding:      plugin.NewBinding(management.Teardown, management.Mode),
			ClientLookup:       management.Activation.ClientLookup(),
			PluginFailures:     roles.Failures,
			ConfigWatcher:      management.Config,
		},
		Watch: PluginWatch{
			pluginLifecycle:    plugin.NewLifecycle(management.Teardown, management.Keeper, background.Stop, stopPresence),
			dependencyReporter: roles.Services,
			ContentTypeTable:   management.ContentTypes,
		},
		Health:    roles.Health,
		Processes: roles.RunningProcesses,
	}
	enabled := settingevents.NewEnabledPlugins()
	prefs := &PluginPreferences{
		configuration: pluginConfiguration{
			pluginSettingDeclarer: checkedPlugins{settingDeclarations: management.Registry, otherTargets: management.Discovery},
			configRefresher:       management.Config,
			PluginConfig:          management.Settings,
			PluginSettings:        management.Settings,
		},
		ApplySetting: settingsusecase.NewApplyPluginSetting(settingsusecase.ApplyPluginSettingDeps{
			Values: management.Settings, Stopper: management.Teardown, Failures: roles.Failures, Listeners: management.Listeners, Push: management.Config,
			Health:    roles.Health,
			Keeper:    management.Keeper,
			Sources:   createSourceRemoval(lender),
			Announcer: enabled,
		}).Execute,
		views: pluginViews{
			Connections: types, LinkedFiles: management.linkedFiles,
			Declarations: management.Registry, Infos: management.Registry, Checks: management.Settings, Enabled: enabled,
		},
		SetStorage: func(cacheRoot, dataRoot string) {
			setPluginStorage(roles, cacheRoot, dataRoot)
			detection.SetFiles(roles.Storage)
		},
		SetRunMode: func(mode string) {
			roles.Services.SetRunMode(mode)
			roles.Dependencies.Replace(roles.newDependencyRegistry(mode, ""))
		},
		detection: detection,
	}
	endpoints := &PluginEndpoints{
		lender: lender,
		audio:  audio,
		pluginProviders: pluginProviders{
			detection:          detection,
			rowOptions:         connection.NewLists(roles.Storage, management.Config),
			runningProviders:   providerbridge.NewRunningSource(management.Activation, management.Activation.ClientLookup(), background),
			sourceDescriptions: sourcebridge.NewDescriptions(roles.Storage, management.Config),
		},
	}
	return exec, prefs, endpoints
}

func lendHostEndpoint(management *PluginManagement, processes *PluginSupervision, lender *hostendpoint.Lender) {
	services := hostendpoint.NewServices(lender.Get)
	toolHost := plugin.NewToolHost(management.Activation, management.Registry)
	manifests := pluginmanifest.Open(management.Registry, plugin.NewServingLookups(management.Registry, management.Requirements), processes.Failures)
	revision := func() string { return searchquerydomain.GetCatalogRevision(searchwiring.GetSearchCatalog(manifests)()) }
	listings := toolbridge.Listings{Configs: management.Config, Files: processes.Storage, Revision: revision}
	var accounts hostendpoint.AccountCalls
	if processes.account != nil {
		listings.Identity = processes.account
		accounts = hostendpoint.AccountCalls{
			Account: processes.account, Setup: identity.NewAccountSetup(processes.account), Link: processes.accountLink, Chain: processes.accountLink,
		}
	}
	tools := toolbridge.NewCatalog(toolHost, toolHost, listings, processes.clock, toolbridge.GetErrorOutput())
	callers := hostendpoint.Callers{
		Dependencies: hostendpoint.DependencyUseCases{
			Model: plugindependency.NewFetch(getDependencyProvisioner(processes.Services)), Declared: plugindependency.NewFetchDeclaredModel(management.Registry, getDependencyProvisioner(processes.Services))},
		Activation: management.Activation,
		Processes:  hostendpoint.ProcessUseCases{Release: management.Teardown, Keep: management.Settings, Details: processes.RunningProcesses},
		Manifests:  plugin.NewCallerManifests(management.ContentTypes, management.Registry),
		Lent:       services, CallCancels: searchcancel.NewSearches(processes.clock),
		GetTools: func() hostendpoint.PluginTools { return tools },
		Health:   hostendpoint.HealthUseCases{Report: pluginhealth.NewReport(processes.Health, management.Registry), Clear: pluginhealth.NewClear(processes.Health)},
	}
	processes.Endpoint.Replace(hostendpoint.NewServer(hostendpoint.Address, callers, accounts))
}

func newHelpUseCases(management *PluginManagement) help.UseCases {
	target := management.Discovery.GetTarget()
	return help.UseCases{
		List: pluginhelp.NewListTopics(management.Registry, management.linkedFiles, target),
		Read: pluginhelp.NewReadTopic(management.Registry, management.linkedFiles, target),
	}
}
