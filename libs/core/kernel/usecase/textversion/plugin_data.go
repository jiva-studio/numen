package textversion

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
)

// PluginData is the folders plugins keep in a vault's store, `.numen/<plugin id>/`,
// and the text versions they made.
type PluginData struct {
	versions   versionDeleter
	stores     pluginport.PluginStores
	cleanup    StoreCleanup
	getSources func() SourceRemoval
	coreData   map[string]DataRemoval
	fileLists  FileListRemoval
	stopper    PluginStopper
}

// DataRemoval deletes one kind of data the application keeps of a vault.
type DataRemoval interface {
	RemoveData(ctx context.Context, v domain.Vault) error
}

// FileListRemoval removes the files a plugin lists of a vault and this device does not hold.
type FileListRemoval interface {
	IsListing(ctx context.Context, v domain.Vault, pluginID string) (bool, error)
	Remove(ctx context.Context, v domain.Vault, pluginID string) ([]string, error)
	Report(ctx context.Context, v domain.Vault, paths []string) error
}

// PluginStopper stops a plugin, calls run and lets the plugin start only after run has returned.
type PluginStopper interface {
	RunStopped(ctx context.Context, pluginID string, run func() error) error
}

// WithFileLists includes the files the plugin lists of the vault in Delete data. A plugin that lists files stays
// stopped until its folder and the list are gone: it would put a record of these files back.
func (u *PluginData) WithFileLists(lists FileListRemoval, stopper PluginStopper) *PluginData {
	out := *u
	out.fileLists, out.stopper = lists, stopper
	return &out
}

// WithCoreData includes the data of the application in Delete data, by the id it is declared under.
func (u *PluginData) WithCoreData(removals map[string]DataRemoval) *PluginData {
	out := *u
	out.coreData = removals
	return &out
}

// SourceRemoval removes one plugin's indexed sources from a vault.
type SourceRemoval interface {
	RemoveOwner(ctx context.Context, v domain.Vault, owner string) error
}

// StoreCleanup coordinates a protected folder with its owner and dependent plugins.
type StoreCleanup interface {
	IsOwner(pluginID string) bool
	Delete(ctx context.Context, vaultID domain.VaultID, pluginID string, removeSources func() error) error
}

func (u *PluginData) WithCleanup(cleanup StoreCleanup) *PluginData {
	out := *u
	out.cleanup = cleanup
	return &out
}

// versionDeleter deletes the versions a plugin made.
type versionDeleter interface {
	DeletePluginVersions(ctx context.Context, v domain.Vault, pluginID string) error
}

// NewPluginData is the plugin folders opened through stores, with the text
// versions recorded in versions.
func NewPluginData(versions *Versions, stores pluginport.PluginStores) *PluginData {
	return &PluginData{versions: versions, stores: stores, cleanup: nil, getSources: nil, coreData: nil, fileLists: nil, stopper: nil}
}

// WithSourceRemoval includes the plugin's indexed sources in Delete data.
func (u *PluginData) WithSourceRemoval(get func() SourceRemoval) *PluginData {
	out := *u
	out.getSources = get
	return &out
}

// GetPluginData is the size of the plugin's folder in the vault.
func (u *PluginData) GetPluginData(ctx context.Context, v domain.Vault, pluginID string) (plugin.DataSize, error) {
	store, err := u.stores.Open(v, pluginID)
	if err != nil {
		return plugin.DataSize{}, err
	}
	files, err := store.List(ctx)
	if err != nil {
		return plugin.DataSize{}, fmt.Errorf("list the folder of %s: %w", pluginID, err)
	}
	size := plugin.DataSize{FileCount: len(files)}
	for _, one := range files {
		size.ByteCount += one.Size
	}
	return size, nil
}

// DeletePluginData deletes the data of the application under the id, or the plugin's folder in the vault, the files
// it lists of the vault and its text versions. The files whose versions changed are reported to the
// listener, which reindexes them.
func (u *PluginData) DeletePluginData(ctx context.Context, v domain.Vault, pluginID string) error {
	return u.DeleteConfirmed(ctx, v, pluginID, false)
}

// DeleteConfirmed requires a vault-bound confirmation for protected stores.
func (u *PluginData) DeleteConfirmed(ctx context.Context, v domain.Vault, pluginID string, isConfirmed bool) error {
	if removal, isCore := u.coreData[pluginID]; isCore {
		return removal.RemoveData(ctx, v)
	}
	if u.cleanup != nil && u.cleanup.IsOwner(pluginID) {
		if !isConfirmed {
			return plugin.ErrStoreCleanup
		}
		remove := func() error {
			return u.removeSources(ctx, v, pluginID)
		}
		if err := u.cleanup.Delete(ctx, v.ID, pluginID, remove); err != nil {
			return err
		}
		return u.versions.DeletePluginVersions(ctx, v, pluginID)
	}
	if err := u.deleteFolder(ctx, v, pluginID); err != nil {
		return err
	}
	if err := u.removeSources(ctx, v, pluginID); err != nil {
		return err
	}
	return u.versions.DeletePluginVersions(ctx, v, pluginID)
}

func (u *PluginData) deleteFolder(ctx context.Context, v domain.Vault, pluginID string) error {
	isListing, err := u.isListingFiles(ctx, v, pluginID)
	if err != nil {
		return err
	}
	remove := func() error {
		if err := u.stores.DeleteFolder(ctx, v, pluginID); err != nil {
			return fmt.Errorf("delete the folder of %s: %w", pluginID, err)
		}
		return nil
	}
	if !isListing {
		return remove()
	}
	var paths []string
	err = u.stopper.RunStopped(ctx, pluginID, func() error {
		if err := remove(); err != nil {
			return err
		}
		// The list goes after the records in the folder: a plugin takes a file it has a record of, and that is
		// neither in the vault nor listed, for a deleted one.
		var err error
		paths, err = u.fileLists.Remove(ctx, v, pluginID)
		return err
	})
	if err != nil {
		return err
	}
	return u.fileLists.Report(ctx, v, paths)
}

func (u *PluginData) isListingFiles(ctx context.Context, v domain.Vault, pluginID string) (bool, error) {
	if u.fileLists == nil {
		return false, nil
	}
	return u.fileLists.IsListing(ctx, v, pluginID)
}

func (u *PluginData) removeSources(ctx context.Context, v domain.Vault, pluginID string) error {
	if u.getSources == nil {
		return nil
	}
	sources := u.getSources()
	if sources == nil {
		return nil
	}
	if err := sources.RemoveOwner(ctx, v, pluginID); err != nil {
		return fmt.Errorf("delete sources of %s: %w", pluginID, err)
	}
	return nil
}
