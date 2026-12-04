package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/crashfile"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	indexnote "github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	pluginvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	windowcatalog "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/catalog"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/command"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/connectioncall"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	filewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/file"
	mediawindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/media"
	notewindow "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor/note"
	windowidentity "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/identity"
	windowkeyfile "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/keyfile"
	windowlogs "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/logs"
	windowplugin "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/plugin"
	windowremotevault "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/remotevault"
	windowsearch "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/search"
	windowsettings "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/settings"
	windowtext "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/text"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/vaults"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/workspace"
	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultfolder"
	machineadapter "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/machine"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/windowport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	keyfileusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/keyfile"
	logsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginprocess"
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

func mountCatalog(w *windowRoutes, install pluginInstall, exec *PluginExecution, settingsDeps settingsParts) {
	if plugins := getPluginCatalog(install.PluginCatalog, settingsDeps.HandleError); plugins != nil {
		handler := windowcatalog.NewHandler(plugins, exec.Runtime.Listing.ListPlugins)
		w.Installation.Mount(editor.NewRoute(windowcatalog.NewRoute(handler, w.page.Gate.CountQuestions())))
	}
}

func mountMedia(w *windowRoutes, vaultDeps vaultParts) {
	resolve := file.NewResolveAddress(file.NewStatFile(vaultDeps.Readers), openPluginFile(vaultDeps.Options), getMediaType(), w.page.Media.GetMediaAddress, w.page.Media.GetPluginFileAddress)
	handler := mediawindow.NewHandler(&w.session.Runtime, resolve)
	w.Installation.Mount(editor.NewRoute(mediawindow.NewRoute(handler, w.page.Gate.CountQuestions())))
}

func mountCommand(w *windowRoutes, install pluginInstall, exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts) {
	var versions plugincommand.VersionItems
	if menu := openVersionItems(install, exec, settingsDeps, vaultDeps); menu != nil {
		versions = menu
	}
	commands := newPluginCommands(getWhenConfig(settingsDeps, exec.Runtime.Listing), vaultDeps, exec, versions)
	handler := command.NewHandler(&w.session.Runtime, commands.Listing, commands.RunCommand, commands.ListItems)
	w.Installation.Mount(editor.NewRoute(command.NewRoute(w.page.Gate.CountQuestions(), handler)))
	w.Installation.Mount(editor.NewRoute(command.NewContributionRoute(w.page.Gate.CountQuestions(), handler)))
	w.Installation.Mount(editor.NewRoute(command.NewVersionRoute(w.page.Gate.CountQuestions(), handler)))
}

func mountText(w *windowRoutes, vaultDeps vaultParts) {
	handler := windowtext.NewUnavailable()
	if versions := vaultDeps.TextVersions; versions != nil {
		handler = windowtext.NewHandler(&w.session.Runtime, textversion.NewFileText(versions.Texts, versions.Versions))
	}
	w.Installation.Mount(editor.NewRoute(windowtext.NewRoute(handler, w.page.Gate.CountQuestions())))
}

func mountVaults(w *windowRoutes, ports registry.Ports, readers vaultport.VaultReaders, change vaultListUseCases, open *windowsession.OpenVault, dialog editor.PathDialog) {
	handler := vaults.NewHandler(
		&w.session.Runtime,
		vault.NewListVaults(ports.Vaults, readers),
		vault.NewAddVault(change.Add, readers),
		vault.NewRenameVault(ports.Lookup, change.Rename, readers),
		open,
		change.Remove,
	)
	path, served := vaults.NewRoute(handler, w.page.Gate.CountQuestions())
	w.Installation.Mount(editor.NewRoute(path, served))
	if dialog != nil {
		w.Installation.Mount(editor.NewRoute(vaults.NewDialogRoute(picker.NewChooseFolder(dialog), picker.NewSaveText(dialog, filesystem.TextFiles{}), w.page.Gate.CountQuestions())))
	}
}

