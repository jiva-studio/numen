package container

import (
	"context"
	"errors"
	"io"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostevents"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/indexsweep"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	windowconnection "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	windowhealth "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/health"
	windowkeptfiles "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/keptfiles"
	windowlicense "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/license"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/theme"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/connectionwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/searchwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/windowwiring"
	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/filebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/servicebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/vaultbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginhealth"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// OpenWindow opens the registry and the cache, builds the services of the editor window over
// them, and opens the vault of the request.
func (c Config) OpenWindow(exec *PluginExecution, prefs *PluginPreferences, endpoints *PluginEndpoints, res *Resources, ctx context.Context, opening WindowRequest) (*editor.Installation, error) {
	db, err := c.openIndex(res, ctx)
	if err != nil {
		return nil, err
	}
	ports, err := vaultwiring.OpenRegistry(c.RegistryPath)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}
	return c.openWindow(exec, prefs, endpoints, res, ctx, newWindowStartup(opening, ports, db, windowwiring.GetFlashcardsProfile()))
}

func (c Config) openWindow(
	exec *PluginExecution, prefs *PluginPreferences, endpoints *PluginEndpoints, res *Resources, ctx context.Context, startup windowwiring.Startup,
) (*editor.Installation, error) {
	exec = getPluginExecution(exec)
	db := startup.DB
	install := newPluginInstall(c, prefs, endpoints, res)
	versions := getWindowVersions(c, exec, res, startup)
	settingsDeps, searchDeps, vaultDeps := buildVaultSearch(c, exec, prefs, res, versions)
	startup.HandleError, startup.Profile.HasNoTrash = settingsDeps.HandleError, c.HasNoTrash
	historyLimits := settingswiring.NewHistoryLimits(settingsDeps, c.HistorySize)
	searchDeps.PluginReader = getPluginReader(install.Endpoints)
	searchDeps.DeleteLostTexts = vaultwiring.NewDeleteLostTexts(vaultDeps, db, getRunningExecution(exec, c.SafeMode).Runtime.Listing)
	searchDeps, vaultDeps = recordHistory(searchDeps, vaultDeps, db, historyLimits)
	trims := newHistoryTrims(c, res, vaultDeps, db, historyLimits)
	startup.Closers = append(startup.Closers, trims.Stop)
	data := openWindowData(c, exec, res, &startup, vaultDeps, historyLimits)
	licenses, closeLicenses := openLicenseUseCases(install, settingsDeps, vaultDeps)
	if closeLicenses != nil {
		startup.Closers = append(startup.Closers, closeLicenses)
	}
	plugins := openWindowPlugins(install, exec, settingsDeps, vaultDeps, db, newSourceBinding(exec, c.SafeMode, install.Endpoints, res, settingsDeps.HandleError))
	themes := c.openThemes(settingsDeps, plugins.Tasks)
	pluginServices := servicebridge.Open(exec.Runtime.Starter, exec.Runtime.Resolver, exec.Runtime.Listing)
	folders := editor.NewPluginDirs(
		func(id string) (string, bool) { return getPluginDir(exec.Runtime.Resolver, id) },
		func(id string) (string, bool) { return getInstalledPluginDir(exec.Runtime.Listing, id) },
	)
	opened, launch := windowwiring.Build(startup, ctx, plugins, searchDeps, vaultDeps, editor.WithThemes(themes), editor.WithPlugins(pluginServices, folders))
	path, served := theme.NewRoute(themes, opened.Page.Gate.CountQuestions())
	opened.Installation.Mount(editor.NewRoute(path, served))
	search := vaultwiring.NewTextSearch(searchDeps, c.machine.ResolvedCompute.Workers)
	session := windowwiring.Search{Index: db, Source: launch.Source, Kinds: plugins.Kinds.List}
	status := editor.SearchTasks{Tasks: opened.Page.Window}
	reports := queryReports{reportSettingsError: status.ReportSettingsError, reportFloorError: status.ReportFloorError}
	ports := openQueryPorts(install, exec, settingsDeps, vaultDeps)
	query := newFindSearchResults(ports, settingsDeps, search, db, launch.Source, reports)
	runs := searchwiring.NewSearchRuns(searchwiring.SearchRunParts{
		Tasks: plugins.Tasks, Generations: launch.Generations, Find: query, GetPluginName: getPluginNames(exec.Runtime.Resolver),
		Manifests: exec.Runtime.Manifests, Clock: vaultDeps.Clock, Rows: ports.rows,
	})
	windowwiring.MountSearch(opened, session, search, install.Endpoints.lender, vaultDeps.Clock, runs)
	windowwiring.MountVectorRecipes(opened, db, data.vectors.DeleteRecipe)
	mountPluginData(opened, install, exec, vaultDeps, startup.DB, data.vectors.VaultData)
	mountServices(opened, install, exec, settingsDeps, vaultDeps, startup)
	licenseHandler := windowlicense.NewService(licenses)
	opened.Installation.Mount(editor.NewRoute(windowlicense.NewRoute(licenseHandler, opened.Page.Gate.CountQuestions())))
	mountIdentity(opened, install, vaultDeps, res, editor.GetFrameDialog(startup.Frame))
	mountKeyFile(opened, res)
	mountLogs(opened, getLogEntries(res), install, settingsDeps, vaultDeps)
	*data.built = windowkeptfiles.Window{Source: launch.Source.SearchSource, WriteWake: opened.Plugins.WriteWake}
	data.files.ReadArrived(ctx)
	opened.Start(ctx, startup.Vault, launch.Server, launch.Start, startup.Out)
	trims.Start(ctx)
	data.files.Start(ctx)
	installation, err := connectWindow(ctx, install, exec, vaultDeps, opened, startup)
	indexsweep.RemoveAbsentSources(ctx, createSourceRemoval(install.Endpoints.lender), exec.Runtime.Listing, install.SafeMode, settingsDeps.HandleError)
	return installation, err
}

