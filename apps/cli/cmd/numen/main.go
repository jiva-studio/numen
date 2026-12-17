// Command numen is the command line onto a vault.
//
// This file is the entry point and nothing else. The command line is one
// driving adapter; the window is another, and neither is the product.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/platform"
	"github.com/jiva-studio/numen/libs/plugin/catalog/plugincli"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "plugin" {
		os.Exit(plugincli.Run(os.Args[2:], os.Stdout, os.Stderr))
	}

	os.Exit(run())
}

func resolveIndexPath(args []string, fallback string) string {
	where, _, err := cli.ParseLocations(args)
	if err != nil || where.Index == "" {
		return fallback
	}
	return where.Index
}

func run() (code int) {
	// The settings are read here only: nothing further down can access the
	// machine's own settings file.
	cfg := platform.GetConfig()
	cfg.IndexPath = resolveIndexPath(os.Args[1:], cfg.IndexPath)
	services := platform.NewPluginServices(platform.TargetNotes, cfg.IndexPath)
	// gomutants:disable-next-line STATEMENT_REMOVE reason="applyDebugRunMode does nothing in a build without the numen_debug tag, which is the build mutated"
	applyDebugRunMode(services.Preferences.SetRunMode)
	services.Execution.Runtime.SetSafeMode(cfg.SafeMode)
	// A run whose plugins did not stop reports it, and fails if nothing else did.
	defer func() {
		if err := container.StopPlugins(services.Execution.Watch, context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, "numen: stop plugins:", err)
			if code == 0 {
				code = 1
			}
		}
	}()

	ctx := context.Background()
	applied, err := cfg.OpenApplySettings(services.Execution, services.Preferences, services.Resources).Execute(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "numen:", err)
		return 1
	}
	// gomutants:disable-next-line STATEMENT_REMOVE reason="configureLocations applies the same settings file again for every session and replaces the machine of this configuration, which nothing reads before"
	cfg = cfg.WithAppliedSettings(services.Execution, services.Preferences, services.Resources, applied)
	return cli.Execute(ctx, os.Stdout, os.Stderr, os.Args[1:], makeDeps(ctx, cfg, services))
}
