package container

import (
	"context"
	"errors"
	"io"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/connectioncall"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/shell"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/connectionwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/windowwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/connectionlog"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/servicebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/ensureindexed"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
	vaultregistry "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// OpenEditor opens the registry and the cache, builds the editor window over them, opens the vault of the
// request, and connects the plugins to the vault and the window. frame is the application
// window around the editor, or nil.
func (c Config) OpenEditor(
	exec *PluginExecution, prefs *PluginPreferences, endpoints *PluginEndpoints, res *Resources, ctx context.Context, opening WindowRequest,
) (*editor.Installation, error) {
	ports, db, err := c.openRegistryIndex(res, ctx)
	if err != nil {
		return nil, err
	}
	return c.openWindow(exec, prefs, endpoints, res, ctx, newWindowStartup(opening, ports, db, windowwiring.GetEditorProfile()))
}

func (c Config) openRegistryIndex(res *Resources, ctx context.Context) (vaultregistry.Ports, *vaultwiring.Index, error) {
	ports, err := vaultwiring.OpenRegistry(c.RegistryPath)
	if err != nil {
		return ports, nil, err
	}
	db, err := c.openIndex(res, ctx)
	return ports, db, err
}

func connectWindow(
	ctx context.Context,
	install pluginInstall,
	exec *PluginExecution,
	vaultDeps vaultwiring.Parts,
	opened *windowwiring.Routes,
	startup windowwiring.Startup,
) (*editor.Installation, error) {
	if !startup.Profile.HasPluginVault {
		return opened.Installation, nil
	}
	state := opened.Session
	access := opened.Plugins
	exec.Runtime.pluginBinding.SetVaultPath(state.GetCurrentVault().Path)
	hooks := pluginVaultHooks{WriteWake: access.WriteWake, ReportListed: vaultwiring.NewListingReport(vaultDeps.TextVersions, state.ReportFilesListed), Notes: &access.Notes, Moves: access.Moves}
	hooks.ListPlugins, hooks.WakePlugins = exec.Runtime.Listing.ListPlugins, getFileWake(exec)
	hooks.WakeCoreData = startup.WakeCoreData
	hooks.ReportComplete = vaultwiring.NewCompleteListReport(vaultDeps, startup.DB, exec.Runtime.Listing, access.WakeSources)
	if err := installPluginVault(install, vaultDeps, startup.Ports, startup.DB, state.GetShownVault, hooks); err != nil {
		return nil, errors.Join(err, opened.Installation.CloseContext(ctx))
	}
	install.Endpoints.lender.Update(func(l *hostendpoint.Lent) { l.VaultList = access.Vaults })
	vaultwiring.SetPluginTexts(install.Endpoints.lender, vaultDeps.TextVersions)
	windowwiring.ShareEditorWindow(startup.DB, opened, access.ShowTab, install.Endpoints.lender, vaultDeps)
	exec.Watch.KeepAll(ctx)
	return opened.Installation, nil
}

// Shell is what a shell window closes when it ends: CloseVaults waits until nothing is still writing to the
// index, CloseRuns waits until the indexing of every vault was reported, which writes to the log beside the index, CloseIndex
// closes the index, and Themes is why the themes could not be loaded, or nil.
type Shell struct {
	API         *shell.API
	CloseVaults func()
	CloseRuns   func()
	CloseIndex  func() error
	Themes      error
}

// ShellRequest identifies the target window, its services and its output.
type ShellRequest struct {
	Target string
	Log    ShellLog
}

// OpenShell opens the registry and the cache, creates the window of target, binds the notes, the vault list,
// the vault indexer, the plugin vault, the change feed, the settings and the themes of the shell window to api, gives the
// plugins the log, and tells log.Notify what it cannot follow.
func (c Config) OpenShell(exec *PluginExecution, prefs *PluginPreferences, endpoints *PluginEndpoints, res *Resources, ctx context.Context, opening ShellRequest) (Shell, error) {
	exec = getPluginExecution(exec)
	ports, db, err := c.openRegistryIndex(res, ctx)
	if err != nil {
		return Shell{}, err
	}
	install := newPluginInstall(c, prefs, endpoints, res)
	settingsDeps, _, vaultDeps := buildVaultSearch(c, exec, prefs, res, nil)
	vaultDeps = vaultwiring.RecordHistory(vaultDeps, db, settingswiring.NewHistoryLimits(settingsDeps, c.HistorySize))

	log := opening.Log
	calls := connectionwiring.GetForwardedCalls(settingsDeps.ConnectionTypes, GetPluginEndpoint(install.Endpoints))
	api := &shell.API{
		Window:          shell.NewWindow(opening.Target, run.NewTasks()),
		Frontends:       shell.NewFrontendPlugins(exec.Runtime.Manifests.ListFrontendPluginIDs, func(id string) (string, bool) { return getPluginDir(exec.Runtime.Resolver, id) }),
		PluginServices:  servicebridge.Open(exec.Runtime.Starter, exec.Runtime.Resolver, exec.Runtime.Listing),
		ConnectionCalls: connectioncall.NewService(calls, connectionwiring.OpenRowLists(getConnectionPlugins(install, exec), settingsDeps, vaultDeps), searchcancel.NewSearches(GetClock(res))),
	}
	api.Window.HandleError = settingsDeps.HandleError
	api.Settings = windowwiring.NewSettingsHandler(settingsDeps, nil)
	connectionwiring.SetModelCalls(getConnectionPlugins(install, exec), settingsDeps, vaultDeps, connectionlog.NewLogNotices().ReportSetAside)
	lendLogs(install, getLogEntries(res), settingsDeps, vaultDeps)
	reads := &shell.IndexReads{}
	vaults := vaultwiring.OpenVaults(vaultDeps, db, log.Out, log.Label, reads.ReportRead)
	closers := Shell{API: api, CloseVaults: vaults.CloseAndWait, CloseIndex: db.Close}
	api.Runs = ensureindexed.NewRuns(ctx, vaults.IndexVault)
	closers.CloseRuns = api.Runs.CloseAndWait
	reads.Report = ensureindexed.NewReportRead(api.Runs, &api.Changes)
	api.Ensure = ensureindexed.New(api.Runs, db.Notes().Queries(), api.Window, &api.Changes)
	vaultList := vaultregistry.NewList(ports.Vaults)
	api.Vaults = &vaultList
	api.ResolveLinks = query.NewResolveVaultLinks(ports.Vaults, query.NewResolveLinks(db.Notes().Queries()))
	hooks := pluginVaultHooks{IndexState: api.EnsureIndexed, WatchMoves: api.WatchIndexChanges}
	hooks.ListPlugins, hooks.WakePlugins = exec.Runtime.Listing.ListPlugins, getFileWake(exec)
	if err := installPluginVault(install, vaultDeps, ports, db, func() (domain.Vault, bool) { return domain.Vault{}, false }, hooks); err != nil {
		return closers, err
	}
	closers.Themes = followShell(settingsDeps, vaultDeps, ctx, api, log.Label, log.Notify)
	return closers, nil
}

// ShellLog is where a shell window writes what it reports: Out under Label, and Notify for what the user
// must see.
type ShellLog struct {
	Out    io.Writer
	Label  string
	Notify func(message string)
}

func followShell(settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts, ctx context.Context, api *shell.API, label string, notify func(message string)) error {
	changes, err := vaultwiring.WatchMoves(ctx, vaultDeps.IndexPath, vaultDeps.Watcher)
	if err != nil {
		notify(label + ": the index is not being followed: " + err.Error())
	} else {
		api.ReportChangesFrom(ctx, changes)
	}
	service, themesErr := settingswiring.CreateThemeService(settingsDeps, 0, 0, shell.NewThemeWarning(notify))
	api.Themes = service
	return themesErr
}