func getWindowVersions(c Config, exec *PluginExecution, res *Resources, startup windowwiring.Startup) *vaultwiring.TextVersions {
	if !startup.Profile.HasTextVersions {
		return nil
	}
	running := getRunningExecution(exec, c.SafeMode)
	return vaultwiring.NewTextVersions(vaultwiring.TextVersionDeps{
		Options: vaultconfig.Options{ServiceDir: c.ServiceDir}, Clock: GetClock(res), AbsentFiles: res.absentFiles, Report: getDataWake(running),
	}, running.Runtime.Listing, startup.DB)
}

func newWindowStartup(opening WindowRequest, ports registry.Ports, db *vaultwiring.Index, profile windowwiring.Profile) windowwiring.Startup {
	return windowwiring.Startup{Profile: profile, Vault: opening.Vault, Out: opening.Out, Frame: opening.Frame, Ports: ports, DB: db}
}

// WindowRequest names the vault to show, the output and the optional editor frame. The vault is the one
// OpenVaultToShow picks; with none, the window shows no vault.
type WindowRequest struct {
	Vault domain.Vault
	Out   io.Writer
	Frame editor.Frame
}

func openWindowPlugins(
	install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts, db *vaultwiring.Index, openSource vaultwiring.SourceOpener,
) windowwiring.Plugins {
	tasks := run.NewTasks()
	exec.Runtime.SetOnFailureCleared(hostevents.NewClearedFailureSignal(settingsDeps.PluginChanges).SignalCleared)
	reportDependencies(exec.Watch.dependencyReporter, tasks, vaultDeps.RecordLog)
	openPluginWork(install, exec, tasks)
	connectionwiring.SetModelCalls(getConnectionPlugins(install, exec), settingsDeps, vaultDeps, run.NewConnectionNoticeTasks(tasks).Execute)
	return windowwiring.Plugins{
		OpenSource: openSource,
		Tasks:      tasks, Events: exec.Runtime.pluginEventEmitter, Vault: exec.Runtime.pluginBinding,
		Triggers:  getTriggerSource(install, exec, settingsDeps, vaultDeps, db.Notes().FrontmatterChanges()),
		StartFeed: getFeedStart(exec, settingsDeps, vaultDeps, db), Kinds: newTabKinds(exec, settingsDeps, vaultDeps, db),
		Files:           filebridge.NewProvider(exec.Runtime.Starter, exec.Runtime.Resolver),
		RemoteVaults:    vaultbridge.NewProvider(exec.Runtime.Starter, exec.Runtime.Resolver),
		NewVaultsFolder: settingsadapter.NewNewVaultsFolderReader(func() (settingsadapter.File, error) { return settingswiring.CreateSettings(settingsDeps) }, settingsDeps.HandleError),
		ReaderTypes:     exec.Runtime.Manifests,
		GetPluginName:   getPluginNames(exec.Runtime.Resolver),
	}
}

