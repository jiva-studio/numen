package vaultlink_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
)

// account is a chain of two devices, the laptop and the phone, and the catalog they append to.
type account struct {
	keys    identity.AccountKeys
	chain   identity.Chain
	laptop  identity.DeviceKey
	phone   identity.DeviceKey
	entries []*vaultlink.CatalogEntry
}

func newAccount(t *testing.T) *account {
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
	a := &account{keys: keys}
	if a.laptop, err = identity.NewDeviceKey(rand.Reader); err != nil {
		t.Fatal(err)
	}
	if a.phone, err = identity.NewDeviceKey(rand.Reader); err != nil {
		t.Fatal(err)
	}
	if chain, err = chain.AppendDevice(recovery, a.laptop.Public(), "Laptop", at); err != nil {
		t.Fatal(err)
	}
	if a.chain, err = chain.AppendDevice(recovery, a.phone.Public(), "Phone", at); err != nil {
		t.Fatal(err)
	}
	return a
}

func (a *account) newEntry(prev *vaultlink.CatalogEntry, author identity.DeviceKey, name string) *vaultlink.CatalogEntry {
	entry := &vaultlink.CatalogEntry{
		Version: 1, VaultID: bytes.Repeat([]byte{0x11}, 16), IsCreatingVault: prev == nil, EncryptedBody: []byte("sealed " + name),
		AuthorKey: author.Public().Sign,
	}
	if prev != nil {
		id := (cloud.CatalogFormat{}).GetEntryID(prev)
		entry.Version, entry.PrevHash = prev.Version+1, id[:]
	}
	sign(entry, author)
	return entry
}

func sign(entry *vaultlink.CatalogEntry, author identity.DeviceKey) {
	signature := author.SignForPlugin(accountprotocol.SignInPluginID, (cloud.CatalogFormat{}).GetEntryMessage(entry))
	entry.Signature = signature[:]
}

func (a *account) append(author identity.DeviceKey, name string) *vaultlink.CatalogEntry {
	var prev *vaultlink.CatalogEntry
	if len(a.entries) > 0 {
		prev = a.entries[len(a.entries)-1]
	}
	entry := a.newEntry(prev, author, name)
	a.entries = append(a.entries, entry)
	return entry
}

func getPosition(log []byte, entry *vaultlink.CatalogEntry) identity.LogPosition {
	return identity.LogPosition{Log: log, Version: entry.Version, Hash: (cloud.CatalogFormat{}).GetEntryID(entry)}
}