func mountSearch(w *windowRoutes, session windowSearch, searchDeps textSearch, lender *hostendpoint.Lender, clock TimeSource, runs *searchquery.SearchRuns) {
	status := editor.SearchTasks{Tasks: w.page.Window}
	finds := newSearch(searchDeps, session.index, session.source.searchSource, status.ReportWordsAlone, status.ClearWordsAlone)
	stats := search.NewStats(session.index.ChunkVectors(), clock)
	handler := windowsearch.NewHandler(
		&w.session.Runtime,
		search.NewFindNames(session.index.NoteQueries(), session.kinds),
		search.NewFindText(finds, session.index.NoteQueries(), session.index.NoteQueries(), session.kinds),
		searchcancel.NewSearches(clock),
		windowsearch.IndexStats{Stats: stats, Source: session.source.searchSource},
	)
	access := buildPluginSearch(searchDeps, session.index, session.source, status.ReportFloorError, stats).CreateAccess(runs)
	lender.Update(func(l *hostendpoint.Lent) { l.Search = access })
	w.Installation.Mount(editor.NewRoute(windowsearch.NewRoute(handler, w.page.Gate.CountQuestions())))
}

// textWrites is what a whole text file written by the window updates: the index, and the vector pass.
type textWrites struct {
	index edit.IndexUpdater
	wake  indexing.WriteWake
}

func mountFile(w *windowRoutes, vaultDeps vaultParts, db *vaultIndex, plugins windowPlugins, placing *notePlacementUseCases, writes textWrites) {
	readers, kinds, files := vaultDeps.Readers, plugins.kinds, plugins.files
	folders := filewindow.NewFolders(
		&w.session.Runtime,
		file.NewListFolder(file.NewGetFolderEntries(readers, db.NoteQueries()), kinds.list),
		file.NewListFileKinds(kinds.files, kinds.choice),
		file.NewCreateFolder(vaultDeps.Writers, w.page.Writes.AdmitWrite),
	)
	moveFile := note.NewMoveFile(placing.Move, db.Sources(), w.page.Writes.AdmitWrite).WithAbsent(vaultDeps.AbsentFiles)
	removeFile := note.NewRemoveFile(&placing.Remove)
	changes := filewindow.NewChanges(&w.session.Runtime, w.session.Notices, &moveFile, &removeFile, &placing.EmptyTrash, w.page.Writes.ReportIndex)
	downloads := filewindow.NewDownloads(&w.session.Runtime, file.NewFetchFile(files), file.NewDropDownload(files), file.NewGetDownloadProgress(files))
	write := file.NewWriteFile(vaultDeps.Writers, writes.index).WithAdmission(w.page.Writes.AdmitWrite)
	texts := filewindow.NewTexts(&w.session.Runtime, file.NewReadText(readers, vaultDeps.Writers), &write, w.page.Writes.ReportIndex, writes.wake)
	handler := filewindow.NewHandler(folders, changes, downloads, texts)
	path, served := filewindow.NewRoute(handler, w.page.Gate.CountQuestions())
	w.Installation.Mount(editor.NewRoute(path, served))
}

func mountWorkspace(w *windowRoutes, db *vaultIndex) {
	store := index.NewOpenTabs(db.DB)
	links := tablinks.New(workspace.LinkGrace, workspace.ScheduleAfter, workspace.NewLinkEvents())
	handler := workspace.NewHandler(w.session, w.session.Notices, w.session, vault.NewWriteOpenTabs(store), vault.NewReadOpenTabs(store), links)
	w.Installation.Mount(editor.NewRoute(workspace.NewRoute(handler, w.page.Gate.CountQuestions())))
}

