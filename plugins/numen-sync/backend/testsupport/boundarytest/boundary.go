// Package boundarytest reads the heads a revoke records and revokes a device with them.
package boundarytest

import (
	"crypto/rand"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

// RevokeWithBoundaries revokes the device of the computer with the recovery key of the words and the boundaries, over the chain the
// server stores, and makes the host of each remaining computer adopt the chain. The server keeps its chain, which the remaining
// computers read as an earlier chain of the account.
func RevokeWithBoundaries(
	t *testing.T, words []string, revoked *synctest.Computer, boundaries []identity.LogPosition, remaining ...*synctest.Computer,
) {
	t.Helper()
	parsed, err := identity.ParseRecoveryWords(words)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := parsed.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	stored, err := remaining[0].Cloud.GetAccountChain(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.ParseChain(stored)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := remaining[0].Fake.GetAccountKeys()
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := chain.RevokeDevice(recovery, keys, revoked.GetDeviceSignKey(t), boundaries, rand.Reader, revoked.Clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range remaining {
		if err := c.Client.AdoptChain(t.Context(), next.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
}

// GetCatalogBoundary returns the position of the head of the catalog the server stores.
func GetCatalogBoundary(t *testing.T, c *synctest.Computer) identity.LogPosition {
	t.Helper()
	entries := c.ReadCatalog(t)
	if len(entries) == 0 {
		t.Fatal("the catalog has no entry")
	}
	head := entries[len(entries)-1]
	return identity.LogPosition{Log: syncprotocol.GetCatalogLogID(), Version: head.GetVersion(), Hash: syncprotocol.GetCatalogEntryID(head)}
}

// GetShareBoundary returns the position of the head of the log of the share with the root id, as the server stores it.
func GetShareBoundary(t *testing.T, c *synctest.Computer, shareRootID []byte) identity.LogPosition {
	t.Helper()
	read, err := c.Cloud.GetShareLog(t.Context(), shareRootID, 0)
	if err != nil {
		t.Fatal(err)
	}
	entries := read.GetEntries()
	if len(entries) == 0 {
		t.Fatal("the share log has no entry")
	}
	head := entries[len(entries)-1]
	return identity.LogPosition{Log: syncprotocol.GetShareLogID(shareRootID), Version: head.GetVersion(), Hash: syncprotocol.GetShareLogEntryID(head)}
}

// ListShareRootIDs returns the root ids of the shares of the account, closed ones too.
func ListShareRootIDs(t *testing.T, c *synctest.Computer) [][]byte {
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
