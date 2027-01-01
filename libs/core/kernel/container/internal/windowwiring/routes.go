package windowwiring

import (
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexskips"

	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	pluginvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	filewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/file"
	mediawindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/media"
	notewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/note"
	windowhistory "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/history"
	windowremotevault "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/remotevault"
	windowsearch "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/search"
	windowsettings "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/settings"
	windowtext "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/text"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/vaults"
	windowvectorrecipe "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/vectorrecipe"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/workspace"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/searchwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultfolder"
	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/windowport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/tablinks"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/picker"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vectorrecipe"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func MountMedia(w *Routes, vaultDeps vaultwiring.Parts) {
	resolve := file.NewResolveAddress(
		file.NewStatFile(vaultDeps.Readers), vaultwiring.OpenPluginFile(vaultDeps.Options), vaultwiring.GetMediaType(), w.Page.Media.GetMediaAddress, w.Page.Media.GetPluginFileAddress,
	)
	handler := mediawindow.NewHandler(&w.Session.Runtime, resolve)
	w.Installation.Mount(editor.NewRoute(mediawindow.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func MountText(w *Routes, vaultDeps vaultwiring.Parts) {
	handler := windowtext.NewUnavailable()
	if versions := vaultDeps.TextVersions; versions != nil {
		handler = windowtext.NewHandler(&w.Session.Runtime, textversion.NewFileText(versions.Texts, versions.Versions))
	}
	w.Installation.Mount(editor.NewRoute(windowtext.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func mountVaults(w *Routes, ports registry.Ports, readers vaultport.VaultReaders, change vaultwiring.VaultListUseCases, open *windowsession.OpenVault, dialog editor.PathDialog) {
	handler := vaults.NewHandler(
		&w.Session.Runtime,
		vault.NewListVaults(ports.Vaults, readers),
		vault.NewAddVault(change.Add, readers),
		vault.NewRenameVault(ports.Lookup, change.Rename, readers),
		open,
		change.Remove,
	)
	path, served := vaults.NewRoute(handler, w.Page.Gate.CountQuestions())
	w.Installation.Mount(editor.NewRoute(path, served))
	if dialog != nil {
		w.Installation.Mount(editor.NewRoute(vaults.NewDialogRoute(picker.NewChooseFolder(dialog), picker.NewSaveText(dialog, filesystem.TextFiles{}), w.Page.Gate.CountQuestions())))
	}
}

func MountSearch(w *Routes, session Search, searchDeps vaultwiring.TextSearch, lender *hostendpoint.Lender, clock vaultwiring.Clock, runs *searchquery.SearchRuns) {
	status := editor.SearchTasks{Tasks: w.Page.Window}
	finds := searchwiring.NewSearch(searchDeps, session.Index, session.Source.SearchSource, searchwiring.GetSourceStatus(status))
	stats := search.NewStats(session.Index.Chunks().Vectors(), clock)
	names := search.NewFindNames(session.Index.Notes().Queries(), session.Kinds, searchDeps.PluginReader)
	handler := windowsearch.NewHandler(
		&w.Session.Runtime,
		names,
		search.NewFindText(finds, session.Index.Notes().Queries(), session.Index.Notes().Queries(), session.Kinds),
		searchcancel.NewSearches(clock),
		windowsearch.IndexStats{Stats: stats, Source: session.Source.SearchSource},
	)
	access := searchwiring.BuildPluginSearch(searchDeps, session.Index, session.Source, status, stats).CreateAccess(runs)
	lender.Update(func(l *hostendpoint.Lent) { l.Search = access })
	w.Installation.Mount(editor.NewRoute(windowsearch.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

// MountVectorRecipes serves the recipes the index keeps vectors of.
func MountVectorRecipes(w *Routes, db *vaultwiring.Index, deletion *vectorrecipe.DeleteVectorRecipe) {
	handler := windowvectorrecipe.NewHandler(vectorrecipe.NewListVectorRecipes(db.Chunks().VectorIndex()), deletion)
	w.Installation.Mount(editor.NewRoute(windowvectorrecipe.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

// textWrites is what a file written or deleted by the window updates: the index, the vector pass, and the pass over the
// texts of the files.
type textWrites struct {
	index       edit.IndexUpdater
	wake        indexing.WriteWake
	wakeSources func(domain.VaultID)
}

func mountFile(w *Routes, vaultDeps vaultwiring.Parts, db *vaultwiring.Index, plugins Plugins, placing *vaultwiring.NotePlacementUseCases, writes textWrites) {
	readers, kinds, files := vaultDeps.Readers, plugins.Kinds, plugins.Files
	folders := filewindow.NewFolders(
		&w.Session.Runtime,
		file.NewListFolder(file.NewGetFolderEntries(readers, db.Notes().Queries()), kinds.List),
		kinds.FileKinds,
		file.NewCreateFolder(vaultDeps.Writers, w.Page.Writes.AdmitWrite),
	)
	moveFile := note.NewMoveFile(placing.Move, db.Chunks().Sources(), w.Page.Writes.AdmitWrite).WithAbsent(vaultDeps.AbsentFiles)
	removeFile, emptyTrash := note.NewRemoveFile(&placing.Remove), placing.EmptyTrash.WithReport(writes.wakeSources)
	changes := filewindow.NewChanges(&w.Session.Runtime, w.Session.Notices, &moveFile, &removeFile, &emptyTrash, w.Page.Writes.ReportIndex)
	fetch := file.NewFetchFile(files)
	downloads := filewindow.NewDownloads(&w.Session.Runtime, fetch, file.NewDropDownload(files), file.NewGetDownloadProgress(files))
	read := file.NewReadFile(readers, vaultDeps.Writers)
	save := file.NewSaveText(read, vaultDeps.Writers, writes.index, vaultDeps.Clock, w.Page.Writes.AdmitWrite)
	texts := filewindow.NewTexts(&w.Session.Runtime, file.NewReadText(readers, vaultDeps.Writers), &save, w.Page.Writes.ReportIndex, writes.wake)
	create := file.NewCreateAttachment(file.NewCreateFile(vaultDeps.Writers, writes.index), vaultDeps.AbsentFiles, w.Page.Writes.AdmitWrite)
	attachments := filewindow.NewAttachments(&w.Session.Runtime, file.NewReadAttachment(read, fetch), create, w.Page.Writes.ReportIndex)
	handler := filewindow.NewHandler(folders, changes, downloads, texts, attachments)
	path, served := filewindow.NewRoute(handler, w.Page.Gate.CountQuestions())
	w.Installation.Mount(editor.NewRoute(path, served))
}

func mountHistory(w *Routes, ports registry.Ports, vaultDeps vaultwiring.Parts, db *vaultwiring.Index, placing *vaultwiring.NotePlacementUseCases, names func(pluginID string) string) {
	moveFile := note.NewMoveFile(placing.Move, db.Chunks().Sources(), w.Page.Writes.AdmitWrite).WithAbsent(vaultDeps.AbsentFiles)
	removeFile := note.NewRemoveFile(&placing.Remove)
	handler := windowhistory.NewHandler(
		vaultwiring.NewListChanges(db, names),
		vaultwiring.NewRestoreChange(vaultDeps, db, ports.Vaults, moveFile, removeFile),
		vaultwiring.NewUndoVaultChangeSet(vaultDeps, db, ports.Vaults, moveFile, removeFile),
		db.Vaults().HistoryFiles(),
	)
	w.Installation.Mount(editor.NewRoute(windowhistory.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func mountWorkspace(w *Routes, db *vaultwiring.Index) {
	store := db.Vaults().OpenTabs()
	links := tablinks.New(workspace.LinkGrace, workspace.ScheduleAfter, workspace.NewLinkEvents())
	handler := workspace.NewHandler(w.Session, w.Session.Notices, w.Session, vault.NewWriteOpenTabs(store), vault.NewReadOpenTabs(store), links)
	w.Installation.Mount(editor.NewRoute(workspace.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func mountNote(w *Routes, notes *vaultwiring.NoteUseCases, db *vaultwiring.Index, kinds windowport.TabKinds, wake indexing.WriteWake) {
	queries := vaultwiring.CreateQueryUseCases(db)
	writes := w.Page.Writes
	prose := notewindow.NewProse(
		&w.Session.Runtime, &notes.Edit.Read, &notes.Edit.Write, &notes.Edit.Create, &notes.Place.Rename, &notewindow.Writes{ReportIndex: writes.ReportIndex, WriteWake: wake},
	)
	outlining := notewindow.NewOutline(
		&w.Session.Runtime,
		query.NewGetOpeningNote(db.Notes().Queries()),
		query.NewGetRelatedNotesView(db.Notes().QueryReads(), db.Notes().Queries(), db.Notes().Queries(), kinds),
		query.NewListHeadings(db.Notes().Queries()),
	)
	links := notewindow.NewLinks(&w.Session.Runtime, query.NewResolveLinks(db.Notes().Queries()), &notes.Connect.CreateInRelation, &queries.Refer.Backlinks, writes.ReportIndex)
	connections := notewindow.NewConnections(
		&w.Session.Runtime, &queries.Browse.Connection, &notes.Connect.SaveConnection, &notes.Connect.DeleteConnectionSide, &notes.Connect.DeleteConnection, &notes.Connect.Join,
	).ReportIndexTo(writes.ReportIndex)
	handler := notewindow.NewHandler(w.Session.Notices, prose, outlining, links, connections)
	w.Installation.Mount(editor.NewRoute(notewindow.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

// NewSettingsHandler returns the handler of the settings of a window. A nil dialog leaves the choice of a path unavailable.
func NewSettingsHandler(settingsDeps settingswiring.Parts, dialog editor.PathDialog) *windowsettings.Handler {
	choice := windowsettings.NewUnavailablePathChoice()
	if dialog != nil {
		choice = windowsettings.NewPathChooser(settings.NewChoosePluginPath(dialog, settingsDeps.Infos.GetPluginInfos, settingswiring.GetSettingsWriter(settingsDeps)))
	}
	values := windowsettings.NewValues(settingswiring.OpenGetSettings(settingsDeps), settingswiring.OpenWriteSettings(settingsDeps), settingswiring.OpenWatchSettings(settingsDeps))
	return windowsettings.NewHandler(values, choice)
}

func MountSettings(w *Routes, settingsDeps settingswiring.Parts, dialog editor.PathDialog) {
	handler := NewSettingsHandler(settingsDeps, dialog)
	w.Installation.Mount(editor.NewRoute(windowsettings.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

// PluginDataRemovals are what Delete data uses to remove what a plugin keeps outside its folder.
type PluginDataRemovals struct {
	Cleanup    textversion.StoreCleanup
	GetSources func() textversion.SourceRemoval
	CoreData   map[string]textversion.DataRemoval
	Plugins    textversion.InstalledPlugins
	Stopper    textversion.PluginStopper
}

func MountPluginData(w *Routes, vaultDeps vaultwiring.Parts, db *vaultwiring.Index, removals PluginDataRemovals) {
	folders := windowsettings.NewUnavailablePluginData()
	if data := vaultwiring.OpenPluginData(vaultDeps.Options, vaultDeps.TextVersions); data != nil {
		lists := vaultwiring.NewRemoveFileList(vaultDeps, db, removals.Plugins, w.Session.ReportFilesListed, w.Plugins.WakeSources)
		data = data.WithCleanup(removals.Cleanup).WithSourceRemoval(removals.GetSources).WithCoreData(removals.CoreData).
			WithFileLists(lists, removals.Stopper)
		folders = windowsettings.NewPluginFolders(data, &w.Session.Runtime)
	}
	w.Installation.Mount(editor.NewRoute(windowsettings.NewPluginDataRoute(folders, w.Page.Gate.CountQuestions())))
}

func ShareEditorWindow(db *vaultwiring.Index, opened *Routes, showTab windowsession.ShowTab, lender *hostendpoint.Lender, vaultDeps vaultwiring.Parts) {
	view := CreateView(opened.Session.Notices)
	focusFile := file.NewFocusFile(vaultDeps.Readers, view)
	window := hostendpoint.NewWindowAccess(&opened.Session.Runtime, &opened.Session.Tabs, query.NewFocusNote(db.Notes().Queries(), view), focusFile, showTab)
	lender.Update(func(l *hostendpoint.Lent) { l.Window = window })
}

func newPluginVaultList(
	state *editor.Session, changes vaultwiring.VaultListUseCases, ports registry.Ports, readers vaultport.VaultReaders, open windowsession.OpenPluginVault,
) pluginvault.ListAccess {
	updates := windowsession.NewVaultUpdates(&state.Runtime, &state.Notices.ChangeEvents)
	return pluginvault.NewListAccess(
		vault.NewAddPluginVault(changes.Add, updates), vault.NewRenameVault(ports.Lookup, changes.Rename, readers), changes.Remove, open,
		registry.NewFolderCheck(readers), state.GetCurrentVault,
	)
}

func getReadVault(searchDeps vaultwiring.IndexPlan, vaultDeps vaultwiring.Parts, db *vaultwiring.Index) indexing.ReadWholeVaultOpener {
	return func(
		_ context.Context, source searchsourceport.Source, v domain.Vault, rebuild bool,
	) (indexing.ReadWholeVault, error) {
		search := searchDeps
		search.ShouldRebuildIndex = rebuild
		return vaultwiring.ReadWholeVault(search, db, source, v, vaultwiring.CreateRefresh(vaultDeps, db, db.Notes().Repository()))
	}
}

func (s Startup) newIndexWorker(
	searchDeps vaultwiring.IndexPlan, vaultDeps vaultwiring.Parts, source searchsourceport.Source, counts indexing.GetVectorCounts,
	events indexing.Events, indexChanged indexing.IndexChangeHandler,
) *indexing.Worker {
	return indexing.NewWorker(indexing.Config{
		VectorSkips: indexskips.NewVectorSkips(), TextSkips: indexskips.NewTextSkips(),
		Reading:      getReadVault(searchDeps, vaultDeps, s.DB),
		Source:       source,
		VectorCounts: counts,
		IndexChanged: indexChanged,
		Events:       events,
		Quiet:        indexing.QuietPeriod,
		CreateTimer:  vaultDeps.Clock.StartTimer,
		Now:          vaultDeps.Clock.Now,
	})
}

func getTextVersions(versions *vaultwiring.TextVersions) windowsession.TextVersions {
	if versions != nil {
		return versions.Changes
	}
	return nil
}

func newVaultPasses(vaultDeps vaultwiring.Parts, db *vaultwiring.Index, current *indexing.CurrentRefresh) windowsession.VaultPassesFunc {
	createOpener := func() *indexing.VaultOpener { return vaultwiring.CreateVaultOpener(vaultDeps, db) }
	return editor.NewVaultStarts(indexing.NewStartVault(createOpener, current)).StartVault
}

func mountRemoteVaults(w *Routes, ports registry.Ports, change vaultwiring.VaultListUseCases, identity vaultport.VaultIdentity, plugins Plugins, now machineport.Clock) {
	folders, user := vaultfolder.Folders{}, machineadapter.UserFolders{}
	w.Installation.Mount(editor.NewRoute(windowremotevault.NewRoute(windowremotevault.NewHandler(
		&w.Session.Runtime,
		vault.NewListRemoteVaults(plugins.RemoteVaults),
		vault.NewSuggestVaultPath(plugins.NewVaultsFolder, user, folders, folders),
		vault.NewOpenRemoteVault(ports.Vaults, ports.Remover, vault.RemoteVaultPlaces{Paths: folders, Folders: folders, User: user}, change.Add, plugins.RemoteVaults, now),
		vault.NewRemoveVaultCopy(ports.Lookup, identity, plugins.RemoteVaults, folders, change.Unregister),
	), w.Page.Gate.CountQuestions())))
}
