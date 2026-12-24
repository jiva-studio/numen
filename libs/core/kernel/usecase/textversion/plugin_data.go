package textversion

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
)

// PluginData is the folders plugins keep in a vault's store, `.numen/<plugin id>/`,
// and the records of the text versions whose files they hold.
type PluginData struct {
	versions   versionDeleter
	stores     pluginport.PluginStores
	cleanup    StoreCleanup
	getSources func() SourceRemoval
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
	u.cleanup = cleanup
	return u
}

// versionDeleter deletes the records of the versions a plugin made.
type versionDeleter interface {
	DeletePluginVersions(ctx context.Context, v domain.Vault, pluginID string) error
}

// NewPluginData is the plugin folders opened through stores, with the text
// versions recorded in versions.
func NewPluginData(versions *Versions, stores pluginport.PluginStores) *PluginData {
	return &PluginData{versions: versions, stores: stores, cleanup: nil, getSources: nil}
}

// WithSourceRemoval includes the plugin's indexed sources in Delete data.
func (u *PluginData) WithSourceRemoval(get func() SourceRemoval) *PluginData {
	return &PluginData{versions: u.versions, stores: u.stores, cleanup: u.cleanup, getSources: get}
}

// GetPluginData is the size of the plugin's folder in the vault.
func (u *PluginData) GetPluginData(ctx context.Context, v domain.Vault, pluginID string) (plugin.DataSize, error) {
	files, err := u.listFiles(ctx, v, pluginID)
	if err != nil {
		return plugin.DataSize{}, err
	}
	size := plugin.DataSize{FileCount: len(files)}
	for _, one := range files {
		size.ByteCount += one.Size
	}
	return size, nil
}

func (u *PluginData) listFiles(ctx context.Context, v domain.Vault, pluginID string) ([]plugin.StoreFile, error) {
	store, err := u.stores.Open(v, pluginID)
	if err != nil {
		return nil, err
	}
	files, err := store.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the folder of %s: %w", pluginID, err)
	}
	return files, nil
}

// DeletePluginData deletes the plugin's folder in the vault and the records of
// its text versions. The files whose versions changed are reported to the
// listener, which reindexes them.
func (u *PluginData) DeletePluginData(ctx context.Context, v domain.Vault, pluginID string) error {
	return u.DeleteConfirmed(ctx, v, pluginID, false)
}

// DeleteConfirmed requires a vault-bound confirmation for protected stores.
func (u *PluginData) DeleteConfirmed(ctx context.Context, v domain.Vault, pluginID string, isConfirmed bool) error {
	if u.cleanup != nil && u.cleanup.IsOwner(pluginID) {
		if !isConfirmed {
			return plugin.ErrPrivateStore
		}
		remove := func() error {
			return u.removeSources(ctx, v, pluginID)
		}
		if err := u.cleanup.Delete(ctx, v.ID, pluginID, remove); err != nil {
			return err
		}
		return u.versions.DeletePluginVersions(ctx, v, pluginID)
	}
	files, err := u.listFiles(ctx, v, pluginID)
	if err != nil {
		return err
	}
	for _, file := range files {
		if file.Name == plugin.PrivateStoreMarker {
			return plugin.ErrPrivateStore
		}
	}
	if err := u.stores.DeleteFolder(ctx, v, pluginID); err != nil {
		return fmt.Errorf("delete the folder of %s: %w", pluginID, err)
	}
	if err := u.removeSources(ctx, v, pluginID); err != nil {
		return err
	}
	return u.versions.DeletePluginVersions(ctx, v, pluginID)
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
