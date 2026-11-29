package ports

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// CatalogAccess reads and updates the account's catalog and vaults.
type CatalogAccess interface {
	GetEntries(ctx context.Context) ([]*vaultlink.CatalogEntry, error)
	AppendEntry(ctx context.Context, entry *vaultlink.CatalogEntry) (bool, error)
	GetUsage(ctx context.Context) ([]vaultlink.VaultUsage, error)
	Delete(ctx context.Context, vaultID, challengeID, signature []byte) error
}
