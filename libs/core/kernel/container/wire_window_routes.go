package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/crashfile"
	indexnote "github.com/jiva-studio/numen/libs/core/kernel/adapter/index/note"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	windowcatalog "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/catalog"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/command"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/connectioncall"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	windowidentity "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/identity"
	windowkeyfile "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/keyfile"
	windowlogs "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/logs"
	windowplugin "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/connectionwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/windowwiring"
	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/logfiles"
	"github.com/jiva-studio/numen/libs/core/kernel/port/connectionport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/connection"
	keyfileusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/keyfile"
	logsusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginprocess"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func mountCatalog(w *windowwiring.Routes, install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts) {
	if plugins := getPluginCatalog(install.PluginCatalog, settingsDeps.HandleError); plugins != nil {
		handler := windowcatalog.NewHandler(plugins, exec.Runtime.Listing.ListPlugins, settingsDeps.HandleError)
		w.Installation.Mount(editor.NewRoute(windowcatalog.NewRoute(handler, w.Page.Gate.CountQuestions())))
	}
}

func mountCommand(w *windowwiring.Routes, install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) {
	var versions plugincommand.VersionItems
	if menu := openVersionItems(install, exec, settingsDeps, vaultDeps); menu != nil {
		versions = menu
	}
	commands := newPluginCommands(settingswiring.GetWhenConfig(settingsDeps, exec.Runtime.Listing), vaultDeps, exec, versions)
	handler := command.NewHandler(&w.Session.Runtime, commands.Listing, commands.RunCommand, commands.ListItems, settingsDeps.HandleError)
	w.Installation.Mount(editor.NewRoute(command.NewRoute(w.Page.Gate.CountQuestions(), handler)))
	w.Installation.Mount(editor.NewRoute(command.NewContributionRoute(w.Page.Gate.CountQuestions(), handler)))
	w.Installation.Mount(editor.NewRoute(command.NewVersionRoute(w.Page.Gate.CountQuestions(), handler)))
}

