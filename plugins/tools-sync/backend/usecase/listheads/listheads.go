// Package listheads lists the heads of the live notes of a synced vault of the account, verified the way a pull verifies them.
package listheads

import (
	"context"
	"encoding/hex"
	"slices"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore"
)

const keySize = 32

// ErrUnknownRemoteVault means the account has no synced vault of the id.
var ErrUnknownRemoteVault = catalog.ErrUnknownRemoteVault

// Deps are what the use case needs.
type Deps struct {
	Catalog        ports.CatalogAccess
	Journals       ports.Journals
	Chain          ports.Chain
	Revisions      ports.RevisionReader
	Crypto         ports.Crypto
	Identity       ports.Identity
	CatalogFormat  vaultlink.CatalogFormat
	RevisionFormat note.RevisionFormat
}

// ListHeads lists the heads of a synced vault.
type ListHeads struct {
	keys  *catalog.ListVaultKeys
	heads *restore.ListVaultHeads
}

// NewListHeads returns the use case over the dependencies.
func NewListHeads(deps Deps) *ListHeads {
	return &ListHeads{
		keys: catalog.NewListVaultKeys(catalog.Deps{
			Catalog: deps.Catalog, Format: deps.CatalogFormat, Chain: deps.Chain, Crypto: deps.Crypto, Identity: deps.Identity,
			Host: nil, State: nil, Journals: deps.Journals, Cloud: nil, Challenges: nil, Forget: nil, Health: nil, Random: nil, Locker: nil,
		}),
		heads: restore.NewListVaultHeads(restore.HeadDeps{
			Identity: deps.Identity, Chain: deps.Chain, Revisions: deps.Revisions, RevisionFormat: deps.RevisionFormat,
		}),
	}
}

// Execute reads the keys of the vault from the catalog, then every page of its revisions, and returns the live notes
// whose revision verified. A revision that does not verify takes its file out of the list.
func (u *ListHeads) Execute(ctx context.Context, remoteID string) ([]ports.Head, error) {
	id, err := hex.DecodeString(remoteID)
	if err != nil {
		return nil, ErrUnknownRemoteVault
	}
	keys, err := u.keys.Execute(ctx, id)
	if err != nil {
		return nil, err
	}
	vault, err := newVault(id, keys)
	if err != nil {
		return nil, err
	}
	found, err := u.heads.Execute(ctx, vault)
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
