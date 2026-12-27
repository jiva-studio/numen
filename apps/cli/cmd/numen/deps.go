package main

import (
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/platform"
)

func configureLocations(cfg container.Config, execution *container.PluginExecution, where cli.Locations) container.Config {
	if where.Index != "" {
		cfg.IndexPath = where.Index
	}
	cfg.RegistryPath = where.Registry
	cfg.ServiceDir = where.ServiceDir
	if where.Socket != "" {
		cfg.SocketPath = where.Socket
	}
	cfg.SafeMode = where.SafeMode
	execution.Runtime.SetSafeMode(cfg.SafeMode)
	return cfg
}

func makeDeps(cfg container.Config, services platform.Installation) func(cli.Locations) cli.Session {
	return func(where cli.Locations) cli.Session {
		cfg = configureLocations(cfg, services.Execution, where)

		return container.OpenCLI(cfg, services.Execution, services.Preferences, services.Endpoints, services.Resources, getChat())
	}
}
