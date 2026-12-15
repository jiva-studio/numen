package container

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostevents"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/license"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/provision"

	windowlogs "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"

	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/commandbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/plugin/catalog/catalog"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
)

func reportDependencies(watch dependencyReporter, tasks *run.Tasks, record func(domainlogs.Entry)) {
	show := hostevents.NewDependencyReport(run.NewDependencyTasks(tasks), watch.CancelDependency)
	watch.ObserveDependencies(func(req manifest.DependencyRequirement, status plugindomain.DependencyStatus) {
		show.Report(req, status)
		supervision.RecordDependencyStatus(record, req.ID, status)
	})
}

// pluginInstall supplies storage, catalog and host endpoints to the installation.
type pluginInstall struct {
	Licenses        license.Declarations
	Configuration   configRefresher
	OperationTitles connection.OperationTitles
	PluginCachePath string
	ServiceDir      string
	SafeMode        bool
	Endpoints       *PluginEndpoints
	PluginCatalog   catalog.Config
	Keys            identity.SharedKeys
}

func getPluginCatalog(cfg catalog.Config, report func(error)) *catalog.Service {
	if cfg.Target == "" {
		return nil
	}
	service, err := catalog.NewService(cfg)
	if err != nil {
		report(err)
		return nil
	}
	return service
}

// pluginGracePeriod is how long a plugin has to exit after a stop request.
const pluginGracePeriod = 2 * time.Second

// errSafeMode is an installation started in safe mode, which starts no plugin.
var errSafeMode = errors.New("numen is running in safe mode")

// InitializePluginRoles installs host services before discovering the target's plugins, and returns the failure of the
// discovery; the host is usable after it. report receives the problems the host meets outside a call, such as a failed
// shutdown of a plugin.
func InitializePluginRoles(indexPath string, res *Resources, hostManagement *PluginManagement, hostSupervision *PluginSupervision, report func(error)) error {
	management, processes := hostManagement.roles, hostSupervision.roles
	record := openOptionalRecordLog(indexPath, res)
	processes.Processes.Output.Set(record)
	processes.Failures.SetOnFailure(supervision.ReportPluginFailure(record))
	processes.Failures.SetErrorHandler(windowlogs.ReportError(record, report, "Plugin host failure"))
	management.ContentTypes.SetContentTypeTable(contenttype.Open())
	processes.Dependencies.Replace(newDependencyRegistry(processes.Clock, processes.Services.Observe, processes.Services.GetRunMode(), ""))
	err := management.Discovery.Discover()
	windowlogs.RecordError(record, "Plugin discovery failed", err)
	return err
}

// StopPlugins cancels pending dependencies before stopping plugin processes and presence updates.
func StopPlugins(watch PluginWatch, ctx context.Context) error {
	watch.CancelDependencies()
	return watch.TeardownAll(ctx, pluginGracePeriod)
}

func newPluginCommands(config pluginport.WhenConfig, vaultDeps vaultwiring.Parts, host *PluginExecution, versions plugincommand.VersionItems) pluginCommandUseCases {
	// versions are the text versions that a command with items lists and runs over, nil where the window has none.
	commands, conditions := host.Runtime.Manifests, when.NewConditions()
	list := plugincommand.NewList(commands, commands, conditions)
	run := plugincommand.NewRunner(commands, commandbridge.Open(host.Runtime.Starter), host.Watch.ContentTypeTable, vaultDeps.Readers, config, conditions)
	return pluginCommandUseCases{
		List:       list,
		Listing:    plugincommand.NewListCommands(list, host.Watch.ContentTypeTable),
		Run:        run,
		RunCommand: plugincommand.NewRunCommand(list, run, versions),
		ListItems:  plugincommand.NewListItems(list, versions),
	}
}

func openPluginWork(install pluginInstall, exec *PluginExecution, tasks *run.Tasks) *run.PluginWork {
	work := run.NewPluginWork(&install.Endpoints.workLock, tasks, getPluginNames(exec.Runtime.Resolver))
	install.Endpoints.lender.Update(func(l *hostendpoint.Lent) { l.Work = work })
	return work
}

func getPluginNames(resolver pluginResolver) func(pluginID string) string {
	return func(pluginID string) string {
		if found, isKnown := resolver.GetPlugin(pluginID); isKnown && found.Manifest.Name != "" {
			return found.Manifest.Name
		}
		return pluginID
	}
}

func newDependencyRegistry(
	clock machineport.Clock, observe func(manifest.DependencyRequirement, plugindomain.DependencyStatus), runMode, defaultDir string,
) supervision.Dependencies {
	if registry, ok := newMockRegistry(runMode, observe); ok {
		return registry
	}
	return provision.NewObservedRegistry(observe, provision.NewFileProvisioner(getModelsConfig(clock, defaultDir)))
}

func getModelsConfig(clock machineport.Clock, defaultDir string) provision.Config {
	return provision.Config{Dir: provision.GetModelsDir(defaultDir), Offline: provision.IsOffline(), Clock: clock}
}

func getDependencyProvisioner(services *supervision.Services) func() pluginport.DependencyRegistry {
	return func() pluginport.DependencyRegistry {
		if dependencies := services.GetDependencies(); dependencies != nil {
			return dependencies
		}
		return nil
	}
}