func mountNote(w *windowRoutes, notes *noteUseCases, db *vaultIndex, kinds windowport.TabKinds, wake indexing.WriteWake) {
	queries := createQueryUseCases(db)
	writes := w.page.Writes
	prose := notewindow.NewProse(
		&w.session.Runtime, &notes.Edit.Read, &notes.Edit.Write, &notes.Edit.Create, &notes.Place.Rename, &notewindow.Writes{ReportIndex: writes.ReportIndex, WriteWake: wake},
	)
	outlining := notewindow.NewOutline(
		&w.session.Runtime,
		query.NewGetOpeningNote(db.NoteQueries()),
		query.NewGetRelatedNotesView(db.NoteQueryReads(), db.NoteQueries(), db.NoteQueries(), kinds),
		query.NewListHeadings(db.NoteQueries()),
	)
	links := notewindow.NewLinks(&w.session.Runtime, query.NewResolveLinks(db.NoteQueries()), &notes.Connect.CreateInRelation, &queries.Refer.Backlinks, writes.ReportIndex)
	connections := notewindow.NewConnections(
		&w.session.Runtime, &queries.Browse.Connection, &notes.Connect.SaveConnection, &notes.Connect.DeleteConnectionSide, &notes.Connect.DeleteConnection, &notes.Connect.Join,
	).ReportIndexTo(writes.ReportIndex)
	handler := notewindow.NewHandler(w.session.Notices, prose, outlining, links, connections)
	w.Installation.Mount(editor.NewRoute(notewindow.NewRoute(handler, w.page.Gate.CountQuestions())))
}

func openGetSettings(s settingsParts) *settings.Get {
	return settings.NewGet(createSettingsStore(s).ReadJSON, s.Infos.GetPluginInfos, func() []plugin.Setting { return listAppSettings(s) }, settingsadapter.GetAppSettingGroups)
}

func mountSettings(w *windowRoutes, settingsDeps settingsParts, dialog editor.PathDialog) {
	choice := windowsettings.NewUnavailablePathChoice()
	if dialog != nil {
		choice = windowsettings.NewPathChooser(settings.NewChoosePluginPath(dialog, settingsDeps.Infos.GetPluginInfos, getSettingsWriter(settingsDeps)))
	}
	handler := windowsettings.NewHandler(windowsettings.NewValues(openGetSettings(settingsDeps), openWriteSettings(settingsDeps), openWatchSettings(settingsDeps)), choice)
	w.Installation.Mount(editor.NewRoute(windowsettings.NewRoute(handler, w.page.Gate.CountQuestions())))
}

func mountPluginData(w *windowRoutes, vaultDeps vaultParts) {
	folders := windowsettings.NewUnavailablePluginData()
	if data := openPluginData(vaultDeps.Options, vaultDeps.TextVersions); data != nil {
		folders = windowsettings.NewPluginFolders(data, &w.session.Runtime)
	}
	w.Installation.Mount(editor.NewRoute(windowsettings.NewPluginDataRoute(folders, w.page.Gate.CountQuestions())))
}

func mountPlugin(w *windowRoutes, install pluginInstall, exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts) {
	watch := pluginprocess.NewWatchProcesses(exec.Processes, exec.Health, exec.Runtime.Resolver, getConnectionResolve(install, exec, settingsDeps, vaultDeps), vaultDeps.Clock)
	handler := windowplugin.NewHandler(watch, settings.NewRetryPlugin(exec.Runtime.RetryPlugin))
	w.Installation.Mount(editor.NewRoute(windowplugin.NewRoute(handler, w.page.Gate.CountQuestions())))
}

func openRecordLog(indexPath string, entries *logsusecase.Entries, getLevel func() domainlogs.Level, timer TimeSource) *logsusecase.Record {
	return logsusecase.NewRecord(entries, logfiles.NewBesideIndex(indexPath), getLevel, timer)
}

func openOptionalRecordLog(indexPath string, res *Resources) func(domainlogs.Entry) {
	if res == nil {
		return nil
	}
	record := openRecordLog(indexPath, getLogEntries(res), res.settingFiles.GetLogLevel, GetClock(res))
	return windowlogs.NewRecordFunc(record, res.ErrorHandler)
}

