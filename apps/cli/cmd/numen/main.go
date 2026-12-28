// Command numen is the command line onto a vault.
//
// This file is the entry point and nothing else. The command line is one
// driving adapter; the window is another, and neither is the product.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/platform"
	"github.com/jiva-studio/numen/libs/plugin/catalog/plugincli"
)

func main() {
	// plugin call asks a running serve; the other plugin commands work on a plugin folder.
	if len(os.Args) > 1 && os.Args[1] == "plugin" && (len(os.Args) == 2 || os.Args[2] != "call") {
		os.Exit(plugincli.Run(os.Args[2:], os.Stdout, os.Stderr))
	}

	os.Exit(run())
}

func resolveLocations(args []string, cfg container.Config) container.Config {
	where, _, err := cli.ParseLocations(args)
	if err != nil {
		return cfg
	}
	if where.Index != "" {
		cfg.IndexPath = where.Index
	}
	cfg.RegistryPath = where.Registry
	return cfg
}

func run() (code int) {
	// The settings are read here only: nothing further down can access the
	// machine's own settings file. The vault list of the flags is read first: the settings file beside it is the one in
	// force, and applying another file first would give the plugins its values until a change replaced them.
	cfg := resolveLocations(os.Args[1:], platform.GetConfig())
	services := platform.NewPluginServices(platform.TargetNotes, cfg.IndexPath)
	applyDebugRunMode(services.Preferences.SetRunMode)
	// A run whose plugins did not stop reports it, and fails if nothing else did.
	defer func() {
		if err := container.StopPlugins(services.Execution.Watch, context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, "numen: stop plugins:", err)
			if code == 0 {
				code = 1
			}
		}
	}()

	// The first interrupt or SIGTERM ends the command, serve among them; a second one kills the process.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	context.AfterFunc(ctx, stop)
	applied, err := cfg.OpenApplySettings(services.Execution, services.Preferences, services.Resources).Execute(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "numen:", err)
		return 1
	}
	cfg = cfg.WithAppliedSettings(services.Execution, services.Preferences, services.Resources, applied)
	for _, notice := range settings.ListNoticeTexts(applied.Notices) {
		fmt.Fprintln(os.Stderr, "numen: warning:", notice)
	}
	return cli.Execute(ctx, os.Stdout, os.Stderr, os.Args[1:], makeDeps(cfg, services))
}
