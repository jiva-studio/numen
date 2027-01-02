// Package app provides the desktop application runner and host lifecycle.
package app

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/apps/desktop/shell/desktophost"
	"github.com/jiva-studio/numen/apps/desktop/shell/filedialog"
	"github.com/jiva-studio/numen/apps/desktop/shell/frame"
	"github.com/jiva-studio/numen/apps/desktop/shell/shutdown"
	"github.com/jiva-studio/numen/apps/desktop/shell/version"
	"github.com/jiva-studio/numen/apps/desktop/shell/windowframe"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	windowdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/platform"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const appName = "numen-notes"

// Options holds command-line options for running the desktop application.
type Options struct {
	IndexPath      string
	RegistryPath   string
	Vault          string
	InterfaceScale float64
	TextScale      float64
	RebuildIndex   bool
	SafeMode       bool
	ShowVersion    bool
	Debug          DebugOptions
}

// NewOptions creates default options for the application.
func NewOptions() *Options {
	return &Options{}
}

// Run executes the application with the options the command line gave.
func Run(opt *Options) error {
	if opt.ShowVersion {
		_, err := fmt.Fprintln(os.Stdout, version.GetVersionLine(appName))
		return err
	}

	cfg := platform.GetConfig()
	if opt.IndexPath != "" {
		cfg.IndexPath = opt.IndexPath
	}
	if opt.RegistryPath != "" {
		cfg.RegistryPath = opt.RegistryPath
	}
	desktophost.RecordCrashes(cfg.IndexPath, appName, os.Stderr)
	cfg.ShouldRebuildIndex = opt.RebuildIndex
	cfg.SafeMode = opt.SafeMode
	desktophost.ApplyLaunchRules(cfg, appName, os.Stderr)
	desktophost.ApplyWebviewEnvironment(cfg, appName)
	services := desktophost.NewServices(platform.TargetNotes, appName, cfg.IndexPath, os.Stderr)
	if err := setDefaults(services.Resources); err != nil {
		return err
	}
	services.ReadPluginRegistry()
	services.Execution, services.Preferences, services.Endpoints = container.PreparePluginHost(
		services.Execution, services.Preferences, services.Endpoints, cfg.SafeMode,
	)

	scaleFlags := scaleSettings{
		interfaceScale: opt.InterfaceScale,
		textScale:      opt.TextScale,
	}

	err := run(cfg, services, opt.Vault, scaleFlags, &opt.Debug)
	if err == nil {
		return nil
	}
	container.NewErrorLog(cfg, services.Resources, "Numen could not start")(err)
	if opt.Debug.isServingHTTP() {
		return err
	}
	if dialogErr := desktophost.ShowStartFailure(appName, cfg, err); dialogErr != nil {
		return errors.Join(err, dialogErr)
	}
	return err
}

//go:embed defaults.json
var settingDefaults []byte

func setDefaults(res *container.Resources) error {
	var defaults map[string]string
	if err := json.Unmarshal(settingDefaults, &defaults); err != nil {
		return fmt.Errorf("read the defaults of the settings: %w", err)
	}
	container.SetSettingDefaults(res, defaults)
	return nil
}

func reportShutdown(out io.Writer, cfg container.Config, res *container.Resources, label, message string) func(error) {
	write, record := shutdown.Print(out, appName, label), container.NewErrorLog(cfg, res, message)
	return func(err error) {
		write(err)
		record(err)
	}
}

type scaleSettings struct{ interfaceScale, textScale float64 }

func (s scaleSettings) validate() error {
	if s.interfaceScale > 0 {
		if err := container.NewCheckInterfaceScale().Execute("-interface-scale", s.interfaceScale); err != nil {
			return err
		}
	}
	if s.textScale > 0 {
		return container.NewCheckTextScale().Execute("-text-scale", s.textScale)
	}
	return nil
}