// RecordStart writes the entry that names the build into the log beside the index.
func (c Config) RecordStart(res *Resources, build domainlogs.Build) {
	if record := openOptionalRecordLog(c.IndexPath, res); record != nil {
		record(domainlogs.CreateStartEntry(build))
	}
}

func mountLogs(w *windowRoutes, entries *logsusecase.Entries, install pluginInstall, settingsDeps settingsParts, vaultDeps vaultParts) {
	record := openRecordLog(vaultDeps.IndexPath, entries, settingsDeps.SettingsFiles.GetLogLevel, vaultDeps.Clock)
	reportError(settingsDeps.HandleError, logsusecase.NewReportCrash(crashfile.NewBesideIndex(vaultDeps.IndexPath), record).Execute())
	w.page.Gate.SetCallTrace(vaultDeps.Clock, vaultDeps.RecordLog)
	install.Endpoints.Lender.Update(func(l *hostendpoint.Lent) { l.Logs = record })
	watch := logsusecase.NewWatch(entries, logfiles.NewBesideIndex(vaultDeps.IndexPath), vaultDeps.Clock)
	handler := windowlogs.NewHandler(watch, record, settingsDeps.SettingsFiles.GetLogLevel, writeLogLevel(settingsDeps))
	w.Installation.Mount(editor.NewRoute(windowlogs.NewRoute(handler, w.page.Gate.CountQuestions())))
}

func shareEditorWindow(db *vaultIndex, opened *windowRoutes, showTab windowsession.ShowTab, install pluginInstall, vaultDeps vaultParts) {
	view := createWindowView(opened.session.Notices)
	focusFile := file.NewFocusFile(vaultDeps.Readers, view)
	window := hostendpoint.NewWindowAccess(&opened.session.Runtime, &opened.session.Tabs, query.NewFocusNote(db.NoteQueries(), view), focusFile, showTab)
	install.Endpoints.Lender.Update(func(l *hostendpoint.Lent) { l.Window = window })
}

func newPluginVaultList(
	runtime *windowsession.Runtime, changes vaultListUseCases, lookup vaultport.VaultLookup, readers vaultport.VaultReaders, open windowsession.OpenPluginVault,
) pluginvault.ListAccess {
	return pluginvault.NewListAccess(
		vault.NewAddVault(changes.Add, readers), vault.NewRenameVault(lookup, changes.Rename, readers), changes.Remove, open,
		registry.NewFolderCheck(readers), func() domain.VaultID { return runtime.GetCurrentVault().ID },
	)
}

func getReadVault(searchDeps vaultIndexPlan, vaultDeps vaultParts, db *vaultIndex) indexing.ReadWholeVaultOpener {
	return func(
		ctx context.Context, source searchsourceport.Source, v domain.Vault, rebuild bool,
	) (indexing.ReadWholeVault, error) {
		search := searchDeps
		search.ShouldRebuildIndex = rebuild
		return readWholeVault(search, ctx, db, source, v, createRefresh(vaultDeps, db, db.Notes()))
	}
}

