package container

import "github.com/jiva-studio/numen/libs/core/kernel/container/internal/connectionwiring"

func getConnectionPlugins(install pluginInstall, exec *PluginExecution) connectionwiring.Plugins {
	return connectionwiring.Plugins{
		Activator: exec.Runtime.Activator, Keys: install.Keys.Store, Configuration: install.Configuration, OperationTitles: install.OperationTitles,
		Detection: install.Endpoints.Detection, RowOptions: install.Endpoints.RowOptions, RunningProviders: install.Endpoints.RunningProviders,
		Lender: install.Endpoints.Lender,
	}
}