func run(cfg container.Config, services platform.Installation, vault string, scaleFlags scaleSettings, debugOpts *DebugOptions) error {
	if err := debugOpts.apply(services.Preferences.SetRunMode, services.Resources); err != nil {
		return err
	}
	if err := debugOpts.ensureVault(cfg, services.Resources, vault); err != nil {
		return err
	}
	pluginsStop := shutdown.NewSequence(shutdown.Report(func() error {
		return container.StopPlugins(services.Execution.Watch, context.Background())
	}, reportShutdown(os.Stderr, cfg, services.Resources, "plugins", "Numen could not stop its plugins")))
	defer pluginsStop.Run()
	if err := scaleFlags.validate(); err != nil {
		return err
	}

	if err := filedialog.SetSchemasDir(); err != nil {
		return err
	}

	ctx, stop := context.WithCancel(context.Background())
	defer stop()

	applied, err := cfg.OpenApplySettings(services.Execution, services.Preferences, services.Resources).Execute(ctx)
	if err != nil {
		return err
	}
	cfg = cfg.WithAppliedSettings(services.Execution, services.Preferences, services.Resources, applied)
	cfg.RecordStart(services.Resources, version.GetBuild())
	desktophost.ApplyMemoryLimit(cfg.GetMachine().ResolvedCompute.MemoryLimitMB, debug.SetMemoryLimit, os.Getenv)

	frame := &windowframe.Frame{}
	cfg.Scales = container.Scales{InterfaceScale: scaleFlags.interfaceScale, TextScale: scaleFlags.textScale}
	displayed, err := openInstallation(ctx, cfg, services, vault, debugOpts.getFrame(frame))
	if err != nil {
		return err
	}
	pages, installation := displayed.pages, displayed.opened
	for index, notice := range applied.Notices {
		installation.Report(index, notice)
	}

	shutdownSeq := newShutdownSequence(
		stop, pluginsStop, installation, reportShutdown(os.Stderr, cfg, services.Resources, "", "Numen could not close the vault"),
	)

	defer func() {
		installation.FlushPending(ctx)
		shutdownSeq.Run()
	}()

	if debugOpts.isServingHTTP() {
		return debugOpts.serveHTTP(ctx, services.Resources, installation, pages)
	}

	tracker := newWindowTracker()
	var window *application.WebviewWindow
	observed := visibility{
		hide: func() { window.Hide() },
		show: func() { window.Show() },
	}

	app := makeApplication(installation, pages, shutdownSeq, observed)
	enableMediaCapture(app)
	app.Menu.SetApplicationMenu(desktophost.NewApplicationMenu(appName, runtime.GOOS))
	window = makeWindow(app, installation)
	tracker.addWindow()
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !handleWindowClosing(ctx, tracker, installation, observed, installation.WaitForFlush, window.Close) {
			event.Cancel()
		}
	})
	connectWindow(ctx, app, window, installation, frame, windowHooks{tracker: tracker})

	return app.Run()
}

func newShutdownSequence(
	stop func(), plugins *shutdown.Sequence, installation *editor.Installation, reportClose func(error),
) *shutdown.Sequence {
	leave := func() error { return installation.Leave(context.Background()) }
	// What the core holds for other devices is written before the plugins do their last work. The plugins take the
	// events still queued for them as they stop, and read the index to handle them.
	return shutdown.NewSequence(stop, shutdown.Report(leave, reportClose), plugins.Run, shutdown.Report(installation.Close, reportClose))
}

type shownInstallation struct {
	pages  http.Handler
	opened *editor.Installation
}

func openInstallation(
	ctx context.Context, cfg container.Config, services platform.Installation, vault string, frame editor.Frame,
) (shownInstallation, error) {
	pages, err := editor.CreatePagesHandler()
	if err != nil {
		return shownInstallation{}, err
	}
	opened, err := openEditor(ctx, cfg, services, vault, frame)
	if err != nil {
		return shownInstallation{}, err
	}
	return shownInstallation{pages: pages, opened: opened}, nil
}

func openEditor(
	ctx context.Context, cfg container.Config, services platform.Installation, vault string, frame editor.Frame,
) (*editor.Installation, error) {
	toShow, err := cfg.OpenVaultToShow()
	if err != nil {
		return nil, err
	}
	first, err := toShow.Execute(vault)
	if err != nil {
		return nil, err
	}
	crash := cfg.OpenCrashReport(services.Resources)
	if err := crash.Report.Execute(); err != nil {
		crash.HandleError(err)
	}
	return cfg.OpenEditor(services.Execution, services.Preferences, services.Endpoints, services.Resources, ctx, container.WindowRequest{Vault: first, Out: os.Stdout, Frame: frame})
}