func newTabKinds(exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts, db *vaultwiring.Index) windowwiring.TabKinds {
	files := file.NewGetFileKinds(vaultDeps.Readers, db.Notes().Queries())
	choice := plugin.NewTabKindChoice()
	config := settingswiring.GetWhenConfig(settingsDeps, exec.Runtime.Listing)
	return windowwiring.TabKinds{
		FileKinds: file.NewListFileKinds(files, choice, exec.Runtime.Manifests, exec.Watch.ContentTypeTable, config),
		List:      file.NewListTabKinds(db.Notes().Queries(), choice, exec.Runtime.Manifests, exec.Watch.ContentTypeTable, config),
	}
}

func mountPluginData(
	w *windowwiring.Routes, install pluginInstall, exec *PluginExecution, vaultDeps vaultwiring.Parts, db *vaultwiring.Index,
	vectors textversion.DataRemoval,
) {
	history := vaultwiring.NewHistoryData(vaultDeps, db, getDataWake(exec))
	coreData := map[string]textversion.DataRemoval{historydomain.DataID: history, vector.DataID: vectors}
	if vaultDeps.TextVersions != nil {
		coreData[text.DataID] = vaultwiring.NewTextData(vaultDeps.TextVersions)
	}
	getSources := func() textversion.SourceRemoval {
		sources := GetPluginSources(install.Endpoints)
		if sources == nil {
			return nil
		}
		return sources
	}
	windowwiring.MountPluginData(w, vaultDeps, db, windowwiring.PluginDataRemovals{
		Cleanup: servicebridge.NewStoreCleanup(exec.Runtime.Starter, exec.Runtime.Listing), GetSources: getSources, CoreData: coreData,
		Plugins: exec.Runtime.Listing, Stopper: exec.Watch,
	})
}

func mountServices(
	w *windowwiring.Routes, install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts,
	startup windowwiring.Startup,
) {
	windowwiring.MountSettings(w, settingsDeps, editor.GetFrameDialog(startup.Frame))
	windowwiring.MountMedia(w, vaultDeps)
	mountCommand(w, install, exec, settingsDeps, vaultDeps)
	connectionHandler := windowconnection.NewService(connectionwiring.OpenConnectionUseCases(getConnectionPlugins(install, exec), settingsDeps, vaultDeps))
	w.Installation.Mount(editor.NewRoute(windowconnection.NewRoute(connectionHandler, w.Page.Gate.CountQuestions())))
	mountConnectionCall(w, install, exec, settingsDeps, vaultDeps)
	windowwiring.MountText(w, vaultDeps)
	mountPlugin(w, install, exec, settingsDeps, vaultDeps)
	healthHandler := windowhealth.NewHandler(
		exec.Health, pluginhealth.NewReport(exec.Health, exec.Runtime.Resolver), pluginhealth.NewClear(exec.Health),
	)
	w.Installation.Mount(editor.NewRoute(windowhealth.NewRoute(healthHandler, w.Page.Gate.CountQuestions())))
	mountCatalog(w, install, exec, settingsDeps)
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

// OpenVaultToShow opens the registry and returns the use case that picks the vault a window opens on: the one
// named, else the one shown last, else the first on the list. An application runs it before it opens the window.
func (c Config) OpenVaultToShow() (registry.GetVaultToShow, error) {
	ports, err := vaultwiring.OpenRegistry(c.RegistryPath)
	if err != nil {
		return registry.GetVaultToShow{}, err
	}
	return registry.NewGetVaultToShow(ports.Lookup, ports.Vaults, ports.Last), nil
}
