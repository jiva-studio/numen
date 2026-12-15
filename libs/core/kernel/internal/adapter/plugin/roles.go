package plugin

import (
	searchquerydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/storage"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/toolbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Management provides discovery, activation and settings for installed plugins.
type Management struct {
	Registry     *Registry
	Discovery    *Discovery
	Activation   *Activation
	Retry        *Retry
	Teardown     *Teardown
	Settings     *Settings
	Config       *ConfigPush
	Listeners    *Listeners
	ContentTypes *ContentTypes
	Events       *Events
	Mode         *Mode
	Keeper       *Keeper
	Requirements *Requirements
	Revocations  *supervision.Slot[RevocationList]
}

// Supervision owns the processes, storage and services of the plugin runtime, and the clock it runs on.
type Supervision struct {
	RunningProcesses *supervision.RunningProcesses
	Processes        *supervision.Processes
	Failures         *supervision.Failures
	Services         *supervision.Services
	Endpoint         *supervision.Slot[supervision.HostEndpoint]
	Dependencies     *supervision.Slot[supervision.Dependencies]
	Storage          *storage.Storage
	Health           *HealthList
	Clock            Clock
}

// Clock is the clock and timer the plugin runtime uses.
type Clock interface {
	machineport.Clock
	machineport.Timer
}

// NewRoles shares one supervisor set and activation mode across discovery, execution and teardown. store names the
// machine store the plugin processes are told they run from.
func NewRoles(clock Clock, store, target string, dirs ...string) (*Management, *Supervision) {
	errs := NewErrorSink()
	mode := NewMode()
	values := NewSettingValues()
	readers := NewContentTypeLookup()
	endpoint, dependencies := &supervision.Slot[supervision.HostEndpoint]{}, &supervision.Slot[supervision.Dependencies]{}
	services := supervision.NewServices(mode, endpoint.Get, dependencies.Get)
	services.SetStore(store)
	sups := supervision.NewSupervisors(errs.Report, services.ClearPlugin)
	health := NewHealthList()
	var sink pluginport.HealthSink = health
	failures := supervision.NewFailures(sups, clock, errs, sink)
	core := manifest.CoreClaims{SearchFunctions: searchquerydomain.ListFunctionNames(searchquerydomain.GetBuiltinCatalog())}
	revocations := &supervision.Slot[RevocationList]{}
	set := NewPluginSet(PluginSetDeps{Supervisors: sups, Values: values, Mode: mode, Core: core, Revocations: revocations})
	files := storage.New(errs.Report, set.GetVersion)
	registry := NewRegistry(RegistryDeps{Set: set, Mode: mode, Supervisors: sups, Readers: readers, GetTools: toolbridge.ListKeptItems(files)})
	config := NewConfigPush(ConfigPushDeps{Set: set, Supervisors: sups, Report: errs.Report, Health: sink})
	processes := supervision.NewProcesses(sups, clock, errs.Report, services, files, config.GetProcessNice)
	stopper := supervision.NewStopper(sups, processes, services, clock, errs.Report, processes.Output.Record)
	evictor := supervision.NewEvictor(stopper)
	scan := NewScanGate()
	requirements := NewRequirements()
	activation := NewActivation(ActivationDeps{
		Set: set, Enablement: registry, Scan: scan, Mode: mode, Supervisors: sups, Processes: processes, Failures: failures,
		Config: config, Stopper: stopper, Clock: clock, Requirements: requirements,
	})
	events := NewEvents(EventsDeps{
		Set: set, Mode: mode, Supervisors: sups, Activation: activation, Clock: clock, Report: errs.Report, Requirements: requirements,
		Log: &processes.Output,
	})
	listeners := NewListeners(ListenersDeps{
		Set: set, Mode: mode, Supervisors: sups, Activation: activation, Failures: failures, Clock: clock, Report: errs.Report,
	})
	processHost := &Supervision{
		RunningProcesses: supervision.NewRunningProcesses(sups), Processes: processes, Failures: failures, Services: services,
		Endpoint: endpoint, Dependencies: dependencies, Storage: files, Health: health, Clock: clock,
	}
	return &Management{
		Registry: registry,
		Discovery: NewDiscovery(DiscoveryDeps{
			Set: set, Registrar: set, Scan: scan, Mode: mode, Supervisors: sups, Stopper: stopper, Listeners: listeners, Storage: files,
			Health: sink, Report: errs.Report, Dirs: dirs, Target: target,
		}),
		Activation: activation,
		Retry:      NewRetry(RetryDeps{Set: set, Failures: failures, Activation: activation, Listeners: listeners}),
		Teardown: NewTeardown(TeardownDeps{
			Mode: mode, Stopper: stopper, Evictor: evictor, Events: events, Listeners: listeners, Health: sink, Report: errs.Report,
		}),
		Settings: NewSettings(SettingsDeps{
			Values: values, Set: set, Listeners: listeners, Profile: config, Report: errs.Report,
		}),
		Config:       config,
		Listeners:    listeners,
		ContentTypes: NewContentTypes(ContentTypesDeps{Set: set, Lookup: readers}),
		Events:       events,
		Mode:         mode,
		Requirements: requirements,
		Revocations:  revocations,
		Keeper: NewKeeper(KeeperDeps{
			Set: set, Mode: mode, Supervisors: sups, Activation: activation, Requirements: requirements, Stopper: stopper, Report: errs.Report,
		}),
	}, processHost
}
