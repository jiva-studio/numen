// Package revokebounds reads the boundaries of a revoke: the head of each log of the account that holds an entry of the
// device to revoke.
package revokebounds

import (
	"bytes"
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the boundaries are read from.
type Deps struct {
	Catalog       ports.CatalogAccess
	CatalogFormat vaultlink.CatalogFormat
	Shares        ports.ShareOwner
	ShareFormat   domainshare.LogFormat
	Identity      ports.Identity
	Chain         ports.Chain
}

// ReadBoundaries reads the heads of the catalog and of the share logs of the account that the device wrote.
type ReadBoundaries struct{ deps Deps }

// NewReadBoundaries returns the use case over the dependencies.
func NewReadBoundaries(deps Deps) *ReadBoundaries { return &ReadBoundaries{deps: deps} }

// Execute returns the head of each log of the account that holds an entry of the device: the catalog and the share logs, closed
// ones too. Each log is verified before its head is returned, because this device vouches for what the revoke records; a log that
// does not verify stops the read with its error.
func (u *ReadBoundaries) Execute(ctx context.Context, device []byte) ([]identity.LogPosition, error) {
	authors, err := u.readAuthors(ctx)
	if err != nil {
		return nil, err
	}
	boundaries, err := u.readCatalog(ctx, authors, device)
	if err != nil {
		return nil, err
	}
	shares, err := u.deps.Shares.ListOwnedShares(ctx)
	if err != nil {
		return nil, err
	}
	for _, summary := range shares {
		head, isWritten, err := u.readShareLog(ctx, authors, summary.ShareRootID, device)
		if err != nil {
			return nil, err
		}
		if isWritten {
			boundaries = append(boundaries, head)
		}
	}
	return boundaries, nil
}

func (u *ReadBoundaries) readAuthors(ctx context.Context) (trust.Authors, error) {
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	stored, err := u.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}

func (u *ReadBoundaries) readCatalog(ctx context.Context, authors trust.Authors, device []byte) ([]identity.LogPosition, error) {
	entries, err := u.deps.Catalog.GetEntries(ctx)
	if err != nil {
		return nil, err
	}
	log := trust.GetCatalogLogID()
	if err := vaultlink.CheckCatalog(entries, authors, u.deps.CatalogFormat, log); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if bytes.Equal(entry.AuthorKey, device) {
			head := entries[len(entries)-1]
			return []identity.LogPosition{{Log: log, Version: head.Version, Hash: u.deps.CatalogFormat.GetEntryID(head)}}, nil
		}
	}
	return nil, nil
}

func (u *ReadBoundaries) readShareLog(ctx context.Context, authors trust.Authors, shareRootID, device []byte) (identity.LogPosition, bool, error) {
	page, err := u.deps.Shares.GetLog(ctx, shareRootID, 0)
	if err != nil {
		return identity.LogPosition{}, false, err
	}
	entries := page.Entries
	log := trust.GetShareLogID(shareRootID)
	rules := domainshare.Rules{ShareRootID: shareRootID, Reader: nil, Authors: authors, Open: nil, Codec: nil, Format: u.deps.ShareFormat, LogID: log}
	head, err := domainshare.CheckLog(entries, rules)
	if err != nil {
		return identity.LogPosition{}, false, fmt.Errorf("share %x: %w", shareRootID, err)
	}
	for _, entry := range entries {
		if bytes.Equal(entry.AuthorKey, device) {
			return identity.LogPosition{Log: log, Version: head.Version, Hash: head.ID}, true, nil
		}
	}
	return identity.LogPosition{}, false, nil
}
