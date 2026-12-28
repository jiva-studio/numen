package restore

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	domainrestore "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
)

// newRevokedPhoneFixture returns the recovery of a laptop whose cache holds two entries of the phone the account revoked at the boundary.
func newRevokedPhoneFixture(t *testing.T, boundary uint64) *recoverFixture {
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
	at := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	chain, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	var phone []byte
	for i, name := range []string{"Laptop", "Phone"} {
		device, err := identity.NewDeviceKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if chain, err = chain.AppendDevice(recovery, device.Public(), name, at.Add(time.Duration(i+1)*time.Minute)); err != nil {
			t.Fatal(err)
		}
		phone = device.Public().Sign
	}

	f := newRecoverFixture(t)
	for version := uint64(1); version <= 2; version++ {
		_, raw := encodeTestCatalogEntry(t, f.format, version, phone)
		f.mirror.journal.Entries = append(f.mirror.journal.Entries, raw)
	}
	f.mirror.journal.Kind = domainrestore.KindCatalog
	last := newTestCatalogEntry(f.format, boundary, phone)
	position := identity.LogPosition{Log: trust.GetCatalogLogID(), Version: boundary, Hash: f.format.GetEntryID(last)}
	revoked, _, err := chain.RevokeDevice(recovery, keys, phone, []identity.LogPosition{position}, rand.Reader, at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	f.chain.raw = revoked.Bytes()
	f.uc.deps.Identity = &fakeIdentity{id: session.Identity{Chain: revoked.Bytes()}}
	return f
}

func TestRecoverAccount_SendsTheCachedEntriesOfARevokedDeviceUpToItsBoundary(t *testing.T) {
	f := newRevokedPhoneFixture(t, 2)
	cached := f.mirror.journal.Entries

	if err := f.uc.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(f.catalog.replayed) != 2 || !bytes.Equal(f.catalog.replayed[0], cached[0]) || !bytes.Equal(f.catalog.replayed[1], cached[1]) {
		t.Errorf("sent entries = %q, want both of the cache", f.catalog.replayed)
	}
}

func TestRecoverAccount_DropsACacheWithAnEntryOfARevokedDevicePastItsBoundary(t *testing.T) {
	f := newRevokedPhoneFixture(t, 1)

	err := f.uc.Execute(t.Context())

	if !errors.Is(err, ErrForeignJournal) {
		t.Fatalf("err = %v, want ErrForeignJournal", err)
	}
	if len(f.mirror.journal.Entries) != 0 || len(f.catalog.replayed) != 0 {
		t.Errorf("cache = %d entries, sent = %d, want none of either", len(f.mirror.journal.Entries), len(f.catalog.replayed))
	}
}
