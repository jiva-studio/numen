package container

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginmanifest"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	pluginvault "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostvault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note/query"

	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/derivedfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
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
	WriteWake    indexing.WriteWake
	ReportListed func(domain.VaultID, []string)
	IndexState   func(ctx context.Context, v domain.Vault) (plugindomain.IndexState, error)
	WatchMoves   func(ctx context.Context) (<-chan struct{}, error)
	Notes        *hostvault.NoteChanges
}

func getNoteChanges(notes noteUseCases, report note.WriteReporter) hostvault.NoteChanges {
	return hostvault.NoteChanges{
		Rename: note.NewReportedRename(notes.Place.Rename, report), Move: note.NewReportedMove(notes.Place.Move, report),
		Remove: note.NewReportedRemoveNote(notes.Place.RemoveNote, report), Links: notes.Edit.Linking,
		AddLinks: note.NewAddLinks(notes.Edit.Linking),
	}
}

func installPluginVault(install pluginInstall, vaultDeps vaultParts,
	registry vaultregistry.Ports, db *vaultIndex, current func() (domain.Vault, bool), hooks pluginVaultHooks,
) error {
	opened, err := openPluginVault(install, vaultDeps, registry, db, current, completeHooks(vaultDeps, db, hooks))
	if err != nil {
		return err
	}
	install.Endpoints.Lender.Update(func(l *hostendpoint.Lent) { l.Vault = opened })
	return nil
}

func openPluginVault(install pluginInstall, vaultDeps vaultParts,
	registry vaultregistry.Ports, db *vaultIndex, current func() (domain.Vault, bool), hooks pluginVaultHooks,
) (*pluginvault.Access, error) {
	cache, err := appstate.OpenPluginCachesIn(install.PluginCachePath)
	if err != nil {
		return nil, err
	}
	refresh := createRefresh(vaultDeps, db, db.Notes())
	index := func(ctx context.Context, v domain.Vault, paths []string) error {
		_, err := refresh.Execute(ctx, v, paths)
		return err
	}
	useCases := createNoteUseCases(vaultDeps, db, index, noteViews{})
	stores := derivedfile.PluginStores{Options: vaultconfig.Options{ServiceDir: install.ServiceDir}}
	storeReaders := func(v domain.Vault, pluginID string) (pluginvault.StoreReader, error) {
		return stores.Open(v, pluginID)
	}
	storeWriters := func(v domain.Vault, pluginID string) (pluginvault.StoreWriter, error) {
		return stores.OpenWriter(v, pluginID)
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
		},
		hostvault.Writer{
			Write:        file.NewWriteFile(vaultDeps.Writers, index),
			Create:       file.NewCreateFile(vaultDeps.Writers, index),
			Index:        scan,
			Locks:        hold.NewLocks(vaultDeps.Writers, hold.LockHold),
			Move:         note.NewMoveChecked(note.NewMoveFile(useCases.Place.Move, db.Sources(), nil, nil).WithAbsent(vaultDeps.AbsentFiles), vaultDeps.Readers),
			Remove:       note.NewRemoveChecked(note.NewRemoveFile(&useCases.Place.Remove, nil), vaultDeps.Readers),
			Place:        file.NewPlaceStaged(stat, scan, vaultDeps.Writers),
			StoreReaders: storeReaders, StoreWriters: storeWriters,
			Absent: hostvault.NewAbsent(file.NewAbsent(vaultDeps.Readers, vaultDeps.AbsentFiles, vaultDeps.Writers, index, hooks.ReportListed, openStoreFiles(storeReaders))),
		},
		getPluginLookups(db),
		newArranger(useCases, db, hooks.Notes, current, hooks.WriteWake),
		hostvault.Stores{
			StoreReaders: storeReaders,
			StoreWriters: storeWriters,
			Cache:        cache,
		},
	), nil
}

func newArranger(
	useCases noteUseCases, db *vaultIndex, window *hostvault.NoteChanges, current func() (domain.Vault, bool), wake indexing.WriteWake,
) hostvault.Arranger {
	arranger := hostvault.Arranger{
		Notes:       getNoteChanges(useCases, wake.ReportWrites),
		Frontmatter: useCases.Properties.Frontmatter,
		RunChecks:   getProblemChecks(getProblems(db.NoteProblems())),
		Problems:    vault.NewListParseProblems(db.NoteProblems()),
	}
	if window != nil {
		arranger.Window, arranger.GetWindowVault = *window, current
	}
	return arranger
}

func completeHooks(v vaultParts, db *vaultIndex, hooks pluginVaultHooks) pluginVaultHooks {
	if hooks.IndexState == nil {
		hooks.IndexState = query.NewGetIndexState(db.NoteQueries()).Execute
	}
	if hooks.WatchMoves == nil {
		hooks.WatchMoves = func(ctx context.Context) (<-chan struct{}, error) { return watchMoves(ctx, v.IndexPath, v.Watcher) }
	}
	return hooks
}

func openVersionItems(install pluginInstall, exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts) *textversion.VersionItems {
	if vaultDeps.TextVersions == nil {
		return nil
	}
	running := getRunningExecution(exec, install.SafeMode)
	run := newPluginCommands(getWhenConfig(settingsDeps, exec.Runtime.Listing), vaultDeps, running, nil).Run
	return textversion.NewVersionItems(vaultDeps.TextVersions.Texts, vaultDeps.TextVersions.Versions, run, running.Watch.ContentTypeTable)
}

func openTriggers(install pluginInstall, exec *PluginExecution, settingsDeps settingsParts, vaultDeps vaultParts) *windowsession.Triggers {
	if vaultDeps.TextVersions == nil {
		return nil
	}
	running := getRunningExecution(exec, install.SafeMode)
	config := getWhenConfig(settingsDeps, exec.Runtime.Listing)
	return windowsession.NewTriggers(windowsession.TriggersDeps{
		Plugins: running.Runtime.Manifests, Run: newPluginCommands(config, vaultDeps, running, nil).Run, Readers: vaultDeps.Readers,
		Types: running.Watch.ContentTypeTable, Versions: vaultDeps.TextVersions.Texts, Config: config,
	})
}

func getWhenConfig(settingsDeps settingsParts, plugins pluginmanifest.PluginLister) pluginport.WhenConfig {
	return settingsadapter.WhenConfig{
		ListAppSettings: func() []plugindomain.Setting { return listAppSettings(settingsDeps) },
		ListPlugins:     plugins.GetPluginInfos,
	}
}

func getProblemChecks(u *vault.GetProblems) func(ctx context.Context, v domain.Vault, named ...domain.Check) ([]domain.Check, []domain.VaultProblem, error) {
	return func(ctx context.Context, v domain.Vault, named ...domain.Check) ([]domain.Check, []domain.VaultProblem, error) {
		report, err := u.Execute(ctx, v, named...)
		return report.Ran, report.Found, err
	}
}

func getPluginDir(resolver pluginResolver, id string) (string, bool) {
	p, ok := resolver.GetPlugin(id)
	return p.Dir, ok
}

func openStoreFiles(readers func(v domain.Vault, pluginID string) (pluginvault.StoreReader, error)) file.StoreOpeners {
	return func(v domain.Vault, pluginID string) (file.StoreOpener, error) {
		store, err := readers(v, pluginID)
		if err != nil {
			return nil, err
		}
		return store, nil
	}
}
