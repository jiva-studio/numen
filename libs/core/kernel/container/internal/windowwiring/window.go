// Package windowwiring builds the editor window: its session, its routes and the use cases they call.
package windowwiring

import (
	"context"
	"io"
	"strconv"

	pluginvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostvault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	windowvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/windowstate"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/port/contenttypeport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/windowport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexgeneration"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	vaultusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// TabKinds resolves the tab kind each file opens in for a window.
type TabKinds struct {
	FileKinds *file.ListFileKinds
	List      windowport.TabKinds
}

type Routes struct {
	*editor.Installation
	Session *editor.Session
	Page    *editor.PageAccess
	Plugins PluginAccess
}

type PluginAccess struct {
	WriteWake   indexing.WriteWake
	WakeSources func(domain.VaultID)
	Notes       hostvault.NoteChanges
	Moves       note.TellMove
	Vaults      pluginvault.ListAccess
	ShowTab     windowsession.ShowTab
}

type Launch struct {
	Start       windowsession.StartWindow
	Server      *editor.FileServer
	CloseSource func() error
	Source      vaultwiring.SourceAccess
	Generations *indexgeneration.Generations
}

// Startup is the window to open: the vault it shows, the output, the frame, and the registry and index it opens over.
// HandleError receives the causes of its failed tasks.
type Startup struct {
	Profile      Profile
	Vault        domain.Vault
	Out          io.Writer
	Frame        editor.Frame
	Ports        registry.Ports
	DB           *vaultwiring.Index
	Closers      []windowsession.CloseFunc
	Leaving      []windowsession.CloseFunc
	WakeCoreData func(vaultID domain.VaultID, entryID string)
	HandleError  func(error)
}

// Events emits an event to the plugins.
type Events interface {
	EmitEvent(event string)
}

type Plugins struct {
	OpenSource      vaultwiring.SourceOpener
	Tasks           *run.Tasks
	Events          Events
	Vault           windowsession.PluginVaultPath
	Triggers        windowsession.TriggerSource
	StartFeed       func(context.Context, domain.Vault) func()
	Kinds           TabKinds
	Files           file.FileProvider
	RemoteVaults    vaultusecase.RemoteVaultProvider
	NewVaultsFolder vaultusecase.NewVaultsFolder
	ReaderTypes     contenttypeport.ReaderTypes
	GetPluginName   func(pluginID string) string
}

// Search is what the search of one window reads: its index, its search source and the kinds of its tabs.
type Search struct {
	Index  *vaultwiring.Index
	Source vaultwiring.SourceAccess
	Kinds  windowport.TabKinds
}

func Build(
	s Startup, ctx context.Context, plugins Plugins, searchDeps vaultwiring.IndexPlan, vaultDeps vaultwiring.Parts, pages ...editor.Option,
) (*Routes, Launch) {
	db, ports := s.DB, s.Ports
	tasks := plugins.Tasks
	// Opened once, for as long as the window is. A local model is fetched and
	// compiled behind this, so the window is drawn while it arrives. A source that cannot describe itself
	// yet is opened all the same: the search item of its plugin shows why, and the source joins search and
	// indexing once a configuration of its plugin lets it describe itself.
	embedder, closeEmbedder, why := plugins.OpenSource(ctx, true)
	source := vaultwiring.GetSourceAccess(embedder)
	embedding := indexing.NewEmbedding(source.SearchSource, source.Watcher, db.Chunks().Vectors())
	state := editor.NewSession(s.Frame)
	page := editor.NewPageAccess(tasks, state)
	page.Window.HandleError = s.HandleError
	events := &editor.Events{Emit: plugins.Events.EmitEvent}
	generations := indexgeneration.New(strconv.FormatInt(vaultDeps.Clock.Now().UnixNano(), 36))
	counts := indexing.NewVectorCounts(embedding, &state.Runtime).Execute
	indexEvents := windowsession.NewIndexEvents(&state.Runtime, page.Window, s.Out, vaultDeps.RecordLog)
	indexer := s.newIndexWorker(searchDeps, vaultDeps, source.SearchSource, counts, indexEvents, editor.NewIndexChanges(generations, events).ReportIndexChanged)
	writeWake, wakeSources := indexing.WriteWake(indexer.WakeWrittenVault), indexing.NewSourcesWake(indexer)

	// A note saved by the user is refreshed in the index before the save returns,
	// so the vault reflects its content without waiting for the watcher.
	current := &indexing.CurrentRefresh{CreateFallback: func() indexing.Refresher {
		return vaultwiring.CreateRefresh(vaultDeps, db, db.Notes().Repository())
	}}
	tellMove := note.NewTellMoveInShownVault(state.GetShownVault, CreateView(state.Notices))
	notes, pluginNotes := newWindowNotes(vaultDeps, db, vaultwiring.NoteViews{Moves: tellMove, Admission: page.Writes.AdmitWrite}, current, writeWake)
	moves := vaultwiring.CreateVaultUseCases(vaultDeps, getTrash(s.Profile, vaultDeps.Clock), ports, db)

	diag := windowsession.NewDiagnostics(s.Out, page.Window)
	runner := windowsession.NewPassRunner(windowsession.PassRunnerConfig{
		Failures: &state.Runtime, Diag: diag, Closing: ctx.Done(), NewSession: editor.NewIndexSessions(indexer).OpenIndexSession,
		Reporter: windowsession.NewChangeReporter(&state.Notices.ChangeEvents, indexer, getTextVersions(vaultDeps.TextVersions), diag),
		Passes:   newVaultPasses(vaultDeps, db, current), Triggers: plugins.Triggers, StartFeed: plugins.StartFeed,
		Report: editor.ReportVault(vaultDeps.RecordLog),
	})
	parts := windowParts{
		shouldRebuild: searchDeps.ShouldRebuildIndex,
		indexer:       indexer, embedding: embedding,
		recordOpen: ports.Recorder, lookup: ports.Lookup, importFiles: moves.Tree.Import, diagnostics: diag,
		embedderError: why, closeEmbedder: closeEmbedder, closeIndex: db.Close, closers: s.Closers, leaving: s.Leaving,
	}
	session := newWindowSession(parts, plugins.Vault, runner, vaultDeps, state, page)
	openFile := file.NewOpenVaultFile(ports.Lookup, file.NewOpenFile(vaultDeps.Readers), vaultwiring.OpenPluginFile(vaultDeps.Options), vaultwiring.GetMediaType(), plugins.ReaderTypes)
	inst := editor.NewInstallation(page, editor.Lifecycle{
		Show:  session.cases.show,
		Flush: session.cases.shutdown.flush, FlushKeepOpen: session.cases.shutdown.flushKeepOpen, Close: session.cases.shutdown.close,
	}, session.tools.importFiles, openFile, pages...)

	window := &Routes{Installation: inst, Session: state, Page: page}
	handler := windowvault.NewHandler(window.Session, window.Session.Notices)
	window.Installation.Mount(editor.NewRoute(windowvault.NewRoute(handler, window.Page.Gate.CountQuestions())))
	mountWorkspace(window, db)
	window.Installation.Mount(editor.NewRoute(windowstate.NewRoute(window.Page.Window, window.Page.Gate.CountQuestions())))
	mountFile(window, vaultDeps, db, plugins, &notes.Place, textWrites{index: indexing.NewUpdateIndex(current.Get).Execute, wake: writeWake, wakeSources: wakeSources})
	mountNote(window, &notes, db, plugins.Kinds.List, writeWake)
	mountHistory(window, ports, vaultDeps, db, &notes.Place, plugins.GetPluginName)
	mountVaults(window, ports, vaultDeps.Readers, moves.Change, session.open, editor.GetFrameDialog(s.Frame))
	mountRemoteVaults(window, ports, moves.Change, vaultwiring.CreateIdentity(vaultDeps.Options), plugins, vaultDeps.Clock)
	window.Plugins = PluginAccess{
		WriteWake: writeWake, WakeSources: wakeSources, Notes: pluginNotes, Moves: tellMove,
		Vaults: newPluginVaultList(state, moves.Change, ports, vaultDeps.Readers, session.cases.openPlugin), ShowTab: session.tools.showTab,
	}
	return window, Launch{
		Start:  session.cases.start,
		Server: editor.NewFileServer(&state.Runtime, page.Window, openFile), CloseSource: closeEmbedder, Source: source, Generations: generations,
	}
}

func newWindowNotes(
	vaultDeps vaultwiring.Parts, db *vaultwiring.Index, views vaultwiring.NoteViews, current *indexing.CurrentRefresh, wake indexing.WriteWake,
) (vaultwiring.NoteUseCases, hostvault.NoteChanges) {
	update := indexing.NewUpdateIndex(current.Get).Execute
	notes := vaultwiring.CreateNoteUseCases(vaultDeps, db, update, views)
	pluginNotes := vaultwiring.CreateNoteUseCases(vaultDeps, db, update, vaultwiring.NoteViews{Moves: views.Moves})
	return notes, vaultwiring.GetNoteChanges(pluginNotes, wake.ReportWrites)
}

func CreateView(notices *editor.Notices) windowsession.View {
	return windowsession.NewView(&notices.Places, &notices.Edits, &notices.ChangeEvents)
}
