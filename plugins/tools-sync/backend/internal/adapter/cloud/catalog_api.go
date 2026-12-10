package cloud

import (
	"context"

	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

// CatalogAPI is the catalog of the account on the sync server.
type CatalogAPI struct {
	session  credentials
	catalog  *syncclient.CatalogClient
	snapshot catalogReads
}

// NewCatalogAPI returns the catalog of the server of the config.
func NewCatalogAPI(cfg Config) *CatalogAPI {
	return &CatalogAPI{session: newCredentials(cfg), catalog: syncclient.NewCatalogClient(cfg.Address, cfg.getRPC(), cfg.Token), snapshot: nil}
}

// UseSnapshot keeps the entries of the catalog in the snapshot between its reads.
func (c *CatalogAPI) UseSnapshot(snapshot *Snapshot) { c.snapshot = snapshot }

func (c *CatalogAPI) AppendCatalogEntry(ctx context.Context, entry *syncv1.CatalogEntry) (*syncv1.AppendCatalogEntryResponse, error) {
	if c.snapshot != nil {
		defer c.snapshot.dropCatalog()
	}
	return call(ctx, c.session, func() (*syncv1.AppendCatalogEntryResponse, error) { return c.catalog.AppendCatalogEntry(ctx, entry) })
}

// GetCatalog returns every entry after the version. The whole catalog is kept in the snapshot.
func (c *CatalogAPI) GetCatalog(ctx context.Context, sinceVersion uint64) ([]*syncv1.CatalogEntry, error) {
	if sinceVersion == 0 && c.snapshot != nil {
		return c.snapshot.readCatalog(ctx, c.fetchCatalog)
	}
	return c.fetchCatalog(ctx, sinceVersion)
}

func (c *CatalogAPI) fetchCatalog(ctx context.Context, sinceVersion uint64) ([]*syncv1.CatalogEntry, error) {
	return call(ctx, c.session, func() ([]*syncv1.CatalogEntry, error) { return c.catalog.GetCatalog(ctx, sinceVersion) })
}

// GetVaultUsage returns the stored bytes of every vault of the account.
func (c *CatalogAPI) GetVaultUsage(ctx context.Context) ([]*syncv1.VaultUsage, error) {
	return call(ctx, c.session, func() ([]*syncv1.VaultUsage, error) { return c.catalog.GetVaultUsage(ctx) })
}

// DeleteVault removes a synced vault from the server. signature is the one of the device over the message of a challenge
// from GetVaultDeleteChallenge for the same vault.
func (c *CatalogAPI) DeleteVault(ctx context.Context, vaultID, challengeID, signature []byte) (*syncv1.DeleteVaultResponse, error) {
	return call(ctx, c.session, func() (*syncv1.DeleteVaultResponse, error) {
		return c.catalog.DeleteVault(ctx, vaultID, challengeID, signature)
	})
}