func (s windowStartup) newIndexWorker(
	searchDeps vaultIndexPlan, vaultDeps vaultParts, runtime *windowsession.Runtime, tasks windowport.Tasks, embedding *indexing.EmbeddingSetup, indexChanged func(context.Context, domain.Vault),
) *indexing.Worker {
	return indexing.NewWorker(indexing.Config{
		Reading:      getReadVault(searchDeps, vaultDeps, s.db),
		Source:       embedding.GetSource(),
		VectorCounts: indexing.NewVectorCounts(embedding, runtime).Execute,
		IndexChanged: indexChanged,
		Events:       windowsession.NewIndexEvents(runtime, tasks, s.opening.Out, vaultDeps.RecordLog),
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

func getTextVersions(versions *textVersions) windowsession.TextVersions {
	if versions != nil {
		return versions.Changes
	}
	return nil
}

func getTriggerSource(install pluginInstall, exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts, frontmatter *indexnote.FrontmatterChanges) windowsession.TriggerSource {
	return windowsession.TriggerSource{
		Open: func() windowsession.TriggerRunner {
			if triggers := openTriggers(install, exec, settingsDeps, vaultDeps); triggers != nil {
				return triggers
			}
			return nil
		},
		Watch:            settingsDeps.PluginChanges.Subscribe,
		WatchFrontmatter: frontmatter.Watch,
	}
}

func startVault(vaultDeps vaultParts, db *vaultIndex, current *indexing.CurrentRefresh) windowsession.VaultPassesFunc {
	return func(
		ctx context.Context, v domain.Vault, rebuild bool, report windowsession.Reporters,
	) windowsession.StartedPasses {
		opening := createVaultOpener(vaultDeps, db)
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

func mountConnectionCall(w *windowRoutes, install pluginInstall, exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts) {
	calls := getForwardedCalls(settingsDeps.ConnectionTypes, install.Endpoints.Endpoint)
	handler := connectioncall.NewService(calls, openRowLists(install, exec, settingsDeps, vaultDeps), searchcancel.NewSearches(vaultDeps.Clock))
	w.Installation.Mount(editor.NewRoute(connectioncall.NewRoute(handler, w.page.Gate.CountQuestions())))
}

func getConnectionResolve(install pluginInstall, exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts) connectionport.ResolveConnection {
	deps, ok := openConnectionDeps(install, exec, settingsDeps, vaultDeps)
	if !ok {
		return nil
	}
	return connection.NewResolve(deps).Execute
}

func getFeedStart(exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts, db *vaultIndex) func(ctx context.Context, v domain.Vault) func() {
	events := windowsession.FeedEvents{
		WatchWrites:    db.FeedChanges().Watch,
		WatchPlugins:   settingsDeps.PluginChanges.Subscribe,
		ReadHead:       db.FileChanges().GetHead,
		ListFiles:      db.FileChanges().ListChangedFiles,
		GetContentType: exec.Watch.GetContentType,
		Emit: func(v domain.Vault, types []domain.FileType) {
			exec.Runtime.EmitFilesChanged(string(v.ID), types)
		},
		Quiet:       windowsession.FeedQuietPeriod,
		CreateTimer: vaultDeps.Clock.StartTimer,
	}
	return events.Start
}

func mountIdentity(w *windowRoutes, install pluginInstall, vaultDeps vaultParts, res *Resources, dialog editor.PathDialog) {
	handler := windowidentity.NewService(openIdentityUseCases(install, vaultDeps, res, dialog))
	w.Installation.Mount(editor.NewRoute(windowidentity.NewRoute(handler, w.page.Gate.CountQuestions())))
}

func mountKeyFile(w *windowRoutes, res *Resources) {
	if res != nil && res.KeyFile != nil {
		file := res.KeyFile
		handler := windowkeyfile.NewHandler(windowkeyfile.UseCases{
			GetState: keyfileusecase.NewGetState(file),
			Choose:   keyfileusecase.NewChoose(file, settingsadapter.WriteKeyFileMode),
			Unlock:   keyfileusecase.NewUnlock(file),
		})
		w.Installation.Mount(editor.NewRoute(windowkeyfile.NewRoute(handler, w.page.Gate.CountQuestions())))
	}
}

func mountRemoteVaults(w *windowRoutes, ports registry.Ports, add vault.Add, plugins windowPlugins, now machineport.Clock) {
	folders, user := vaultfolder.Folders{}, machineadapter.UserFolders{}
	w.Installation.Mount(editor.NewRoute(windowremotevault.NewRoute(windowremotevault.NewHandler(
		vault.NewListRemoteVaults(plugins.remoteVaults),
		vault.NewSuggestVaultPath(plugins.newVaultsFolder, user, folders, folders),
		vault.NewOpenRemoteVault(ports.Vaults, ports.Remover, vault.RemoteVaultPlaces{Paths: folders, Folders: folders, User: user}, add, plugins.remoteVaults, now),
	), w.page.Gate.CountQuestions())))
}
