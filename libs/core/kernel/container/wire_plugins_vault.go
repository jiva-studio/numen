package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	pluginvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostvault"
	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultdata"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/datafiles"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/textversion"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/hold"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"

	vaultregistry "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault/registry"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// pluginVaultHooks is what a window adds to the vault it lets the plugins work.
type pluginVaultHooks struct {
	WriteWake      indexing.WriteWake
	ReportListed   func(ctx context.Context, v domain.Vault, paths []string)
	ReportComplete func(ctx context.Context, v domain.Vault)
	IndexState     func(ctx context.Context, v domain.Vault) (plugindomain.IndexState, error)
	WatchMoves     func(ctx context.Context) (<-chan struct{}, error)
	Notes          *hostvault.NoteChanges
	Moves          note.TellMove
	ListPlugins    func() []manifest.DiscoveredPlugin
	CoreData       manifest.VaultDataList
	WakePlugins    func(v domain.VaultID, name string)
	WakeCoreData   func(vaultID domain.VaultID, entryID string)
}

func installPluginVault(install pluginInstall, vaultDeps vaultwiring.Parts,
	registry vaultregistry.Ports, db *vaultwiring.Index, current func() (domain.Vault, bool), hooks pluginVaultHooks,
) error {
	opened, err := openPluginVault(install, vaultDeps, registry, db, current, completeHooks(vaultDeps, db, hooks))
	if err != nil {
		return err
	}
	sources := createPluginSources(install.Endpoints, db, vaultDeps, hooks.WriteWake)
	install.Endpoints.lender.Update(func(l *hostendpoint.Lent) {
		l.Vault = opened
		l.Collections.Sources = sources
	})
	return nil
}

func createPluginSources(endpoints *PluginEndpoints, db *vaultwiring.Index, deps vaultwiring.Parts, wake indexing.WriteWake) *pluginindex.PluginSources {
	reader := endpoints.lender.Get().Collections.Read
	if reader == nil {
		return nil
	}
	if current := GetPluginSources(endpoints); current != nil {
		return current
	}
	return pluginindex.NewPluginSources(db.Chunks().Sources(), reader,
		deps.Clock, func() chunking.CutNotes { return vaultwiring.CutNotes(deps.ChunkPolicy) }, wake)
}

// GetPluginSources is nil until the installation lends a vault to its plugins.
func GetPluginSources(endpoints *PluginEndpoints) *pluginindex.PluginSources {
	return endpoints.lender.Get().Collections.Sources
}

func getPluginReader(endpoints *PluginEndpoints) func() sourceport.PluginReader {
	return func() sourceport.PluginReader {
		sources := GetPluginSources(endpoints)
		if sources == nil {
			return nil
		}
		return sources
	}
}

func openPluginVault(install pluginInstall, vaultDeps vaultwiring.Parts,
	registry vaultregistry.Ports, db *vaultwiring.Index, current func() (domain.Vault, bool), hooks pluginVaultHooks,
) (*pluginvault.Access, error) {
	cache, err := appstate.OpenPluginCachesIn(install.PluginCachePath)
	if err != nil {
		return nil, err
	}
	index := hostvault.NewIndexRefresh(vaultwiring.CreateRefresh(vaultDeps, db, db.Notes().Repository())).UpdateIndex
	useCases := vaultwiring.CreateNoteUseCases(vaultDeps, db, index, vaultwiring.NoteViews{Moves: hooks.Moves})
	stores := derivedfile.PluginStores{Options: vaultconfig.Options{ServiceDir: install.ServiceDir}}
	paths, data := newDataPaths(install, hooks), derivedfile.DataFiles(stores)
	reportStored := datafiles.NewStoreReport(paths, hooks.WakePlugins)
	storeReaders := func(v domain.Vault, pluginID string) (pluginvault.StoreReader, error) {
		return stores.OpenWriter(v, pluginID)
	}
	storeWriters := func(v domain.Vault, pluginID string) (pluginvault.StoreWriter, error) {
		writer, err := stores.OpenWriter(v, pluginID)
		if err != nil {
			return nil, err
		}
		return hostvault.NewReportingStore(writer, func(name string) { reportStored(v.ID, pluginID+"/"+name) }), nil
	}
	stat := file.NewHashFile(vaultDeps.Readers, vaultDeps.Writers)
	scan := file.NewScanFiles(index)
	return hostvault.NewAccess(
		hostvault.Session{
			GetCurrent: current,
			ListVaults: registry.Vaults.List,
			Find:       vaultregistry.NewFindByID(registry.Lookup).Execute,
			IndexState: hooks.IndexState,
			WatchMoves: hooks.WatchMoves,
			WriteWake:  hooks.WriteWake,
		},
		hostvault.Files{
			Stat:        stat,
			Bytes:       file.NewReadBytes(vaultDeps.Readers, stat),
			ReadFile:    file.NewReadFile(vaultDeps.Readers, vaultDeps.Writers),
			RangeReader: file.Read{Readers: vaultDeps.Readers},
			Data: hostvault.DataFiles{
				Read: datafiles.NewRead(paths, data),
				Write: datafiles.NewWrite(paths, data, data, datafiles.NewReport(hooks.WakePlugins, hooks.WakeCoreData)).
					WithDrop(vaultwiring.NewHistoryDrop(db)).WithArrival(vaultwiring.NewTextArrival(vaultDeps.TextVersions)),
				List: datafiles.NewList(paths, data),
			},
		},
		hostvault.Writer{
			Write:        file.NewWriteFile(vaultDeps.Writers, index),
			Create:       file.NewCreateFile(vaultDeps.Writers, index),
			Related:      useCases.Connect.CreateInRelation,
			Index:        scan,
			Locks:        hold.NewLocks(vaultDeps.Writers, vaultDeps.Clock, vaultwiring.GetEntropy(), hold.LockHold),
			Move:         note.NewMoveChecked(note.NewMoveFile(useCases.Place.Move, db.Chunks().Sources(), nil).WithAbsent(vaultDeps.AbsentFiles), vaultDeps.Readers),
			Remove:       note.NewRemoveChecked(note.NewRemoveFile(&useCases.Place.Remove), vaultDeps.Readers),
			Place:        file.NewPlaceStaged(stat, scan, vaultDeps.Writers),
			StoreReaders: storeReaders, StoreWriters: storeWriters,
			Absent: hostvault.NewAbsent(file.NewAbsent(file.AbsentDeps{
				Readers: vaultDeps.Readers, Registry: vaultDeps.AbsentFiles, Lists: db.Vaults().AbsentFiles(), Times: db.Vaults().AbsentFiles(),
				Writers: vaultDeps.Writers, Index: index,
				ReportListed: hooks.ReportListed, ReportComplete: hooks.ReportComplete,
			}, storeReaders)),
		},
		vaultwiring.GetPluginLookups(db),
		newArranger(useCases, db, hooks.Notes, current, hooks.WriteWake),
		hostvault.Stores{
			StoreReaders: storeReaders,
			StoreWriters: storeWriters,
			Cache:        cache,
		},
	), nil
}

