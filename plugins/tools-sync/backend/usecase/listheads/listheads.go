// Package listheads lists the heads of the live notes of a synced vault of the account, verified the way a pull verifies them.
package listheads

import (
	"context"
	"encoding/hex"
	"slices"

	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const keySize = 32

// ErrUnknownRemoteVault means the account has no synced vault of the id.
var ErrUnknownRemoteVault = vaultlink.ErrUnknownRemoteVault

// KeyLister reads the keys of a synced vault from the verified catalog.
type KeyLister interface {
	Execute(ctx context.Context, remoteID []byte) ([]vaultlink.VaultKey, error)
}

// HeadLister reads the verified heads of the live files of a synced vault.
type HeadLister interface {
	Execute(ctx context.Context, vault transfer.Vault) ([]domain.Head, error)
}

// Deps are what the use case needs.
type Deps struct {
	Keys  KeyLister
	Heads HeadLister
}

// ListHeads lists the heads of a synced vault.
type ListHeads struct{ deps Deps }

// NewListHeads returns the use case over the dependencies.
func NewListHeads(deps Deps) *ListHeads { return &ListHeads{deps: deps} }

// Execute reads the keys of the vault from the catalog, then the heads of its files, and returns the live notes
// whose revision verified. A revision that does not verify takes its file out of the list.
func (u *ListHeads) Execute(ctx context.Context, remoteID string) ([]ports.Head, error) {
	id, err := hex.DecodeString(remoteID)
	if err != nil {
		return nil, ErrUnknownRemoteVault
	}
	keys, err := u.deps.Keys.Execute(ctx, id)
	if err != nil {
		return nil, err
	}
	vault, err := newVault(id, keys)
	if err != nil {
		return nil, err
	}
	found, err := u.deps.Heads.Execute(ctx, vault)
	if err != nil {
		return nil, err
	}
	listed := make([]ports.Head, 0, len(found))
	for _, head := range found {
		listed = append(listed, ports.Head{Path: head.Path, Hash: head.Hash})
	}
	return listed, nil
}

func newVault(id []byte, keys []vaultlink.VaultKey) (transfer.Vault, error) {
	vault := transfer.Vault{ID: id, Key: [keySize]byte{}, Later: nil}
	for _, one := range keys {
		if len(one.Key) != keySize {
			return transfer.Vault{}, ErrUnknownRemoteVault
		}
		if one.Epoch == 0 {
			vault.Key = [keySize]byte(one.Key)
			continue
		}
		vault.Later = append(vault.Later, transfer.EpochKey{Epoch: one.Epoch, Key: [keySize]byte(one.Key)})
	}
	slices.SortFunc(vault.Later, func(a, b transfer.EpochKey) int { return int(a.Epoch) - int(b.Epoch) })
	return vault, nil
}
