package revokebounds_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/revokebounds"
)

// stubAccount is an account of a laptop and a phone with the signed logs the server serves.
type stubAccount struct {
	ports.Identity
	ports.Chain
	ports.CatalogAccess
	ports.ShareOwner

	chain   []byte
	laptop  identity.DeviceKey
	phone   identity.DeviceKey
	catalog []*vaultlink.CatalogEntry
	shares  []share.Summary
	logs    map[string][]*share.LogEntry
}

func (a *stubAccount) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{Chain: a.chain}, nil
}

func (a *stubAccount) GetAccountChain(context.Context) ([]byte, error) { return a.chain, nil }

func (a *stubAccount) GetEntries(context.Context) ([]*vaultlink.CatalogEntry, error) {
	return a.catalog, nil
}

func (a *stubAccount) ListOwnedShares(context.Context) ([]share.Summary, error) { return a.shares, nil }

func (a *stubAccount) GetLog(_ context.Context, shareRootID []byte, _ uint64) (share.LogPage, error) {
	return share.LogPage{Entries: a.logs[string(shareRootID)]}, nil
}

func newStubAccount(t *testing.T) *stubAccount {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.December, 3, 12, 0, 0, 0, time.UTC)
	chain, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	a := &stubAccount{logs: map[string][]*share.LogEntry{}}
	for name, key := range map[string]*identity.DeviceKey{"Laptop": &a.laptop, "Phone": &a.phone} {
		if *key, err = identity.NewDeviceKey(rand.Reader); err != nil {
			t.Fatal(err)
		}
		if chain, err = chain.AppendDevice(recovery, key.Public(), name, at); err != nil {
			t.Fatal(err)
		}
	}
	a.chain = chain.Bytes()
	return a
}

func sign(author identity.DeviceKey, message []byte) []byte {
	signature := author.SignForPlugin(accountprotocol.SignInPluginID, message)
	return signature[:]
}

func (a *stubAccount) appendCatalog(author identity.DeviceKey) {
	entry := &vaultlink.CatalogEntry{
		Version: 1, VaultID: bytes.Repeat([]byte{0x11}, 16), IsCreatingVault: len(a.catalog) == 0, EncryptedBody: []byte("sealed"), AuthorKey: author.Public().Sign,
	}
	if len(a.catalog) > 0 {
		head := a.catalog[len(a.catalog)-1]
		id := (cloud.CatalogFormat{}).GetEntryID(head)
		entry.Version, entry.PrevHash = head.Version+1, id[:]
	}
	entry.Signature = sign(author, (cloud.CatalogFormat{}).GetEntryMessage(entry))
	a.catalog = append(a.catalog, entry)
}

func (a *stubAccount) createShare(author identity.DeviceKey) []byte {
	root := bytes.Repeat([]byte{byte(len(a.shares)&0x7f) + 1}, 16)
	a.shares = append(a.shares, share.Summary{ShareRootID: root})
	a.appendShareLog(root, author, &share.LogEntry{Kind: share.LogCreate, VaultID: bytes.Repeat([]byte{0x11}, 16), KeyCommitment: bytes.Repeat([]byte{0x22}, 32)})
	return root
}

func (a *stubAccount) closeShare(root []byte, author identity.DeviceKey) {
	a.appendShareLog(root, author, &share.LogEntry{Kind: share.LogClose})
	for i := range a.shares {
		if bytes.Equal(a.shares[i].ShareRootID, root) {
			a.shares[i].IsClosed = true
		}
	}
}

func (a *stubAccount) appendShareLog(root []byte, author identity.DeviceKey, entry *share.LogEntry) {
	entries := a.logs[string(root)]
	entry.ShareRootID, entry.Version, entry.AuthorKey = root, uint64(len(entries))+1, author.Public().Sign
	if len(entries) > 0 {
		id := (cloud.ShareFormat{}).GetEntryID(entries[len(entries)-1])
		entry.PrevHash = id[:]
	}
	entry.Signature = sign(author, (cloud.ShareFormat{}).GetEntryMessage(entry))
	a.logs[string(root)] = append(entries, entry)
}

