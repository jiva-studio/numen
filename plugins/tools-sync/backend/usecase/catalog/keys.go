package catalog

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog/cataloglog"
)

// ListVaultKeys reads the keys of a synced vault from the verified catalog.
type ListVaultKeys struct{ log *cataloglog.Log }

// NewListVaultKeys returns the use case over the dependencies.
func NewListVaultKeys(deps Deps) *ListVaultKeys { return &ListVaultKeys{log: cataloglog.NewLog(deps.Log)} }

// Execute returns the keys of the vault in its last catalog entry, or ErrUnknownRemoteVault when the catalog has none.
// It writes no catalog journal: a preview of a connection reads the keys and must leave the folder as it was.
func (u *ListVaultKeys) Execute(ctx context.Context, remoteID []byte) ([]vaultlink.VaultKey, error) {
	entries, err := u.log.ReadVerified(ctx)
	if err != nil {
		return nil, err
	}
	last := cataloglog.GetLastEntry(entries, remoteID)
	if last == nil {
		return nil, ErrUnknownRemoteVault
	}
	body, err := u.log.OpenBody(ctx, last)
	if err != nil {
		return nil, err
	}
	return body.GetKeys(), nil
}
