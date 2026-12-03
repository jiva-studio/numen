package catalog

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// ListVaultKeys reads the keys of a synced vault from the verified catalog.
type ListVaultKeys struct{ reader reader }

// NewListVaultKeys returns the use case over the dependencies.
func NewListVaultKeys(deps Deps) *ListVaultKeys { return &ListVaultKeys{reader: reader{deps: deps}} }

// Execute returns the keys of the vault in its last catalog entry, or ErrUnknownRemoteVault when the catalog has none.
// It writes no catalog journal: a preview of a connection reads the keys and must leave the folder as it was.
func (u *ListVaultKeys) Execute(ctx context.Context, remoteID []byte) ([]vaultlink.VaultKey, error) {
	entries, err := u.reader.readVerified(ctx)
	if err != nil {
		return nil, err
	}
	last := getLastEntry(entries, remoteID)
	if last == nil {
		return nil, ErrUnknownRemoteVault
	}
	body, err := u.reader.openBody(ctx, last)
	if err != nil {
		return nil, err
	}
	return body.GetKeys(), nil
}