func mountPlugin(w *windowwiring.Routes, install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) {
	watch := pluginprocess.NewWatchProcesses(exec.Processes, exec.Health, exec.Runtime.Resolver, getConnectionResolve(install, exec, settingsDeps, vaultDeps), vaultDeps.Clock)
	handler := windowplugin.NewHandler(watch, settings.NewRetryPlugin(exec.Runtime.RetryPlugin))
	w.Installation.Mount(editor.NewRoute(windowplugin.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func openRecordLog(indexPath string, entries logsusecase.EntryAppender, getLevel func() domainlogs.Level, timer vaultwiring.Clock) *logsusecase.Record {
	return logsusecase.NewRecord(entries, logfiles.NewBesideIndex(indexPath), getLevel, timer)
}

func openOptionalRecordLog(indexPath string, res *Resources) func(domainlogs.Entry) {
	if res == nil {
		return nil
	}
	return logfiles.NewSink(getLogEntries(res), logfiles.NewBesideIndex(indexPath), res.settingFiles.GetLogLevel, GetClock(res), res.ErrorHandler)
}

// RecordStart writes the entry that names the build into the log beside the index.
func (c Config) RecordStart(res *Resources, build domainlogs.Build) {
	if record := openOptionalRecordLog(c.IndexPath, res); record != nil {
		record(domainlogs.CreateStartEntry(build))
	}
}

// CrashReport writes the crash an earlier run left behind into the log beside the index, and HandleError takes
// what stops it.
type CrashReport struct {
	Report      *logsusecase.ReportCrash
	HandleError window.ErrorHandler
}

// OpenCrashReport returns the report of the crash of an earlier run, which an application runs before it opens
// a window.
func (c Config) OpenCrashReport(res *Resources) CrashReport {
	record := openRecordLog(c.IndexPath, getLogEntries(res), res.settingFiles.GetLogLevel, GetClock(res))
	return CrashReport{
		Report:      logsusecase.NewReportCrash(crashfile.NewBesideIndex(c.IndexPath), record),
		HandleError: getErrorHandler(c.IndexPath, res),
	}
}

func lendLogs(install pluginInstall, entries *logfiles.Entries, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) *logsusecase.Record {
	record := openRecordLog(vaultDeps.IndexPath, entries, settingsDeps.SettingsFiles.GetLogLevel, vaultDeps.Clock)
	install.Endpoints.lender.Update(func(l *hostendpoint.Lent) { l.Logs = record })
	return record
}

func mountLogs(w *windowwiring.Routes, entries *logfiles.Entries, install pluginInstall, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) {
	record := lendLogs(install, entries, settingsDeps, vaultDeps)
	w.Page.Gate.SetCallTrace(vaultDeps.Clock, vaultDeps.RecordLog)
	watch := logsusecase.NewWatch(entries, logfiles.NewBesideIndex(vaultDeps.IndexPath), vaultDeps.Clock)
	handler := windowlogs.NewHandler(watch, record, settingsDeps.SettingsFiles.GetLogLevel, settingswiring.WriteLogLevel(settingsDeps))
	w.Installation.Mount(editor.NewRoute(windowlogs.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func getTriggerSource(
	install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts, frontmatter *indexnote.FrontmatterChanges,
) windowsession.TriggerSource {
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

func mountConnectionCall(w *windowwiring.Routes, install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) {
	calls := connectionwiring.GetForwardedCalls(settingsDeps.ConnectionTypes, GetPluginEndpoint(install.Endpoints))
	handler := connectioncall.NewService(calls, connectionwiring.OpenRowLists(getConnectionPlugins(install, exec), settingsDeps, vaultDeps), searchcancel.NewSearches(vaultDeps.Clock))
	w.Installation.Mount(editor.NewRoute(connectioncall.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func getConnectionResolve(install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) connectionport.ResolveConnection {
	deps, ok := connectionwiring.OpenConnectionDeps(getConnectionPlugins(install, exec), settingsDeps, vaultDeps)
	if !ok {
		return nil
	}
	return connection.NewResolve(deps).Execute
}

func getFeedStart(exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts, db *vaultwiring.Index) func(ctx context.Context, v domain.Vault) func() {
	events := windowsession.FeedEvents{
		WatchWrites:    db.Feed().Changes().Watch,
		WatchPlugins:   settingsDeps.PluginChanges.Subscribe,
		ReadHead:       db.Feed().Files().GetHead,
		ListFiles:      db.Feed().Files().ListChangedFiles,
		GetContentType: exec.Watch.GetContentType,
		Emit: func(v domain.Vault, types []domain.FileType) {
			exec.Runtime.EmitFilesChanged(string(v.ID), types)
		},
		Quiet:       windowsession.FeedQuietPeriod,
		CreateTimer: vaultDeps.Clock.StartTimer,
	}
	return events.Start
}

func mountIdentity(w *windowwiring.Routes, install pluginInstall, exec *PluginExecution, vaultDeps vaultwiring.Parts, res *Resources, dialog editor.PathDialog) {
	handler := windowidentity.NewService(openWindowIdentityUseCases(install, exec, vaultDeps, res, dialog))
	w.Installation.Mount(editor.NewRoute(windowidentity.NewRoute(handler, w.Page.Gate.CountQuestions())))
}

func mountKeyFile(w *windowwiring.Routes, res *Resources) {
	if res != nil && res.KeyFile != nil {
		file := res.KeyFile
		handler := windowkeyfile.NewHandler(windowkeyfile.UseCases{
			GetState: keyfileusecase.NewGetState(file),
			Choose:   keyfileusecase.NewChoose(file, settingsadapter.WriteKeyFileMode),
			Unlock:   keyfileusecase.NewUnlock(file),
		})
		w.Installation.Mount(editor.NewRoute(windowkeyfile.NewRoute(handler, w.Page.Gate.CountQuestions())))
	}
}