func makeApplication(
	opened *editor.Installation, pages http.Handler, shutdownSeq *shutdown.Sequence,
	windowVis visibility,
) *application.App {
	return application.New(application.Options{
		Name: appName,
		Assets: application.AssetOptions{
			Handler: opened.NewHandler(pages),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		PostShutdown: shutdownSeq.Run,
		ShouldQuit: func() bool {
			return requestQuit(opened, windowVis, func() { application.Get().Quit() })
		},
	})
}

func makeWindow(app *application.App, opened *editor.Installation) *application.WebviewWindow {
	return app.Window.NewWithOptions(getMainWindowOptions(opened))
}

func getMainWindowOptions(opened *editor.Installation) application.WebviewWindowOptions {
	return frame.ApplyPlatformFrame(application.WebviewWindowOptions{
		Title:          windowframe.GetTitle(opened.GetCurrentVault(), opened.GetOpenTabs()),
		Width:          1280,
		Height:         860,
		URL:            "/",
		EnableFileDrop: true,
		Permissions:    getMediaPermissions(application.PermissionAllow, application.PermissionAllow),
	})
}

func getMediaPermissions(camera, microphone application.Permission) map[application.PermissionType]application.Permission {
	return map[application.PermissionType]application.Permission{
		application.PermissionCamera:     camera,
		application.PermissionMicrophone: microphone,
	}
}

func getSecondaryWindowURL(tab windowdomain.DetachedTab) string {
	query := url.Values{"window": {"secondary"}}
	if tab.ID != "" {
		query.Set("id", tab.ID)
	}
	return "/?" + query.Encode()
}

func makeSecondaryWindow(
	app *application.App, opened *editor.Installation, tab windowdomain.DetachedTab,
) *application.WebviewWindow {
	return app.Window.NewWithOptions(getSecondaryWindowOptions(opened, tab))
}

// The size of a window of a torn-off tab that gives no size of its own.
const (
	secondaryWindowWidth  = 1280
	secondaryWindowHeight = 860
)

func getSecondaryWindowOptions(opened *editor.Installation, tab windowdomain.DetachedTab) application.WebviewWindowOptions {
	opts := frame.ApplyPlatformFrame(application.WebviewWindowOptions{
		Title:          windowframe.GetTitle(opened.GetCurrentVault(), opened.GetOpenTabs()),
		Width:          secondaryWindowWidth,
		Height:         secondaryWindowHeight,
		URL:            getSecondaryWindowURL(tab),
		EnableFileDrop: true,
		Permissions:    getMediaPermissions(application.PermissionDeny, application.PermissionDeny),
	})
	if tab.Width > 0 && tab.Height > 0 {
		opts.Width = tab.Width
		opts.Height = tab.Height
	}
	if tab.X != 0 || tab.Y != 0 {
		opts.InitialPosition = application.WindowXY
		opts.X = tab.X
		opts.Y = tab.Y
	}
	return opts
}

// windowHooks holds what a window needs to close and to follow the vault.
type windowHooks struct {
	tracker *windowTracker
}

func detachTab(
	ctx context.Context, app *application.App, opened *editor.Installation, frame *windowframe.Frame, hooks windowHooks,
	tab windowdomain.DetachedTab,
) error {
	hooks.tracker.addWindow()
	secWindow := makeSecondaryWindow(app, opened, tab)
	secSeen := visibility{
		hide: func() { secWindow.Hide() },
		show: func() { secWindow.Show() },
	}
	secWindow.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !handleWindowClosing(ctx, hooks.tracker, opened, secSeen, opened.WaitForFlush, secWindow.Close) {
			event.Cancel()
		}
	})
	frame.TrackWindow(secWindow)
	secWindow.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		importDroppedFiles(ctx, opened, secWindow, event)
	})
	return nil
}

func connectWindow(
	ctx context.Context, app *application.App, window *application.WebviewWindow, opened *editor.Installation,
	frame *windowframe.Frame, hooks windowHooks,
) {
	frame.Connect(window, opened, func(tab windowdomain.DetachedTab) error { return detachTab(ctx, app, opened, frame, hooks, tab) })

	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		importDroppedFiles(ctx, opened, window, event)
	})
}

func importDroppedFiles(ctx context.Context, opened *editor.Installation, window *application.WebviewWindow, event *application.WindowEvent) {
	landed := event.Context().DropTargetDetails()
	if landed == nil {
		return
	}
	into, marked := landed.Attributes[droppedInto]
	if !marked {
		return
	}
	files := event.Context().DroppedFiles()
	target := landed.Attributes["data-file-drop-id"]
	if target == "" {
		opened.ImportFiles(ctx, into, files)
		return
	}
	accepted := selectDroppedFiles(files, landed.Attributes["data-file-drop-extensions"])
	paths := opened.ImportWithUniqueNames(ctx, into, accepted)
	if len(paths) == 0 {
		return
	}
	window.DispatchWailsEvent(&application.CustomEvent{
		Name: "numen:files-dropped",
		Data: map[string]any{"target": target, "x": landed.X, "y": landed.Y, "paths": paths},
	})
}

func selectDroppedFiles(files []string, extensions string) []string {
	allowed := strings.Split(extensions, ",")
	var accepted []string
	for _, file := range files {
		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(file)), ".")
		if ext != "" && slices.Contains(allowed, ext) {
			accepted = append(accepted, file)
		}
	}
	return accepted
}

const droppedInto = "data-file-drop-target"
