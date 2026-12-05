// Package cataloglog reads the catalog of the account, verified against the account chain, keeps a copy of it on
// this device and appends signed entries to it.
package cataloglog

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the catalog log needs.
type Deps struct {
	Catalog  ports.CatalogAccess
	Format   vaultlink.CatalogFormat
	Bodies   ports.CatalogBodies
	Chain    ports.Chain
	Crypto   ports.Crypto
	Identity ports.Identity
	Journals ports.Journals
}

// Log is the catalog of the account.
type Log struct{ deps Deps }

// NewLog returns the catalog log over the dependencies.
func NewLog(deps Deps) *Log { return &Log{deps: deps} }

// Read returns the verified entries of the catalog and keeps them on this device when the server is ahead of the
// copy.
func (l *Log) Read(ctx context.Context) ([]*vaultlink.CatalogEntry, error) {
	entries, err := l.ReadVerified(ctx)
	if err != nil {
		return nil, err
	}
	return entries, l.keep(ctx, entries)
}

// ReadVerified returns the entries of the catalog that the account chain vouches for, and writes nothing.
func (l *Log) ReadVerified(ctx context.Context) ([]*vaultlink.CatalogEntry, error) {
	own, err := l.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	stored, err := l.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return nil, err
	}
	authors, err := trust.NewAuthors(own.Chain, stored)
	if err != nil {
		return nil, err
	}
	entries, err := l.deps.Catalog.GetEntries(ctx)
	if err != nil {
		return nil, err
	}
	if err := vaultlink.CheckCatalog(entries, authors, l.deps.Format, trust.GetCatalogLogID()); err != nil {
		return nil, err
	}
	return entries, nil
}

// ListVaults reads the catalog as Read does and returns each synced vault once, in the order of its first entry,
// with the body of its last entry.
func (l *Log) ListVaults(ctx context.Context) ([]vaultlink.CatalogVault, error) {
	entries, err := l.Read(ctx)
	if err != nil {
		return nil, err
	}
	var vaults []vaultlink.CatalogVault
	var last []*vaultlink.CatalogEntry
	positions := map[string]int{}
	for _, entry := range entries {
		key := string(entry.VaultID)
		at, known := positions[key]
		if !known {
			at = len(vaults)
			positions[key] = at
			vaults = append(vaults, vaultlink.CatalogVault{VaultID: entry.VaultID, Body: vaultlink.CatalogBody{LocalID: "", Name: "", Key: nil, Keys: nil, Removed: false}})
			last = append(last, nil)
		}
		last[at] = entry
	}
	for i := range vaults {
		body, err := l.OpenBody(ctx, last[i])
		if err != nil {
			return nil, err
		}
		vaults[i].Body = body
	}
	return vaults, nil
}

// OpenBody decrypts the body of an entry with the key of its vault and version, and parses it.
func (l *Log) OpenBody(ctx context.Context, entry *vaultlink.CatalogEntry) (vaultlink.CatalogBody, error) {
	plain, err := l.deps.Crypto.OpenData(ctx, vaultlink.GetCatalogContext(entry.VaultID, entry.Version), entry.EncryptedBody)
	if err != nil {
		return vaultlink.CatalogBody{}, fmt.Errorf("open the body of catalog entry %d: %w", entry.Version, err)
	}
	return l.deps.Bodies.ParseCatalogBody(plain)
}
