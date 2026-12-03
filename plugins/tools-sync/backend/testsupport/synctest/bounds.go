package synctest

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
)

func (c *Computer) BoundaryDeps() revokebounds.Deps {
	return revokebounds.Deps{
		Catalog: cloud.NewCatalog(c.Cloud, c.Cloud), CatalogFormat: cloud.CatalogFormat{}, Shares: cloud.NewShares(c.Cloud, c.Cloud), ShareFormat: cloud.ShareFormat{},
		Identity: c.Account, Chain: c.Cloud,
	}
}

// ForgedShareLog serves the share logs of the server with one byte of the signature of each last entry flipped.
type ForgedShareLog struct {
	*cloud.Cloud
}

func (f ForgedShareLog) GetShareLog(ctx context.Context, shareRootID []byte, sinceVersion uint64) ([]*syncv1.ShareLogEntry, []byte, error) {
	entries, chain, err := f.Cloud.GetShareLog(ctx, shareRootID, sinceVersion)
	if err != nil || len(entries) == 0 {
		return entries, chain, err
	}
	if signature := entries[len(entries)-1].GetSignature(); len(signature) > 0 {
		signature[0] ^= 0xff
	}
	return entries, chain, nil
}

// ExtendedCatalog serves the catalog of the server with the entries after it, as a server that took them would.
type ExtendedCatalog struct {
	*cloud.Cloud

	Extra []*syncv1.CatalogEntry
}

func (e ExtendedCatalog) GetCatalog(ctx context.Context, sinceVersion uint64) ([]*syncv1.CatalogEntry, error) {
	entries, err := e.Cloud.GetCatalog(ctx, sinceVersion)
	if err != nil {
		return nil, err
	}
	return append(entries, e.Extra...), nil
}

// GetShareBoundary returns the position of the head of the log of the share with the root id, as the server stores it.
func (c *Computer) GetShareBoundary(t *testing.T, shareRootID []byte) identity.LogPosition {
	t.Helper()
	entries, _, err := c.Cloud.GetShareLog(t.Context(), shareRootID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("the share log has no entry")
	}
	head := entries[len(entries)-1]
	return identity.LogPosition{Log: syncprotocol.GetShareLogID(shareRootID), Version: head.GetVersion(), Hash: syncprotocol.GetShareLogEntryID(head)}
}

// ListShareRootIDs returns the root ids of the shares of the account, closed ones too.
func (c *Computer) ListShareRootIDs(t *testing.T) [][]byte {
	t.Helper()
	shares, err := c.Cloud.ListShares(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([][]byte, len(shares))
	for i, summary := range shares {
		ids[i] = summary.GetShareRootId()
	}
	return ids
}
