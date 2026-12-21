package main

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/platform"
)

func configureLocations(
	ctx context.Context, cfg container.Config, execution *container.PluginExecution, preferences *container.PluginPreferences,
	res *container.Resources, where cli.Locations,
) container.Config {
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
	if applied, err := cfg.OpenApplySettings(execution, preferences, res).Execute(ctx); err == nil {
		cfg = cfg.WithAppliedSettings(execution, preferences, res, applied)
	}
	return cfg
}

func makeDeps(ctx context.Context, cfg container.Config, services platform.Installation) func(cli.Locations) cli.Session {
	return func(where cli.Locations) cli.Session {
		cfg = configureLocations(ctx, cfg, services.Execution, services.Preferences, services.Resources, where)

		return container.OpenCLI(cfg, services.Execution, services.Preferences, services.Endpoints, services.Resources, getChat())
	}
}
