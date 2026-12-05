package ports

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// CatalogAccess reads and updates the account's vault catalog.
type CatalogAccess interface {
	GetEntries(ctx context.Context) ([]*vaultlink.CatalogEntry, error)
	AppendEntry(ctx context.Context, entry *vaultlink.CatalogEntry) (bool, error)
}

// CloudVaults reads storage usage and removes remote vaults.
type CloudVaults interface {
	GetUsage(ctx context.Context) ([]vaultlink.VaultUsage, error)
	Delete(ctx context.Context, vaultID, challengeID, signature []byte) error
}

// CatalogReplay reads the current catalog, reads back the entries kept by the local journal and replays them.
type CatalogReplay interface {
	GetEntries(ctx context.Context) ([]*vaultlink.CatalogEntry, error)
	ReplayEntry(ctx context.Context, stored []byte) (isCommitted bool, version uint64, err error)
	DecodeEntry(stored []byte) (*vaultlink.CatalogEntry, error)
}

// CatalogBodies encodes and reads the body an entry of the catalog seals.
type CatalogBodies interface {
	EncodeCatalogBody(body vaultlink.CatalogBody) ([]byte, error)
	ParseCatalogBody(raw []byte) (vaultlink.CatalogBody, error)
}
