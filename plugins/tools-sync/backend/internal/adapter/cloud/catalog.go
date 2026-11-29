package cloud

import (
	"context"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Catalog reads and writes the synced vaults of an account.
type Catalog struct {
	entries ports.Catalog
	vaults  catalogVaults
}

type catalogVaults interface {
	GetVaultUsage(ctx context.Context) ([]*syncv1.VaultUsage, error)
	DeleteVault(ctx context.Context, vaultID, challengeID, signature []byte) (*syncv1.DeleteVaultResponse, error)
}

// NewCatalog returns the catalog over the cloud operations.
func NewCatalog(entries ports.Catalog, vaults catalogVaults) *Catalog {
	return &Catalog{entries: entries, vaults: vaults}
}

func (c *Catalog) GetEntries(ctx context.Context) ([]*vaultlink.CatalogEntry, error) {
	entries, err := c.entries.GetCatalog(ctx, 0)
	if err != nil {
		return nil, err
	}
	listed := make([]*vaultlink.CatalogEntry, len(entries))
	for i, entry := range entries {
		listed[i], err = convertCatalogEntry(entry)
		if err != nil {
			return nil, err
		}
	}
	return listed, nil
}

func convertCatalogEntry(entry *syncv1.CatalogEntry) (*vaultlink.CatalogEntry, error) {
	if entry == nil {
		return nil, nil
	}
	stored, err := syncprotocol.EncodeCatalogEntry(entry)
	if err != nil {
		return nil, err
	}
	return &vaultlink.CatalogEntry{
		Version: entry.GetVersion(), PrevHash: entry.GetPrevHash(), VaultID: entry.GetVaultId(), IsCreatingVault: entry.GetCreatesVault(),
		AuthorKey: entry.GetAuthorDeviceSignKey(), Signature: entry.GetSignature(), EncryptedBody: entry.GetEncBody(), StoredBytes: stored,
	}, nil
}

func convertWireEntry(entry *vaultlink.CatalogEntry) *syncv1.CatalogEntry {
	if entry == nil {
		return nil
	}
	return &syncv1.CatalogEntry{
		Version: entry.Version, VaultId: entry.VaultID, PrevHash: entry.PrevHash, CreatesVault: entry.IsCreatingVault,
		AuthorDeviceSignKey: entry.AuthorKey, Signature: entry.Signature, EncBody: entry.EncryptedBody,
	}
}

func (c *Catalog) AppendEntry(ctx context.Context, entry *vaultlink.CatalogEntry) (bool, error) {
	answer, err := c.entries.AppendCatalogEntry(ctx, convertWireEntry(entry))
	return answer.GetCommitted(), err
}

func (c *Catalog) GetUsage(ctx context.Context) ([]vaultlink.VaultUsage, error) {
	rows, err := c.vaults.GetVaultUsage(ctx)
	if err != nil {
		return nil, err
	}
	usage := make([]vaultlink.VaultUsage, len(rows))
	for i, row := range rows {
		usage[i] = vaultlink.VaultUsage{VaultID: row.GetVaultId(), UsedBytes: row.GetUsedBytes()}
	}
	return usage, nil
}

func (c *Catalog) Delete(ctx context.Context, vaultID, challengeID, signature []byte) error {
	_, err := c.vaults.DeleteVault(ctx, vaultID, challengeID, signature)
	return err
}

// CatalogFormat encodes catalog entries in the v1 format.
type CatalogFormat struct{}

func (CatalogFormat) CheckEntry(entry *vaultlink.CatalogEntry) error {
	return syncprotocol.CheckCatalogEntry(convertWireEntry(entry))
}

func (CatalogFormat) GetEntryID(entry *vaultlink.CatalogEntry) [32]byte {
	return syncprotocol.GetCatalogEntryID(convertWireEntry(entry))
}

func (CatalogFormat) GetEntryMessage(entry *vaultlink.CatalogEntry) []byte {
	return syncprotocol.GetCatalogEntryMessage(convertWireEntry(entry))
}

func (CatalogFormat) EncodeEntry(entry *vaultlink.CatalogEntry) ([]byte, error) {
	if entry != nil && entry.StoredBytes != nil {
		return entry.StoredBytes, nil
	}
	return syncprotocol.EncodeCatalogEntry(convertWireEntry(entry))
}

func (CatalogFormat) VerifySignature(key, signature, message []byte) bool {
	return verifySignature(key, signature, message)
}
