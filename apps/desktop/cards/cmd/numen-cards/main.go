// Command numen-cards is the window in which the user reviews cards.
//
// It is a shell over the plugins whose manifests name the desktop.cards target: it loads their
// frontends over HTTP, forwards the calls for the services they serve, and exposes every vault of
// the installation to them. A vault the index does not carry is read into it when a plugin queries it.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jiva-studio/numen/apps/desktop/shell/console"
	"github.com/jiva-studio/numen/apps/desktop/shell/desktophost"
	"github.com/jiva-studio/numen/apps/desktop/shell/frame"
	"github.com/jiva-studio/numen/apps/desktop/shell/shutdown"
	"github.com/jiva-studio/numen/apps/desktop/shell/themes"
	"github.com/jiva-studio/numen/apps/desktop/shell/version"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/shell"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/platform"
)

const appName = "numen-cards"

func main() {
	console.AttachParent()
	cfg := platform.GetConfig()
	var showVersion bool
	var debugOpts debugOptions
	flag.StringVar(&cfg.IndexPath, "index", cfg.IndexPath, "path to the index database")
	flag.StringVar(&cfg.RegistryPath, "registry", "", "path to the vault list")
	flag.BoolVar(&showVersion, "version", false, "print the version and exit")
	registerDebugFlags(flag.CommandLine, &debugOpts)
	flag.Parse()

	if showVersion {
		if _, err := fmt.Fprintln(os.Stdout, version.GetVersionLine(appName)); err != nil {
			fmt.Fprintln(os.Stderr, appName+":", err)
			os.Exit(1)
		}
		return
	}

	desktophost.RecordCrashes(cfg.IndexPath, appName, os.Stderr)
	desktophost.ApplyLaunchRules(cfg, appName, os.Stderr)
	desktophost.ApplyWebviewEnvironment(cfg, appName)
	services := makeServices(cfg.IndexPath, os.Stderr)
	services.ReadPluginRegistry()
	services.Execution, services.Preferences, services.Endpoints = container.PreparePluginHost(
		services.Execution, services.Preferences, services.Endpoints, cfg.SafeMode,
	)

	if err := run(cfg, services, debugOpts); err != nil {
		fmt.Fprintln(os.Stderr, appName+":", err)
		reportStartFailure(cfg, services, debugOpts, err)
		os.Exit(1)
	}
}

func reportStartFailure(cfg container.Config, services platform.Installation, debugOpts debugOptions, why error) {
	container.NewErrorLog(cfg, services.Resources, "Numen flashcards could not start")(why)
	if debugOpts.isServingHTTP() {
		return
	}
	if err := desktophost.ShowStartFailure(appName, cfg, why); err != nil {
		fmt.Fprintln(os.Stderr, appName+":", err)
	}
}

func makeServices(indexPath string, out io.Writer) platform.Installation {
	services := platform.NewPluginServices(platform.TargetCards, indexPath)
	services.Resources.ErrorHandler = func(err error) {
		// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
		if _, writeErr := fmt.Fprintln(out, appName+":", err); writeErr != nil {
			return
		}
	}
	return services
}

func run(cfg container.Config, services platform.Installation, debugOpts debugOptions) error {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	applied, err := cfg.OpenApplySettings(services.Execution, services.Preferences, services.Resources).Execute(ctx)
	if err != nil {
		return err
	}
	cfg = cfg.WithAppliedSettings(services.Execution, services.Preferences, services.Resources, applied)
	for _, notice := range applied.Notices {
		notifyUser(appName + ": " + notice)
	}
	container.LogSettingNotices(cfg, services.Resources, applied.Notices)
	desktophost.ApplyMemoryLimit(cfg.GetMachine().ResolvedCompute.MemoryLimitMB, debug.SetMemoryLimit, os.Getenv)
	if err := debugOpts.registerVault(cfg, services.Resources); err != nil {
		return err
	}
	crash := cfg.OpenCrashReport(services.Resources)
	if err := crash.Report.Execute(); err != nil {
		crash.HandleError(err)
	}

	opening := container.ShellRequest{
		Target: platform.TargetCards,
		Log:    container.ShellLog{Out: os.Stderr, Label: appName, Notify: notifyUser},
	}
	started, err := cfg.OpenShell(services.Execution, services.Preferences, services.Endpoints, services.Resources, ctx, opening)
	if err != nil {
		return err
	}

	target := shutdown.NewSequence(
		stop,
		shutdown.Report(func() error {
			return container.StopPlugins(services.Execution.Watch, context.Background())
		}, shutdown.Print(os.Stderr, appName, "plugins")),
		started.CloseVaults,
		shutdown.Report(started.CloseIndex, shutdown.Print(os.Stderr, appName, "")),
	)
	defer target.Run()
	themes.Report(started.Themes, os.Stderr)

	pages, err := shell.CreatePagesHandler()
	if err != nil {
		return err
	}
	handler := started.API.NewHandler(pages)
	if debugOpts.isServingHTTP() {
		return debugOpts.serveHTTP(ctx, services.Resources, handler)
	}
	return runApplication(handler, target)
}

func makeApplication(handler http.Handler, target *shutdown.Sequence) *application.App {
	shown := application.New(application.Options{
		Name: appName,
		Assets: application.AssetOptions{
			Handler: handler,
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		// Runs on the thread the window is drawn on, once the application has stopped dispatching.
		PostShutdown: target.Run,
	})
	shown.Menu.SetApplicationMenu(desktophost.NewApplicationMenu(appName, runtime.GOOS))
	return shown
}

func runApplication(handler http.Handler, target *shutdown.Sequence) error {
	shown := makeApplication(handler, target)
	shown.Window.NewWithOptions(frame.ApplyPlatformFrame(application.WebviewWindowOptions{
		Title:  "Numen Cards",
		Width:  760,
		Height: 720,
		URL:    "/",
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionCamera:     application.PermissionDeny,
			application.PermissionMicrophone: application.PermissionDeny,
		},
	}))
	return shown.Run()
}

func notifyUser(message string) {
	fmt.Fprintln(os.Stderr, message)
}