func (a *account) revokePhone(t *testing.T, boundaries []identity.LogPosition) trust.Authors {
	t.Helper()
	revoked, _, err := a.chain.RevokeDevice(a.laptop, a.keys, a.phone.Public().Sign, boundaries, rand.Reader, time.Date(2026, time.December, 3, 13, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	authors, err := trust.NewAuthors(a.chain.Bytes(), revoked.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return authors
}

func TestCheckCatalog_RefusesACatalogTheDevicesOfTheAccountDidNotWrite(t *testing.T) {
	t.Parallel()
	for name, forge := range map[string]func(t *testing.T, a *account) []*vaultlink.CatalogEntry{
		"a gap in the versions": func(_ *testing.T, a *account) []*vaultlink.CatalogEntry { return a.entries[1:] },
		"a flipped signature": func(_ *testing.T, a *account) []*vaultlink.CatalogEntry {
			a.entries[1].Signature[0] ^= 1
			return a.entries
		},
		"a wrong previous hash under a valid signature": func(_ *testing.T, a *account) []*vaultlink.CatalogEntry {
			a.entries[1].PrevHash = make([]byte, 32)
			sign(a.entries[1], a.laptop)
			return a.entries
		},
		"an author that is not a device of the account": func(t *testing.T, a *account) []*vaultlink.CatalogEntry {
			t.Helper()
			return []*vaultlink.CatalogEntry{a.entries[0], a.newEntry(a.entries[0], newAccount(t).laptop, "Journal")}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAccount(t)
			a.append(a.laptop, "Notes")
			a.append(a.laptop, "Journal")
			authors, err := trust.NewAuthors(a.chain.Bytes(), a.chain.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			if err := vaultlink.CheckCatalog(a.entries, authors, cloud.CatalogFormat{}, syncprotocol.GetCatalogLogID()); err != nil {
				t.Fatalf("the catalog before the change = %v, want it accepted", err)
			}

			err = vaultlink.CheckCatalog(forge(t, a), authors, cloud.CatalogFormat{}, syncprotocol.GetCatalogLogID())

			if !errors.Is(err, vaultlink.ErrInvalidCatalog) {
				t.Errorf("error = %v, want ErrInvalidCatalog", err)
			}
		})
	}
}

func TestCheckCatalog_AcceptsTheEntriesOfARevokedDeviceUpToItsBoundary(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.append(a.phone, "Notes")
	head := a.append(a.phone, "Journal")
	authors := a.revokePhone(t, []identity.LogPosition{getPosition(syncprotocol.GetCatalogLogID(), head)})
	a.append(a.laptop, "Diary")

	if err := vaultlink.CheckCatalog(a.entries, authors, cloud.CatalogFormat{}, syncprotocol.GetCatalogLogID()); err != nil {
		t.Errorf("error = %v, want the catalog the phone wrote before its revoke and the laptop continued accepted", err)
	}
}

func TestCheckCatalog_RefusesAnEntryOfARevokedDevicePastItsBoundary(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	head := a.append(a.phone, "Notes")
	authors := a.revokePhone(t, []identity.LogPosition{getPosition(syncprotocol.GetCatalogLogID(), head)})
	a.append(a.phone, "Journal")

	err := vaultlink.CheckCatalog(a.entries, authors, cloud.CatalogFormat{}, syncprotocol.GetCatalogLogID())

	if !errors.Is(err, vaultlink.ErrInvalidCatalog) {
		t.Errorf("error = %v, want ErrInvalidCatalog for the entry the revoked phone signed after its boundary", err)
	}
}

func TestCheckCatalog_RefusesAnotherEntryAtTheVersionOfTheBoundary(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	first := a.append(a.phone, "Notes")
	head := a.append(a.phone, "Journal")
	authors := a.revokePhone(t, []identity.LogPosition{getPosition(syncprotocol.GetCatalogLogID(), head)})
	forked := []*vaultlink.CatalogEntry{first, a.newEntry(first, a.phone, "Forged")}

	err := vaultlink.CheckCatalog(forked, authors, cloud.CatalogFormat{}, syncprotocol.GetCatalogLogID())

	if !errors.Is(err, vaultlink.ErrInvalidCatalog) {
		t.Errorf("error = %v, want ErrInvalidCatalog for an entry of the phone at the boundary version with another hash", err)
	}
}

func TestCheckCatalog_RefusesTheEntriesOfARevokedDeviceWithoutACatalogBoundary(t *testing.T) {
	t.Parallel()
	for name, boundaries := range map[string]func(head *vaultlink.CatalogEntry) []identity.LogPosition{
		"a revoke with no boundaries": func(*vaultlink.CatalogEntry) []identity.LogPosition { return nil },
		"a revoke with the boundary of a share log only": func(head *vaultlink.CatalogEntry) []identity.LogPosition {
			return []identity.LogPosition{getPosition(syncprotocol.GetShareLogID(bytes.Repeat([]byte{7}, 16)), head)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAccount(t)
			head := a.append(a.phone, "Notes")
			authors := a.revokePhone(t, boundaries(head))

			err := vaultlink.CheckCatalog(a.entries, authors, cloud.CatalogFormat{}, syncprotocol.GetCatalogLogID())

			if !errors.Is(err, vaultlink.ErrInvalidCatalog) {
				t.Errorf("error = %v, want ErrInvalidCatalog", err)
			}
		})
	}
}

func TestCheckCatalog_RefusesACatalogThatEndsBeforeTheBoundaryOfARevokedDevice(t *testing.T) {
	t.Parallel()
	for name, serve := range map[string]func(a *account) []*vaultlink.CatalogEntry{
		"another first entry the revoked phone signed": func(a *account) []*vaultlink.CatalogEntry {
			return []*vaultlink.CatalogEntry{a.newEntry(nil, a.phone, "Forged")}
		},
		"the first entry of the catalog": func(a *account) []*vaultlink.CatalogEntry { return a.entries[:1] },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newAccount(t)
			a.append(a.phone, "Notes")
			a.append(a.phone, "Journal")
			head := a.append(a.phone, "Diary")
			authors := a.revokePhone(t, []identity.LogPosition{getPosition(syncprotocol.GetCatalogLogID(), head)})

			err := vaultlink.CheckCatalog(serve(a), authors, cloud.CatalogFormat{}, syncprotocol.GetCatalogLogID())

			if !errors.Is(err, vaultlink.ErrInvalidCatalog) {
				t.Errorf("error = %v, want ErrInvalidCatalog for entries of the revoked phone in a catalog short of its boundary", err)
			}
		})
	}
}

func TestCheckCatalog_AcceptsAnEntryOfARevokedDeviceInACatalogThatReachesTheBoundary(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	a.append(a.phone, "Notes")
	head := a.append(a.laptop, "Journal")
	authors := a.revokePhone(t, []identity.LogPosition{getPosition(syncprotocol.GetCatalogLogID(), head)})

	if err := vaultlink.CheckCatalog(a.entries, authors, cloud.CatalogFormat{}, syncprotocol.GetCatalogLogID()); err != nil {
		t.Errorf("error = %v, want the entry of the phone below the boundary the laptop wrote accepted", err)
	}
}

func TestCheckCatalog_RefusesAnotherEntryOfAnActiveDeviceAtTheBoundaryOfARevokedDevice(t *testing.T) {
	t.Parallel()
	a := newAccount(t)
	first := a.append(a.phone, "Notes")
	head := a.append(a.laptop, "Journal")
	authors := a.revokePhone(t, []identity.LogPosition{getPosition(syncprotocol.GetCatalogLogID(), head)})
	forked := []*vaultlink.CatalogEntry{first, a.newEntry(first, a.laptop, "Diary")}

	err := vaultlink.CheckCatalog(forked, authors, cloud.CatalogFormat{}, syncprotocol.GetCatalogLogID())

	if !errors.Is(err, vaultlink.ErrInvalidCatalog) {
		t.Errorf("error = %v, want ErrInvalidCatalog for a catalog whose entry at the boundary version is not the recorded one", err)
	}
}
