package container

import (
	searchquerydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/storage"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/toolbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// PluginManagement provides discovery, activation and settings for installed plugins.
type PluginManagement struct {
	Registry     *plugin.Registry
	Discovery    *plugin.Discovery
	Activation   *plugin.Activation
	Retry        *plugin.Retry
	Teardown     *plugin.Teardown
	Settings     *plugin.Settings
	Config       *plugin.ConfigPush
	Listeners    *plugin.Listeners
	ContentTypes *plugin.ContentTypes
	Events       *plugin.Events
	Mode         *plugin.Mode
	Keeper       *plugin.Keeper
	Requirements *plugin.Requirements
	Revocations  *supervision.Slot[plugin.RevocationList]
}

// PluginSupervision owns the process, storage and service dependencies of the plugin runtime.
type PluginSupervision struct {
	RunningProcesses *supervision.RunningProcesses
	Processes        *supervision.Processes
	Failures         *supervision.Failures
	Services         *supervision.Services
	Endpoint         *supervision.Slot[supervision.HostEndpoint]
	Dependencies     *supervision.Slot[supervision.Dependencies]
	Storage          *storage.Storage
	Health           *plugin.HealthList
	clock            machineport.Clock
	account          *identity.Account
	accountLink      *devicelink.AccountLink
	presence         *identity.PublishPresence
}

// PluginClock is the clock and timer the plugin runtime uses.
type PluginClock interface {
	machineport.Clock
	machineport.Timer
}

// NewPluginRoles shares one supervisor set and activation mode across discovery, execution and teardown.
func NewPluginRoles(clock PluginClock, target string, dirs ...string) (*PluginManagement, *PluginSupervision) {
	errs := plugin.NewErrorSink()
	mode := plugin.NewMode()
	values := plugin.NewSettingValues()
	readers := plugin.NewContentTypeLookup()
	endpoint, dependencies := &supervision.Slot[supervision.HostEndpoint]{}, &supervision.Slot[supervision.Dependencies]{}
	services := supervision.NewServices(mode, endpoint.Get, dependencies.Get)
	services.SetStore(machineadapter.GetStore())
	sups := supervision.NewSupervisors(errs.Report, services.ClearPlugin)
	health := plugin.NewHealthList()
	var sink pluginport.HealthSink = health
	failures := supervision.NewFailures(sups, clock, errs, sink)
	core := manifest.CoreClaims{SearchFunctions: searchquerydomain.ListFunctionNames(searchquerydomain.GetBuiltinCatalog())}
	revocations := &supervision.Slot[plugin.RevocationList]{}
	set := plugin.NewPluginSet(plugin.PluginSetDeps{Supervisors: sups, Values: values, Mode: mode, Core: core, Revocations: revocations})
	files := storage.New(errs.Report, set.GetVersion)
	registry := plugin.NewRegistry(plugin.RegistryDeps{Set: set, Mode: mode, Supervisors: sups, Readers: readers, GetTools: toolbridge.ListKeptItems(files)})
	config := plugin.NewConfigPush(plugin.ConfigPushDeps{Set: set, Supervisors: sups, Report: errs.Report, Health: sink})
	processes := supervision.NewProcesses(sups, clock, errs.Report, services, files, config.GetProcessNice)
	stopper := supervision.NewStopper(sups, processes, services, clock, errs.Report, processes.Output.Record)
	evictor := supervision.NewEvictor(stopper)
	scan := plugin.NewScanGate()
	requirements := plugin.NewRequirements()
	activation := plugin.NewActivation(plugin.ActivationDeps{
		Set: set, Enablement: registry, Scan: scan, Mode: mode, Supervisors: sups, Processes: processes, Failures: failures,
		Config: config, Stopper: stopper, Clock: clock, Requirements: requirements,
	})
	events := plugin.NewEvents(plugin.EventsDeps{
		Set: set, Mode: mode, Supervisors: sups, Activation: activation, Clock: clock, Report: errs.Report, Requirements: requirements,
		Log: &processes.Output,
	})
	listeners := plugin.NewListeners(plugin.ListenersDeps{
		Set: set, Mode: mode, Supervisors: sups, Activation: activation, Failures: failures, Clock: clock, Report: errs.Report,
	})
	processHost := &PluginSupervision{
		RunningProcesses: supervision.NewRunningProcesses(sups), Processes: processes, Failures: failures, Services: services,
		Endpoint: endpoint, Dependencies: dependencies, Storage: files, Health: health, clock: clock,
	}
	return &PluginManagement{
		Registry: registry,
		Discovery: plugin.NewDiscovery(plugin.DiscoveryDeps{
			Set: set, Registrar: set, Scan: scan, Mode: mode, Supervisors: sups, Stopper: stopper, Listeners: listeners, Storage: files,
			Health: sink, Report: errs.Report, Dirs: dirs, Target: target,
		}),
		Activation: activation,
		Retry:      plugin.NewRetry(plugin.RetryDeps{Set: set, Failures: failures, Activation: activation, Listeners: listeners}),
		Teardown: plugin.NewTeardown(plugin.TeardownDeps{
			Mode: mode, Supervisors: sups, Stopper: stopper, Evictor: evictor, Events: events, Listeners: listeners, Health: sink, Report: errs.Report,
		}),
		Settings: plugin.NewSettings(plugin.SettingsDeps{
			Values: values, Set: set, Listeners: listeners, Profile: config, Report: errs.Report,
		}),
		Config:       config,
		Listeners:    listeners,
		ContentTypes: plugin.NewContentTypes(plugin.ContentTypesDeps{Set: set, Lookup: readers}),
		Events:       events,
		Mode:         mode,
		Requirements: requirements,
		Revocations:  revocations,
		Keeper: plugin.NewKeeper(plugin.KeeperDeps{
			Set: set, Mode: mode, Supervisors: sups, Activation: activation, Requirements: requirements, Stopper: stopper, Report: errs.Report,
		}),
	}, processHost
}

func setPluginStorage(roles *PluginSupervision, cacheRoot, dataRoot string) {
	roles.Storage.SetStorageRoots(cacheRoot, dataRoot)
	// gomutants:disable-next-line reason="a window started without a models directory gets no dependency registry, which only an installation with downloaded models exercises"
	if models := roles.Storage.GetModelsDir(); models != "" {
		// gomutants:disable-next-line reason="the registry is built from the models directory of an installation, which a test does not have"
		roles.Dependencies.Replace(newDependencyRegistry(roles.clock, roles.Services.Observe, roles.Services.GetRunMode(), models))
	}
}
