package rotatevaultkeys

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

// vaultCatalog reads the vaults of the catalog of the account and appends entries with their keys.
type vaultCatalog struct{ deps Deps }

func (d Deps) newCatalog() vaultCatalog { return vaultCatalog{deps: d} }

// storedVault is a vault of the catalog as its last entry describes it, with the entries it was read from.
type storedVault struct {
	id      []byte
	body    vaultlink.CatalogBody
	entries []*vaultlink.CatalogEntry
}

func (s *storedVault) hasKeyFor(own session.Identity) bool {
	return vaultlink.GetNewestEpoch(s.body.GetKeys()) >= own.KeyEpoch
}

func (c vaultCatalog) readVault(ctx context.Context, remote []byte, own session.Identity) (*storedVault, error) {
	entries, err := c.readEntries(ctx, own)
	if err != nil {
		return nil, err
	}
	last := getLastEntry(entries, remote)
	if last == nil {
		return nil, nil
	}
	body, err := c.openBody(ctx, last)
	if err != nil || body.Removed {
		return nil, err
	}
	return &storedVault{id: last.VaultID, body: body, entries: entries}, nil
}

func (c vaultCatalog) appendFreshKey(ctx context.Context, stored *storedVault, own session.Identity) ([]vaultlink.VaultKey, error) {
	next, err := addFreshKey(c.deps.Random, stored.body.GetKeys(), own.KeyEpoch)
	if err != nil {
		return nil, err
	}
	return c.appendKeys(ctx, stored, next, own)
}

func (c vaultCatalog) appendKeys(ctx context.Context, stored *storedVault, keys []vaultlink.VaultKey, own session.Identity) ([]vaultlink.VaultKey, error) {
	entry, err := c.newEntry(ctx, stored.entries, stored.id, withKeys(stored.body, keys), own)
	if err != nil {
		return nil, err
	}
	isCommitted, err := c.deps.Catalog.AppendEntry(ctx, entry)
	if err != nil || !isCommitted {
		return nil, err
	}
	return keys, nil
}

func (c vaultCatalog) readEntries(ctx context.Context, own session.Identity) ([]*vaultlink.CatalogEntry, error) {
	stored, err := c.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return nil, err
	}
	authors, err := trust.NewAuthors(own.Chain, stored)
	if err != nil {
		return nil, err
	}
	entries, err := c.deps.Catalog.GetEntries(ctx)
	if err != nil {
		return nil, err
	}
	if err := vaultlink.CheckCatalog(entries, authors, c.deps.Format, trust.GetCatalogLogID()); err != nil {
		return nil, err
	}
	return entries, nil
}

func (c vaultCatalog) openBody(ctx context.Context, entry *vaultlink.CatalogEntry) (vaultlink.CatalogBody, error) {
	plain, err := c.deps.Crypto.OpenData(ctx, vaultlink.GetCatalogContext(entry.VaultID, entry.Version), entry.EncryptedBody)
	if err != nil {
		return vaultlink.CatalogBody{}, fmt.Errorf("open the body of catalog entry %d: %w", entry.Version, err)
	}
	return c.deps.Bodies.ParseCatalogBody(plain)
}

func (c vaultCatalog) newEntry(ctx context.Context, entries []*vaultlink.CatalogEntry, vaultID []byte, body vaultlink.CatalogBody, own session.Identity) (*vaultlink.CatalogEntry, error) {
	entry := &vaultlink.CatalogEntry{
		Version: uint64(len(entries)) + 1, VaultID: vaultID, IsCreatingVault: false, AuthorKey: own.DeviceSignKey,
		PrevHash: nil, Signature: nil, EncryptedBody: nil, StoredBytes: nil,
	}
	if len(entries) > 0 {
		previous := c.deps.Format.GetEntryID(entries[len(entries)-1])
		entry.PrevHash = previous[:]
	}
	plain, err := c.deps.Bodies.EncodeCatalogBody(body)
	if err != nil {
		return nil, err
	}
	if entry.EncryptedBody, err = c.deps.Crypto.SealData(ctx, vaultlink.GetCatalogContext(vaultID, entry.Version), plain); err != nil {
		return nil, fmt.Errorf("seal the body of a catalog entry: %w", err)
	}
	if entry.Signature, err = c.deps.Identity.SignAsDevice(ctx, c.deps.Format.GetEntryMessage(entry)); err != nil {
		return nil, err
	}
	return entry, nil
}

func addFreshKey(random io.Reader, keys []vaultlink.VaultKey, epoch uint32) ([]vaultlink.VaultKey, error) {
	fresh := make([]byte, keySize)
	if _, err := io.ReadFull(random, fresh); err != nil {
		return nil, fmt.Errorf("make a vault key: %w", err)
	}
	return append(append([]vaultlink.VaultKey(nil), keys...), vaultlink.VaultKey{Epoch: epoch, Key: fresh}), nil
}

func withKeys(body vaultlink.CatalogBody, keys []vaultlink.VaultKey) vaultlink.CatalogBody {
	return vaultlink.CatalogBody{LocalID: body.LocalID, Name: body.Name, Key: body.Key, Keys: keys, Removed: false}
}

func getLastEntry(entries []*vaultlink.CatalogEntry, vaultID []byte) *vaultlink.CatalogEntry {
	for _, entry := range slices.Backward(entries) {
		if bytes.Equal(entry.VaultID, vaultID) {
			return entry
		}
	}
	return nil
}
