package container

import "github.com/jiva-studio/numen/libs/core/kernel/container/internal/connectionwiring"

func getConnectionPlugins(install pluginInstall, exec *PluginExecution) connectionwiring.Plugins {
	return connectionwiring.Plugins{
		Activator: exec.Runtime.Starter, Keys: install.Keys.Store, Configuration: install.Configuration, OperationTitles: install.OperationTitles,
		Detection: install.Endpoints.detection, RowOptions: install.Endpoints.rowOptions, RunningProviders: install.Endpoints.runningProviders,
		RunRefresh: install.Endpoints.runRefresh,
		Lender:     install.Endpoints.lender,
		Audio:      install.Endpoints.audio,
	}
}
