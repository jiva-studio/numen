package endorse

import (
	"bytes"
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type stubCatalog struct {
	ports.CatalogAccess
	entries []*vaultlink.CatalogEntry
}

func (s stubCatalog) GetEntries(context.Context) ([]*vaultlink.CatalogEntry, error) {
	return s.entries, nil
}

type stubCatalogFormat struct{ vaultlink.CatalogFormat }

func (stubCatalogFormat) CheckEntry(*vaultlink.CatalogEntry) error { return nil }

func (stubCatalogFormat) GetEntryID(*vaultlink.CatalogEntry) [32]byte { return [32]byte{} }

func (stubCatalogFormat) GetEntryMessage(*vaultlink.CatalogEntry) []byte { return nil }

func (stubCatalogFormat) VerifySignature(_, _, _ []byte) bool { return true }

type stubChain struct {
	ports.Chain
	stored []byte
}

func (s stubChain) GetAccountChain(context.Context) ([]byte, error) { return s.stored, nil }

type stubCrypto struct{ ports.Crypto }

func (stubCrypto) OpenData(_ context.Context, _, sealed []byte) ([]byte, error) { return sealed, nil }

func newChainOf(t *testing.T, device identity.DeviceKey) []byte {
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
	chain, err := identity.NewChain(recovery, keys, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(recovery, device.Public(), "Laptop", time.Unix(1_700_000_100, 0))
	if err != nil {
		t.Fatal(err)
	}
	return chain.Bytes()
}

func (e *endorseEnv) addVaultsToCatalog(t *testing.T, vaults ...[]byte) {
	t.Helper()
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	e.id.id.Chain, e.id.id.KeyEpoch = newChainOf(t, device), 3
	var entries []*vaultlink.CatalogEntry
	for i, id := range vaults {
		body, err := syncformat.NewCatalogBodies().EncodeCatalogBody(vaultlink.CatalogBody{
			LocalID: "Test", Name: "Test", Key: bytes.Repeat([]byte{0x01}, 32), Keys: e.target.keys, Removed: false,
		})
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, &vaultlink.CatalogEntry{
			Version: uint64(i) + 1, PrevHash: make([]byte, 32), VaultID: id, AuthorKey: device.Public().Sign, Signature: make([]byte, 64), EncryptedBody: body,
		})
	}
	e.deps.Catalog, e.deps.CatalogFormat, e.deps.Crypto = stubCatalog{entries: entries}, stubCatalogFormat{}, stubCrypto{}
	e.deps.Chain = stubChain{stored: e.id.id.Chain}
}

func TestEndorse_SignsTheHeadsInEveryVaultOfTheCatalog(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	other := bytes.Repeat([]byte{0x77}, 16)
	env.addVaultsToCatalog(t, env.remote, other)
	env.revs.getPageFn = func(_ int, vaultID []byte, _ uint64, _ uint32) (note.RevisionPage, error) {
		for _, commit := range env.revs.commitCalls {
			if bytes.Equal(commit.vaultID, vaultID) {
				return note.RevisionPage{}, nil
			}
		}
		head := env.buildStoredRevision(bytes.Clone(vaultID), []byte("list"), env.revokedKey, 1, false)
		return note.RevisionPage{Changes: []*note.StoredRevision{head}, NextSeq: 1}, nil
	}

	if err := NewEndorse(env.deps).Execute(t.Context(), [][]byte{env.revokedKey}); err != nil {
		t.Fatalf("Execute = %v, want nil", err)
	}

	if len(env.revs.commitCalls) != 2 || !bytes.Equal(env.revs.commitCalls[0].vaultID, env.remote) || !bytes.Equal(env.revs.commitCalls[1].vaultID, other) {
		t.Errorf("commits = %+v, want one in each vault of the catalog", env.revs.commitCalls)
	}
}

func TestEndorse_AddsNoKeyToAVaultAtTheEpochOfTheAccount(t *testing.T) {
	t.Parallel()
	env := newEndorseEnv()
	rotation := &stubRotation{}
	env.target.keyEpoch = 3
	env.deps.Rotation = rotation
	env.stageHeadOf(t, [32]byte(env.target.keys[0].Key), "Shopping list.md")

	if err := NewEndorse(env.deps).confirmVault(t.Context(), env.target, env.ownKey, [][]byte{env.revokedKey}); err != nil {
		t.Fatalf("confirmVault = %v, want nil", err)
	}

	if rotation.calls != 0 || len(env.revs.commitCalls) != 1 {
		t.Errorf("%d rotations and %d commits, want the head signed with the key the vault has", rotation.calls, len(env.revs.commitCalls))
	}
}
