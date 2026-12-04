package catalog

import (
	"context"
	"encoding/hex"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog/cataloglog"
)

// RenameRemoteVault gives the synced vault the name of its local vault.
type RenameRemoteVault struct {
	log    *cataloglog.Log
	crypto ports.Crypto
	host   ports.Host
	state  ports.Links
	forget ports.Forgetter
}

// NewRenameRemoteVault returns the use case over the dependencies.
func NewRenameRemoteVault(deps Deps) *RenameRemoteVault {
	return &RenameRemoteVault{log: cataloglog.NewLog(deps.Log), crypto: deps.Log.Crypto, host: deps.Host, state: deps.State, forget: deps.Forget}
}

// Execute appends an entry with the name of the local vault when it differs from the one the link holds, and
// reports whether it did. It forgets the link of a vault whose cloud copy another device deleted, and returns
// ErrNotConnected for it.
func (u *RenameRemoteVault) Execute(ctx context.Context, id domain.VaultID) (bool, error) {
	link, err := u.state.ReadLink(ctx, id)
	if err != nil {
		return false, err
	}
	if err := u.dropRemoved(ctx, id, link); err != nil {
		return false, err
	}
	vaults, err := u.host.GetVaults(ctx)
	if err != nil {
		return false, err
	}
	for _, vault := range vaults {
		if vault.ID == id && vault.Name != link.CatalogName {
			return true, u.rename(ctx, vault, link)
		}
	}
	return false, nil
}

func (u *RenameRemoteVault) rename(ctx context.Context, vault domain.Vault, link vaultlink.Link) error {
	remoteID, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return fmt.Errorf("read the remote id of the link: %w", err)
	}
	opened, err := vaultlink.OpenKeys(ctx, u.crypto, link)
	if err != nil {
		return err
	}
	keys, err := u.readKeys(ctx, remoteID)
	if err != nil {
		return err
	}
	body := vaultlink.CatalogBody{LocalID: string(vault.ID), Name: vault.Name, Key: opened[0].Key, Keys: keys, Removed: false}
	if err := u.log.AppendEntry(ctx, cataloglog.EntryInput{VaultID: remoteID, IsCreating: false, Body: body}); err != nil {
		return err
	}
	return u.state.UpdateLink(ctx, vault.ID, func(fresh *vaultlink.Link) error {
		fresh.CatalogName = vault.Name
		return nil
	})
}

func (u *RenameRemoteVault) readKeys(ctx context.Context, remoteID []byte) ([]vaultlink.VaultKey, error) {
	entries, err := u.log.Read(ctx)
	if err != nil {
		return nil, err
	}
	if last := cataloglog.GetLastEntry(entries, remoteID); last != nil {
		body, err := u.log.OpenBody(ctx, last)
		return body.Keys, err
	}
	return nil, nil
}

func (u *RenameRemoteVault) dropRemoved(ctx context.Context, id domain.VaultID, link vaultlink.Link) error {
	remoteID, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return fmt.Errorf("read the remote id of the link: %w", err)
	}
	entries, err := u.log.Read(ctx)
	if err != nil {
		return err
	}
	last := cataloglog.GetLastEntry(entries, remoteID)
	if last == nil {
		return nil
	}
	body, err := u.log.OpenBody(ctx, last)
	if err != nil || !body.Removed {
		return err
	}
	if err := u.forget.ForgetVault(ctx, id); err != nil {
		return err
	}
	return vaultlink.ErrNotConnected
}
