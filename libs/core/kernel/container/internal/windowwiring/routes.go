package windowwiring

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	pluginvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	filewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/file"
	mediawindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/media"
	notewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/note"
	windowremotevault "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/remotevault"
	windowsearch "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/search"
	windowsettings "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/settings"
	windowtext "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/text"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/vaults"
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
	finds := searchwiring.NewSearch(searchDeps, session.Index, session.Source.SearchSource, status.ReportWordsAlone, status.ClearWordsAlone)
	stats := search.NewStats(session.Index.ChunkVectors(), clock)
	handler := windowsearch.NewHandler(
		&w.Session.Runtime,
		search.NewFindNames(session.Index.NoteQueries(), session.Kinds),
		search.NewFindText(finds, session.Index.NoteQueries(), session.Index.NoteQueries(), session.Kinds),
		searchcancel.NewSearches(clock),
		windowsearch.IndexStats{Stats: stats, Source: session.Source.SearchSource},
	)
	access := searchwiring.BuildPluginSearch(searchDeps, session.Index, session.Source, status.ReportFloorError, stats).CreateAccess(runs)
	lender.Update(func(l *hostendpoint.Lent) { l.Search = access })
	w.Installation.Mount(editor.NewRoute(windowsearch.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

// textWrites is what a whole text file written by the window updates: the index, and the vector pass.
type textWrites struct {
	index edit.IndexUpdater
	wake  indexing.WriteWake
}

func mountFile(w *Routes, vaultDeps vaultwiring.Parts, db *vaultwiring.Index, plugins Plugins, placing *vaultwiring.NotePlacementUseCases, writes textWrites) {
	readers, kinds, files := vaultDeps.Readers, plugins.Kinds, plugins.Files
	folders := filewindow.NewFolders(
		&w.Session.Runtime,
		file.NewListFolder(file.NewGetFolderEntries(readers, db.NoteQueries()), kinds.List),
		file.NewListFileKinds(kinds.Files, kinds.Choice),
		file.NewCreateFolder(vaultDeps.Writers, w.Page.Writes.AdmitWrite),
	)
	moveFile := note.NewMoveFile(placing.Move, db.Sources(), w.Page.Writes.AdmitWrite).WithAbsent(vaultDeps.AbsentFiles)
	removeFile := note.NewRemoveFile(&placing.Remove)
	changes := filewindow.NewChanges(&w.Session.Runtime, w.Session.Notices, &moveFile, &removeFile, &placing.EmptyTrash, w.Page.Writes.ReportIndex)
	downloads := filewindow.NewDownloads(&w.Session.Runtime, file.NewFetchFile(files), file.NewDropDownload(files), file.NewGetDownloadProgress(files))
	write := file.NewWriteFile(vaultDeps.Writers, writes.index).WithAdmission(w.Page.Writes.AdmitWrite)
	texts := filewindow.NewTexts(&w.Session.Runtime, file.NewReadText(readers, vaultDeps.Writers), &write, w.Page.Writes.ReportIndex, writes.wake)
	handler := filewindow.NewHandler(folders, changes, downloads, texts)
	path, served := filewindow.NewRoute(handler, w.Page.Gate.CountQuestions())
	w.Installation.Mount(editor.NewRoute(path, served))
}

func mountWorkspace(w *Routes, db *vaultwiring.Index) {
	store := index.NewOpenTabs(db.DB)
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
		query.NewGetOpeningNote(db.NoteQueries()),
		query.NewGetRelatedNotesView(db.NoteQueryReads(), db.NoteQueries(), db.NoteQueries(), kinds),
		query.NewListHeadings(db.NoteQueries()),
	)
	links := notewindow.NewLinks(&w.Session.Runtime, query.NewResolveLinks(db.NoteQueries()), &notes.Connect.CreateInRelation, &queries.Refer.Backlinks, writes.ReportIndex)
	connections := notewindow.NewConnections(
		&w.Session.Runtime, &queries.Browse.Connection, &notes.Connect.SaveConnection, &notes.Connect.DeleteConnectionSide, &notes.Connect.DeleteConnection, &notes.Connect.Join,
	).ReportIndexTo(writes.ReportIndex)
	handler := notewindow.NewHandler(w.Session.Notices, prose, outlining, links, connections)
	w.Installation.Mount(editor.NewRoute(notewindow.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func MountSettings(w *Routes, settingsDeps settingswiring.Parts, dialog editor.PathDialog) {
	choice := windowsettings.NewUnavailablePathChoice()
	if dialog != nil {
		choice = windowsettings.NewPathChooser(settings.NewChoosePluginPath(dialog, settingsDeps.Infos.GetPluginInfos, settingswiring.GetSettingsWriter(settingsDeps)))
	}
	values := windowsettings.NewValues(settingswiring.OpenGetSettings(settingsDeps), settingswiring.OpenWriteSettings(settingsDeps), settingswiring.OpenWatchSettings(settingsDeps))
	handler := windowsettings.NewHandler(values, choice)
	w.Installation.Mount(editor.NewRoute(windowsettings.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func MountPluginData(w *Routes, vaultDeps vaultwiring.Parts) {
	folders := windowsettings.NewUnavailablePluginData()
	if data := vaultwiring.OpenPluginData(vaultDeps.Options, vaultDeps.TextVersions); data != nil {
		folders = windowsettings.NewPluginFolders(data, &w.Session.Runtime)
	}
	w.Installation.Mount(editor.NewRoute(windowsettings.NewPluginDataRoute(folders, w.Page.Gate.CountQuestions())))
}

func ShareEditorWindow(db *vaultwiring.Index, opened *Routes, showTab windowsession.ShowTab, lender *hostendpoint.Lender, vaultDeps vaultwiring.Parts) {
	view := CreateView(opened.Session.Notices)
	focusFile := file.NewFocusFile(vaultDeps.Readers, view)
	window := hostendpoint.NewWindowAccess(&opened.Session.Runtime, &opened.Session.Tabs, query.NewFocusNote(db.NoteQueries(), view), focusFile, showTab)
	lender.Update(func(l *hostendpoint.Lent) { l.Window = window })
}

func newPluginVaultList(
	runtime *windowsession.Runtime, changes vaultwiring.VaultListUseCases, lookup vaultport.VaultLookup, readers vaultport.VaultReaders, open windowsession.OpenPluginVault,
) pluginvault.ListAccess {
	return pluginvault.NewListAccess(
		vault.NewAddVault(changes.Add, readers), vault.NewRenameVault(lookup, changes.Rename, readers), changes.Remove, open,
		registry.NewFolderCheck(readers), func() domain.VaultID { return runtime.GetCurrentVault().ID },
	)
}

func getReadVault(searchDeps vaultwiring.IndexPlan, vaultDeps vaultwiring.Parts, db *vaultwiring.Index) indexing.ReadWholeVaultOpener {
	return func(
		ctx context.Context, source searchsourceport.Source, v domain.Vault, rebuild bool,
	) (indexing.ReadWholeVault, error) {
		search := searchDeps
		search.ShouldRebuildIndex = rebuild
		return vaultwiring.ReadWholeVault(search, ctx, db, source, v, vaultwiring.CreateRefresh(vaultDeps, db, db.Notes()))
	}
}

func (s Startup) newIndexWorker(
	searchDeps vaultwiring.IndexPlan, vaultDeps vaultwiring.Parts, runtime *windowsession.Runtime, tasks windowport.Tasks,
	embedding *indexing.EmbeddingSetup, indexChanged func(context.Context, domain.Vault),
) *indexing.Worker {
	return indexing.NewWorker(indexing.Config{
		Reading:      getReadVault(searchDeps, vaultDeps, s.DB),
		Source:       embedding.GetSource(),
		VectorCounts: indexing.NewVectorCounts(embedding, runtime).Execute,
		IndexChanged: indexChanged,
		Events:       windowsession.NewIndexEvents(runtime, tasks, s.Out, vaultDeps.RecordLog),
		Quiet:        indexing.QuietPeriod,
		CreateTimer:  vaultDeps.Clock.StartTimer,
	})
}

func newIndexSession(worker *indexing.Worker) func(domain.Vault) windowsession.IndexSession {
	return func(v domain.Vault) windowsession.IndexSession {
		session := worker.NewSession(v)
		return windowsession.IndexSession{
			Run: func(ctx context.Context, rebuild bool, read windowsession.ReadNotes) {
				session.Run(ctx, rebuild, indexing.ReadNotes(read))
			},
			ReportVersionsChanged: session.ReportVersionsChanged,
		}
	}
}

func getTextVersions(versions *vaultwiring.TextVersions) windowsession.TextVersions {
	if versions != nil {
		return versions.Changes
	}
	return nil
}

func startVault(vaultDeps vaultwiring.Parts, db *vaultwiring.Index, current *indexing.CurrentRefresh) windowsession.VaultPassesFunc {
	return func(
		ctx context.Context, v domain.Vault, rebuild bool, report windowsession.Reporters,
	) windowsession.StartedPasses {
		opening := vaultwiring.CreateVaultOpener(vaultDeps, db)
		opening.ShouldRebuild = rebuild
		var changed func(indexing.VaultChanges)
		if report.NotifyChanged != nil {
			changed = func(m indexing.VaultChanges) { report.NotifyChanged(m.Paths, m.Assets, m.ShouldReload) }
		}

		open := opening.Begin(ctx, v, changed, report.Failed)
		refresh := opening.GetRefresh()
		return windowsession.StartedPasses{
			Read:      open.Read,
			Run:       open.Run,
			Unwatched: open.GetUnwatchedReason(),
			Publish:   func() { current.Publish(refresh) },
			Retire:    current.Retire,
		}
	}
}

func mountRemoteVaults(w *Routes, ports registry.Ports, add vault.Add, plugins Plugins, now machineport.Clock) {
	folders, user := vaultfolder.Folders{}, machineadapter.UserFolders{}
	w.Installation.Mount(editor.NewRoute(windowremotevault.NewRoute(windowremotevault.NewHandler(
		vault.NewListRemoteVaults(plugins.RemoteVaults),
		vault.NewSuggestVaultPath(plugins.NewVaultsFolder, user, folders, folders),
		vault.NewOpenRemoteVault(ports.Vaults, ports.Remover, vault.RemoteVaultPlaces{Paths: folders, Folders: folders, User: user}, add, plugins.RemoteVaults, now),
	), w.Page.Gate.CountQuestions())))
}