func (a *stubAccount) getCatalogHead() identity.LogPosition {
	head := a.catalog[len(a.catalog)-1]
	return identity.LogPosition{Log: syncprotocol.GetCatalogLogID(), Version: head.Version, Hash: (cloud.CatalogFormat{}).GetEntryID(head)}
}

func (a *stubAccount) getShareHead(root []byte) identity.LogPosition {
	entries := a.logs[string(root)]
	head := entries[len(entries)-1]
	return identity.LogPosition{Log: syncprotocol.GetShareLogID(root), Version: head.Version, Hash: (cloud.ShareFormat{}).GetEntryID(head)}
}

func (a *stubAccount) readBoundariesOfPhone(t *testing.T) ([]identity.LogPosition, error) {
	t.Helper()
	return revokebounds.NewReadBoundaries(revokebounds.Deps{
		Catalog: a, CatalogFormat: cloud.CatalogFormat{}, Shares: a, ShareFormat: cloud.ShareFormat{}, Identity: a, Chain: a,
	}).Execute(t.Context(), a.phone.Public().Sign)
}

func TestReadBoundaries_ReturnsTheHeadsOfTheLogsTheRevokedDeviceWroteAndOfNoOther(t *testing.T) {
	t.Parallel()
	a := newStubAccount(t)
	a.appendCatalog(a.phone)
	a.appendCatalog(a.laptop)
	food, garden, work := a.createShare(a.phone), a.createShare(a.laptop), a.createShare(a.phone)
	a.closeShare(food, a.laptop)
	a.closeShare(garden, a.laptop)

	got, err := a.readBoundariesOfPhone(t)

	if err != nil {
		t.Fatalf("Execute() = %v", err)
	}
	wantBoundaries(t, got, a.getCatalogHead(), a.getShareHead(food), a.getShareHead(work))
}

func TestReadBoundaries_ReturnsNoBoundaryForADeviceThatWroteNoLog(t *testing.T) {
	t.Parallel()
	a := newStubAccount(t)
	a.appendCatalog(a.laptop)
	a.createShare(a.laptop)

	if got, err := a.readBoundariesOfPhone(t); err != nil || len(got) != 0 {
		t.Errorf("boundaries = %+v, error = %v, want none", got, err)
	}
}

func TestReadBoundaries_StopsAtALogTheServerForged(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		forge func(a *stubAccount)
		want  error
	}{
		"the catalog": {forge: func(a *stubAccount) { a.catalog[1].Signature[0] ^= 0xff }, want: vaultlink.ErrInvalidCatalog},
		"a share log": {forge: func(a *stubAccount) {
			entries := a.logs[string(a.shares[0].ShareRootID)]
			entries[len(entries)-1].Signature[0] ^= 0xff
		}, want: share.ErrDamagedLog},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newStubAccount(t)
			a.appendCatalog(a.phone)
			a.appendCatalog(a.laptop)
			a.closeShare(a.createShare(a.phone), a.laptop)
			test.forge(a)

			got, err := a.readBoundariesOfPhone(t)

			if !errors.Is(err, test.want) || got != nil {
				t.Errorf("boundaries = %+v, error = %v, want %v and no boundary", got, err, test.want)
			}
		})
	}
}

func sortByLog(positions []identity.LogPosition) []identity.LogPosition {
	sorted := slices.Clone(positions)
	slices.SortFunc(sorted, func(a, b identity.LogPosition) int { return bytes.Compare(a.Log, b.Log) })
	return sorted
}

func wantBoundaries(t *testing.T, got []identity.LogPosition, want ...identity.LogPosition) {
	t.Helper()
	got, want = sortByLog(got), sortByLog(want)
	if len(got) != len(want) {
		t.Fatalf("boundaries = %+v, want %+v", got, want)
	}
	for i := range want {
		if !bytes.Equal(got[i].Log, want[i].Log) || got[i].Version != want[i].Version || got[i].Hash != want[i].Hash {
			t.Errorf("boundary %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
