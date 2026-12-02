package container

import (
	"context"
	"errors"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"io"
	"strconv"

	indexnote "github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	pluginvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostvault"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	windowconnection "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	windowhealth "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/health"
	windowlicense "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/license"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/theme"
	windowvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/windowstate"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/filebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/servicebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/vaultbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/port/windowport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexgeneration"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	vaultusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// tabKinds are the use cases that name the kind of a file for the tabs of a window.
type tabKinds struct {
	files  *file.GetFileKinds
	choice *plugin.TabKindChoice
	list   windowport.TabKinds
}

// OpenWindow opens the registry and the cache, builds the services of the editor window over
// them, and opens the vault named, or the one shown last when none is named.
func (c Config) OpenWindow(exec *PluginExecution, prefs *PluginPreferences, endpoints *PluginEndpoints, res *Resources, ctx context.Context, opening WindowRequest) (*editor.Installation, error) {
	db, err := c.openIndex(res, ctx)
	if err != nil {
		return nil, err
	}
	ports, err := openVaultRegistry(c.RegistryPath)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return c.openWindow(exec, prefs, endpoints, res, ctx, windowStartup{opening: opening, ports: ports, db: db})
}

func (c Config) openWindow(exec *PluginExecution, prefs *PluginPreferences, endpoints *PluginEndpoints, res *Resources, ctx context.Context, startup windowStartup) (*editor.Installation, error) {
	exec = getPluginExecution(exec)
	db := startup.db
	install := newPluginInstall(c, prefs, endpoints, res)
	versions := getWindowVersions(c, exec, res, startup)
	settingsDeps, searchDeps, vaultDeps := buildVaultSearch(c, exec, prefs, res, versions)
	ports := startup.ports
	first, err := registry.NewGetVaultToShow(ports.Lookup, ports.Vaults, ports.Last).Execute(startup.opening.Named)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	plugins := openWindowPlugins(install, exec, settingsDeps, vaultDeps, db, newSourceBinding(exec, c.SafeMode, install.Endpoints, res))
	themes := c.openThemes(settingsDeps, plugins.tasks)
	pluginServices := servicebridge.Open(exec.Runtime.Activator, exec.Runtime.Resolver, exec.Runtime.Listing)
	pluginDir := func(id string) (string, bool) { return getPluginDir(exec.Runtime.Resolver, id) }
	opened, launch := buildWindow(startup, ctx, plugins, searchDeps, vaultDeps, editor.WithThemes(themes), editor.WithPlugins(pluginServices, pluginDir))
	path, served := theme.NewRoute(themes, opened.page.Gate.CountQuestions())
	opened.Installation.Mount(editor.NewRoute(path, served))
	search := newTextSearch(searchDeps, c.machine.ResolvedCompute.Workers)
	session := windowSearch{index: db, source: launch.source, kinds: plugins.kinds.list}
	status := editor.SearchTasks{Tasks: opened.page.Window}
	query := newFindSearchResults(openQueryPorts(install, exec, settingsDeps, vaultDeps), settingsDeps, search, db, launch.source, status.ReportFloorError)
	runs := newSearchRuns(plugins.tasks, launch.generations, query, exec.Runtime.Resolver, exec.Runtime.Manifests, vaultDeps.Clock)
	mountSearch(opened, session, search, install.Endpoints.Lender, vaultDeps.Clock, runs)
	mountServices(opened, install, exec, settingsDeps, vaultDeps, editor.GetFrameDialog(startup.opening.Frame))
	mountIdentity(opened, install, vaultDeps, res, editor.GetFrameDialog(startup.opening.Frame))
	mountKeyFile(opened, res)
	mountLogs(opened, getLogEntries(res), install, settingsDeps, vaultDeps)
	opened.Start(ctx, first, launch.server, launch.start, startup.opening.Out)
	return connectWindow(ctx, install, exec, vaultDeps, opened, startup)
}

func getWindowVersions(c Config, exec *PluginExecution, res *Resources, startup windowStartup) *textVersions {
	if !startup.isEditor {
		return nil
	}
	running := getRunningExecution(exec, c.SafeMode)
	return newTextVersions(vaultconfig.Options{ServiceDir: c.ServiceDir}, running.Runtime.Listing, GetClock(res), startup.db)
}

// WindowRequest names the vault to show, the output and the optional editor frame.
type WindowRequest struct {
	Named string
	Out   io.Writer
	Frame editor.Frame
}

type windowRoutes struct {
	*editor.Installation
	session *editor.Session
	page    *editor.PageAccess
	plugins windowPluginAccess
}

type windowPluginAccess struct {
	writeWake indexing.WriteWake
	notes     hostvault.NoteChanges
	vaults    pluginvault.ListAccess
	showTab   windowsession.ShowTab
}

type windowLaunch struct {
	start       windowsession.StartWindow
	server      *editor.FileServer
	closeSource func() error
	source      sourceAccess
	generations *indexgeneration.Generations
}
type windowStartup struct {
	isEditor bool
	opening  WindowRequest
	ports    registry.Ports
	db       *vaultIndex
}

type windowPlugins struct {
	source          func(ctx context.Context, isWatching bool) (*sourcebridge.Source, func() error, error)
	tasks           *run.Tasks
	events          pluginEventEmitter
	vault           windowsession.PluginVaultPath
	triggers        windowsession.TriggerSource
	startFeed       func(context.Context, domain.Vault) func()
	kinds           tabKinds
	files           file.FileProvider
	remoteVaults    vaultusecase.RemoteVaultProvider
	newVaultsFolder vaultusecase.NewVaultsFolder
}

func openWindowPlugins(install pluginInstall, exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts, db *vaultIndex, source func(context.Context, bool) (*sourcebridge.Source, func() error, error)) windowPlugins {
	tasks := run.NewTasks()
	exec.Runtime.SetOnFailureCleared(func(string) { settingsDeps.PluginChanges.Signal() })
	reportDependencies(exec.Watch.dependencyReporter, tasks, vaultDeps.RecordLog)
	openPluginWork(install, exec, tasks)
	setModelCalls(install, exec, settingsDeps, vaultDeps, run.NewConnectionNoticeTasks(tasks).Execute)
	return windowPlugins{
		source: source,
		tasks:  tasks, events: exec.Runtime.pluginEventEmitter, vault: exec.Runtime.pluginBinding,
		triggers:  getTriggerSource(install, exec, settingsDeps, vaultDeps, db.FrontmatterChanges()),
		startFeed: getFeedStart(exec, settingsDeps, vaultDeps, db), kinds: newTabKinds(exec, settingsDeps, vaultDeps, db),
		files:           filebridge.NewProvider(exec.Runtime.Activator, exec.Runtime.Resolver),
		remoteVaults:    vaultbridge.NewProvider(exec.Runtime.Activator, exec.Runtime.Resolver),
		newVaultsFolder: settingsadapter.NewNewVaultsFolderReader(func() (settingsadapter.File, error) { return createSettings(settingsDeps) }, settingsDeps.HandleError),
	}
}

func buildWindow(
	s windowStartup, ctx context.Context, plugins windowPlugins, searchDeps vaultIndexPlan, vaultDeps vaultParts, pages ...editor.Option,
) (*windowRoutes, windowLaunch) {
	db, opening, ports := s.db, s.opening, s.ports
	tasks := plugins.tasks
	// Opened once, for as long as the window is. A local model is fetched and
	// compiled behind this, so the window is drawn while it arrives. A source that cannot describe itself
	// yet is opened all the same: the search item of its plugin shows why, and the source joins search and
	// indexing once a configuration of its plugin lets it describe itself.
	embedder, closeEmbedder, why := plugins.source(ctx, true)
	source := getSourceAccess(embedder)
	embedding := indexing.NewEmbedding(source.searchSource, source.watcher, db.ChunkVectors())
	state := editor.NewSession(opening.Frame)
	page := editor.NewPageAccess(tasks, state)
	events := &editor.Events{Emit: plugins.events.EmitEvent}
	state.Runtime.RecordModel(embedding.Describe())
	generations := indexgeneration.New(strconv.FormatInt(vaultDeps.Clock.Now().UnixNano(), 36))
	indexer := s.newIndexWorker(searchDeps, vaultDeps, &state.Runtime, page.Window, embedding, emitIndexChanged(generations, events))
	writeWake := indexing.WriteWake(indexer.WakeWrittenVault)

	// A note saved by the user is refreshed in the index before the save returns,
	// so the vault reflects its content without waiting for the watcher.
	current := &indexing.CurrentRefresh{CreateFallback: func() indexing.Refresher {
		v := vaultDeps
		v.CutNotes = cutNotes(searchDeps.ChunkPolicy)
		return createRefresh(v, db, db.Notes())
	}}
	notes, pluginNotes := newWindowNotes(vaultDeps, db, state, noteViews{Admission: page.Writes.AdmitWrite, Follow: page.Writes}, current)
	moves := createVaultUseCases(vaultDeps, ports, db)

	diag := windowsession.NewDiagnostics(opening.Out, page.Window)
	runner := windowsession.NewPassRunner(windowsession.PassRunnerConfig{
		Failures: &state.Runtime, Diag: diag, Closing: ctx.Done(), NewSession: newIndexSession(indexer),
		Reporter: windowsession.NewChangeReporter(&state.Notices.ChangeEvents, indexer, getTextVersions(vaultDeps.TextVersions), diag),
		Passes:   startVault(vaultDeps, db, current), Triggers: plugins.triggers, StartFeed: plugins.startFeed,
		Report: editor.ReportVault(vaultDeps.RecordLog),
	})
	parts := windowParts{
		shouldRebuild: searchDeps.ShouldRebuildIndex,
		indexer:       indexer, embedding: embedding,
		recordOpen: ports.Recorder, lookup: ports.Lookup, importFiles: moves.Tree.Import, diagnostics: diag,
		embedderError: why, closeEmbedder: closeEmbedder, closeIndex: db.Close,
	}
	session := newWindowSession(parts, plugins.vault, runner, vaultDeps, state, page)
	openFile := file.NewOpenVaultFile(ports.Lookup, file.NewOpenFile(vaultDeps.Readers), openPluginFile(vaultDeps.Options), getMediaType())
	inst := editor.NewInstallation(page, editor.Lifecycle{
		Show:  session.cases.show,
		Flush: session.cases.flush, Close: session.cases.close,
	}, session.tools.importFiles, openFile, pages...)

	window := &windowRoutes{Installation: inst, session: state, page: page}
	handler := windowvault.NewHandler(window.session, window.session.Notices)
	window.Installation.Mount(editor.NewRoute(windowvault.NewRoute(handler, window.page.Gate.CountQuestions())))
	mountWorkspace(window, db)
	window.Installation.Mount(editor.NewRoute(windowstate.NewRoute(window.page.Window, window.page.Gate.CountQuestions())))
	mountFile(window, vaultDeps, db, plugins, &notes.Place, textWrites{index: indexing.NewUpdateIndex(current.Get).Execute, wake: writeWake})
	mountNote(window, &notes, db, plugins.kinds.list, writeWake)
	mountVaults(window, ports, vaultDeps.Readers, moves.Change, session.open, editor.GetFrameDialog(opening.Frame))
	mountRemoteVaults(window, ports, moves.Change.Add, plugins, vaultDeps.Clock)
	window.plugins = windowPluginAccess{
		writeWake: writeWake, notes: pluginNotes, vaults: newPluginVaultList(&state.Runtime, moves.Change, ports.Lookup, vaultDeps.Readers, session.cases.openPlugin), showTab: session.tools.showTab,
	}
	return window, windowLaunch{
		start:  session.cases.start,
		server: editor.NewFileServer(&state.Runtime, page.Window, openFile), closeSource: closeEmbedder, source: source, generations: generations,
	}
}

func newWindowNotes(vaultDeps vaultParts, db *vaultIndex, state *editor.Session, views noteViews, current *indexing.CurrentRefresh) (noteUseCases, hostvault.NoteChanges) {
	update := indexing.NewUpdateIndex(current.Get).Execute
	moves := note.NewTellMoveInShownVault(state.GetShownVault, createWindowView(state.Notices))
	views.Moves = moves
	notes := createNoteUseCases(vaultDeps, db, update, views)
	pluginNotes := createNoteUseCases(vaultDeps, db, update, noteViews{Moves: moves})
	return notes, getNoteChanges(pluginNotes)
}

func newTabKinds(exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts, db *vaultIndex) tabKinds {
	files := file.NewGetFileKinds(vaultDeps.Readers, db.NoteQueries())
	choice := plugin.NewTabKindChoice(
		exec.Runtime.Manifests.ListTabKinds, exec.Watch.ContentTypeTable.GetContentType, getWhenConfig(settingsDeps, exec.Runtime.Listing).GetWhenConfig,
	)
	return tabKinds{files: files, choice: choice, list: indexnote.NewTabKinds(db.NoteQueries(), choice)}
}

func mountServices(w *windowRoutes, install pluginInstall, exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts, dialog editor.PathDialog) {
	mountPluginData(w, vaultDeps)
	mountSettings(w, settingsDeps, dialog)
	mountMedia(w, vaultDeps)
	mountCommand(w, install, exec, settingsDeps, vaultDeps)
	connectionHandler := windowconnection.NewService(openConnectionUseCases(install, exec, settingsDeps, vaultDeps))
	w.Installation.Mount(editor.NewRoute(windowconnection.NewRoute(connectionHandler, w.page.Gate.CountQuestions())))
	mountConnectionCall(w, install, exec, settingsDeps, vaultDeps)
	licenseHandler := windowlicense.NewService(openLicenseUseCases(install, settingsDeps, vaultDeps))
	w.Installation.Mount(editor.NewRoute(windowlicense.NewRoute(licenseHandler, w.page.Gate.CountQuestions())))
	mountText(w, vaultDeps)
	mountPlugin(w, install, exec, settingsDeps, vaultDeps)
	healthHandler := windowhealth.NewHandler(
		exec.Health, pluginhealth.NewReport(exec.Health, exec.Runtime.Resolver), pluginhealth.NewClear(exec.Health),
	)
	w.Installation.Mount(editor.NewRoute(windowhealth.NewRoute(healthHandler, w.page.Gate.CountQuestions())))
	mountCatalog(w, install, exec, settingsDeps)
}

func createWindowView(notices *editor.Notices) windowsession.View {
	return windowsession.NewView(&notices.Places, &notices.Edits, &notices.ChangeEvents)
}

// GetUnknownVaultName returns the name of the vault, named at start, that err says the registry does not
// hold.
func GetUnknownVaultName(err error) (string, bool) {
	unknown, ok := errors.AsType[*vaultdomain.UnknownError](err)
	if !ok {
		return "", false
	}
	return unknown.Name, true
}