func newDataPaths(install pluginInstall, hooks pluginVaultHooks) datafiles.Paths {
	folder := vaultconfig.Options{ServiceDir: install.ServiceDir}.GetServiceDir()
	core := hooks.CoreData
	if core == nil {
		core = settingsadapter.GetVaultData(settingsadapter.NewAppDeclaration())
	}
	return datafiles.Paths{Folder: folder, ListEntries: func() []vaultdata.Entry {
		var plugins []manifest.DiscoveredPlugin
		if hooks.ListPlugins != nil {
			plugins = hooks.ListPlugins()
		}
		return vaultdata.ListEntries(core, plugins)
	}}
}

func newArranger(
	useCases vaultwiring.NoteUseCases, db *vaultwiring.Index, window *hostvault.NoteChanges, current func() (domain.Vault, bool), wake indexing.WriteWake,
) hostvault.Arranger {
	arranger := hostvault.Arranger{
		Notes:       vaultwiring.GetNoteChanges(useCases, wake.ReportWrites),
		Frontmatter: useCases.Properties.Frontmatter,
		Checks:      vaultwiring.GetProblems(db.Notes().Problems()),
		Problems:    vault.NewListParseProblems(db.Notes().Problems()),
	}
	if window != nil {
		arranger.Window, arranger.GetWindowVault = *window, current
	}
	return arranger
}

func completeHooks(v vaultwiring.Parts, db *vaultwiring.Index, hooks pluginVaultHooks) pluginVaultHooks {
	if hooks.IndexState == nil {
		hooks.IndexState = query.NewGetIndexState(db.Notes().Queries()).Execute
	}
	if hooks.WatchMoves == nil {
		hooks.WatchMoves = func(ctx context.Context) (<-chan struct{}, error) {
			return vaultwiring.WatchMoves(ctx, v.IndexPath, v.Watcher)
		}
	}
	return hooks
}

func openVersionItems(install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) *textversion.VersionItems {
	if vaultDeps.TextVersions == nil {
		return nil
	}
	running := getRunningExecution(exec, install.SafeMode)
	run := newPluginCommands(settingswiring.GetWhenConfig(settingsDeps, exec.Runtime.Listing), vaultDeps, running, nil).Run
	return textversion.NewVersionItems(vaultDeps.TextVersions.Texts, vaultDeps.TextVersions.Versions, run, running.Watch.ContentTypeTable)
}

func openTriggers(install pluginInstall, exec *PluginExecution, settingsDeps settingswiring.Parts, vaultDeps vaultwiring.Parts) *windowsession.Triggers {
	if vaultDeps.TextVersions == nil {
		return nil
	}
	running := getRunningExecution(exec, install.SafeMode)
	config := settingswiring.GetWhenConfig(settingsDeps, exec.Runtime.Listing)
	return windowsession.NewTriggers(windowsession.TriggersDeps{
		Plugins: running.Runtime.Manifests, Run: newPluginCommands(config, vaultDeps, running, nil).Run, Readers: vaultDeps.Readers,
		Types: running.Watch.ContentTypeTable, Versions: vaultDeps.TextVersions.Texts, Config: config,
	})
}

func getPluginDir(resolver pluginResolver, id string) (string, bool) {
	p, ok := resolver.GetPlugin(id)
	return p.Dir, ok
}

func getInstalledPluginDir(listing installedPlugins, id string) (string, bool) {
	for _, one := range listing.ListPlugins() {
		if one.Manifest.ID == id {
			return one.Dir, true
		}
	}
	return "", false
}

func getDataWake(exec *PluginExecution) func(domain.VaultID) {
	return func(v domain.VaultID) { exec.Runtime.EmitFilesChanged(string(v), nil) }
}

func getFileWake(exec *PluginExecution) func(v domain.VaultID, name string) {
	return func(v domain.VaultID, name string) {
		content := exec.Watch.ContentTypeTable.GetContentType(name)
		exec.Runtime.EmitFilesChanged(string(v), []domain.FileType{{Content: content}})
	}
}
