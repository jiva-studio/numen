// Package connectionwiring wires the connections and the model calls the plugins serve.
package connectionwiring

import (
	"cmp"
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settingshook"
	windowconnection "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/providerbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls"
)

// Plugins are the parts of the plugin host the connections are wired over.
type Plugins struct {
	Activator        bridge.Activator
	Keys             pluginport.KeyStore
	Configuration    connection.PluginConfiguration
	OperationTitles  connection.OperationTitles
	Detection        *providerbridge.Detection
	RowOptions       *connection.Lists
	RunningProviders *providerbridge.RunningSource
	Lender           *hostendpoint.Lender
}

func openConnectionRepository(c settingswiring.Parts) *settingsadapter.ConnectionRepository {
	repository := settingsadapter.NewConnectionRepository(
		c.SettingsFiles,
		func() (string, error) { return settingswiring.GetSettingsFile(c) },
		func() (settingsadapter.File, error) { return settingswiring.CreateSettingsStore(c).ReadCheckedFile() },
	)
	repository.WatchChange(settingshook.NewChanges(settingswiring.GetFeed(c)).RefreshChanges)
	return repository
}

func OpenConnectionRows(plugins Plugins, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) *settingsadapter.ConnectionRows {
	s := settingsDeps
	return settingsadapter.NewConnectionRows(settingsadapter.ConnectionRowsSource{
		Connections: openConnectionRepository(s),
		Detected:    openDetection(plugins, settingsDeps, vaultDeps),
		ListPlugins: s.Infos.GetPluginInfos,
		Declared:    settingswiring.GetDeclarations(s),
		ReadStored:  settingswiring.CreateSettingsStore(s).ReadUncheckedFile,
		Write:       settingswiring.GetSettingsWriter(s),
	})
}

func OpenConnectionDeps(plugins Plugins, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) (connection.Deps, bool) {
	if settingsDeps.ConnectionTypes == nil {
		return connection.Deps{}, false
	}
	deps := connection.NewDeps(openConnectionRepository(settingsDeps), settingsDeps.ConnectionTypes, plugins.Keys,
		OpenConnectionRows(plugins, settingsDeps, vaultDeps), openDetection(plugins, settingsDeps, vaultDeps))
	deps = deps.AddPluginConfiguration(plugins.Configuration, settingsDeps.HandleError)
	if options := openRowOptions(plugins, deps); options != nil {
		deps = deps.AddOptionLists(options)
	}
	return deps, true
}

func openDetection(plugins Plugins, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) connectionport.DetectedConnections {
	detection := plugins.Detection
	if detection == nil {
		source := providerbridge.NewQuestionSource(plugins.Activator)
		return providerbridge.NewDetection(settingsDeps.ConnectionTypes, source, vaultDeps.Clock)
	}
	detection.Follow(settingshook.NewChanges(settingswiring.GetFeed(settingsDeps)).RefreshChanges, settingsDeps.HandleError)
	return detection
}

func OpenConnectionUseCases(plugins Plugins, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) *windowconnection.UseCases {
	deps, ok := OpenConnectionDeps(plugins, settingsDeps, vaultDeps)
	if !ok {
		return nil
	}
	rowOptions := windowconnection.RowOptions(windowconnection.NoRowOptions{})
	if options := openRowOptions(plugins, deps); options != nil {
		rowOptions = options
	}
	return &windowconnection.UseCases{
		Edits: windowconnection.Edits{
			Create: connection.NewCreate(deps, settingsadapter.CreateConnectionID), Update: connection.NewUpdate(deps),
			Delete: connection.NewDelete(deps),
		},
		Reads: windowconnection.Reads{
			List: connection.NewList(deps), ListTypes: connection.NewListTypes(deps, cmp.Or[connection.OperationTitles](plugins.OperationTitles, none.OperationTitles{})),
			RowOptions: rowOptions,
		},
	}
}

func SetModelCalls(plugins Plugins, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts, notices modelcalls.ReportSetAside) {
	deps, ok := OpenConnectionDeps(plugins, settingsDeps, vaultDeps)
	if !ok {
		return
	}
	connections := modelcalls.Connections{
		Resolve: GetResolve(deps), ReadSecrets: getReadSecrets(deps),
		Rows:         GetRowLister(deps, OpenConnectionRows(plugins, settingsDeps, vaultDeps)),
		Titles:       plugins.OperationTitles,
		HandleAnswer: openRowOptions(plugins, deps).RefreshRunning,
	}
	calls := modelcalls.NewCalls(
		connections, openCallSource(plugins), vaultDeps.Clock, modelcalls.NewWait(vaultDeps.Clock.StartTimer), notices,
	)
	lists := OpenRowLists(plugins, settingsDeps, vaultDeps)
	plugins.Lender.Update(func(l *hostendpoint.Lent) {
		l.ModelCalls = calls
		if lists != nil {
			l.RowLists = lists
		}
	})
}

func GetForwardedCalls(types connectionport.Types, endpoint *hostendpoint.Services) connectionport.ModelCalls {
	if types == nil {
		return nil
	}
	return modelcalls.NewForwardedCalls(func() connectionport.ModelCalls { return endpoint.GetModelCalls() })
}

func OpenRowLists(plugins Plugins, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) *modelcalls.Rows {
	deps, ok := OpenConnectionDeps(plugins, settingsDeps, vaultDeps)
	if !ok {
		return nil
	}
	resolve := GetResolve(deps)
	options := openRowOptions(plugins, deps)
	if options == nil {
		return nil
	}
	return modelcalls.NewRows(resolve, GetRowLister(deps, OpenConnectionRows(plugins, settingsDeps, vaultDeps)), options.ListOptions)
}

func openRowOptions(plugins Plugins, deps connection.Deps) *connection.Options {
	if plugins.RowOptions == nil || plugins.RunningProviders == nil {
		return nil
	}
	return connection.NewOptions(connection.OptionsDeps{
		Resolve: connection.NewResolve(deps).Execute, ReadSecrets: connection.NewReadSecrets(deps).Execute,
		Source: providerbridge.NewQuestionSource(plugins.Activator), Running: plugins.RunningProviders,
		Lists: plugins.RowOptions, Titles: plugins.OperationTitles,
		Grants: connection.NewGetGrantRevision(deps).Execute, Background: runRefresh,
	})
}

func openCallSource(plugins Plugins) connectionport.ProviderSource {
	var source connectionport.ProviderSource = providerbridge.NewSource(plugins.Activator)
	if plugins.Detection != nil {
		source = providerbridge.NewRedetectingSource(source, plugins.Detection)
	}
	return source
}

func GetResolve(deps connection.Deps) connectionport.ResolveConnection {
	return connection.NewResolve(deps).Execute
}

func getReadSecrets(deps connection.Deps) connectionport.ReadConnectionSecrets {
	return connection.NewReadSecrets(deps).Execute
}

func GetRowLister(deps connection.Deps, settings connection.RowSettings) connectionport.ListConnectionRows {
	return connection.NewListRows(deps, settings).Execute
}

// runRefresh runs work on a goroutine of its own, within connection.RefreshLimit.
func runRefresh(work func(ctx context.Context)) {
	go func() {
		ctx, cancel := context.WithTimeout(plugin.WithBackground(context.Background(), plugin.WhoConnections), connection.RefreshLimit)
		defer cancel()
		work(ctx)
	}()
}
