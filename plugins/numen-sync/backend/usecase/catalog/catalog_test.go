package catalog

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/catalog/cataloglog"
)

type fakeCloudVaults struct {
	usage        []vaultlink.VaultUsage
	usageErr     error
	deleteErr    error
	deletedID    []byte
	deletedChal  []byte
	deletedSig   []byte
	deleteCalled int
}

func (f *fakeCloudVaults) GetUsage(_ context.Context) ([]vaultlink.VaultUsage, error) {
	if f.usageErr != nil {
		return nil, f.usageErr
	}
	return append([]vaultlink.VaultUsage(nil), f.usage...), nil
}

func (f *fakeCloudVaults) Delete(_ context.Context, vaultID, challengeID, signature []byte) error {
	f.deleteCalled++
	f.deletedID = append([]byte(nil), vaultID...)
	f.deletedChal = append([]byte(nil), challengeID...)
	f.deletedSig = append([]byte(nil), signature...)
	return f.deleteErr
}

type fakeCatalogJournals struct {
	journals   map[restore.Kind]restore.Journal
	readErr    error
	writeErr   error
	writeCalls int
}

func (f *fakeCatalogJournals) ReadJournal(_ context.Context, kind restore.Kind) (restore.Journal, error) {
	if f.readErr != nil {
		return restore.Journal{}, f.readErr
	}
	return f.journals[kind], nil
}

func (f *fakeCatalogJournals) WriteJournal(_ context.Context, journal restore.Journal) error {
	f.writeCalls++
	if f.writeErr != nil {
		return f.writeErr
	}
	if f.journals == nil {
		f.journals = map[restore.Kind]restore.Journal{}
	}
	f.journals[journal.Kind] = journal
	return nil
}

type listFixture struct {
	catalog  *fakeConnectCatalog
	chain    *fakeConnectChain
	crypto   *fakeConnectCrypto
	identity *fakeConnectIdentity
	host     *fakeConnectHost
	links    *fakeConnectLinks
	journals *fakeCatalogJournals
	cloud    *fakeCloudVaults
	deps     Deps
}

func newListFixture(t *testing.T) *listFixture {
	t.Helper()
	chainBytes, signKey := makeConnectTestChain(t)
	f := &listFixture{
		catalog:  &fakeConnectCatalog{},
		chain:    &fakeConnectChain{chain: chainBytes},
		crypto:   &fakeConnectCrypto{},
		identity: &fakeConnectIdentity{public: session.Identity{DeviceSignKey: signKey, Chain: chainBytes}},
		host: &fakeConnectHost{vaults: []domain.Vault{
			{ID: "v1", Name: "Notes", Path: "/vaults/notes"},
			{ID: "v2", Name: "Work", Path: "/vaults/work"},
			{ID: "v3", Name: "Shared", Path: "/vaults/shared"},
		}},
		links:    newFakeConnectLinks(),
		journals: &fakeCatalogJournals{journals: map[restore.Kind]restore.Journal{}},
		cloud:    &fakeCloudVaults{},
	}
	f.deps = Deps{
		Log: cataloglog.NewLog(cataloglog.Deps{
			Catalog: f.catalog, Format: fakeConnectFormat{}, Bodies: syncformat.NewCatalogBodies(), Chain: f.chain, Crypto: f.crypto, Identity: f.identity,
			Journals: f.journals,
		}),
		Crypto:   f.crypto,
		Identity: f.identity,
		Host:     f.host,
		State:    f.links,
		Cloud:    f.cloud,
	}
	return f
}

func (f *listFixture) appendEntry(t *testing.T, vaultID []byte, body vaultlink.CatalogBody) *vaultlink.CatalogEntry {
	t.Helper()
	plain, err := syncformat.NewCatalogBodies().EncodeCatalogBody(body)
	if err != nil {
		t.Fatal(err)
	}
	version := uint64(len(f.catalog.entries)) + 1
	sealed, err := f.crypto.SealData(t.Context(), vaultlink.GetCatalogContext(vaultID, version), plain)
	if err != nil {
		t.Fatal(err)
	}
	entry := &vaultlink.CatalogEntry{
		Version:         version,
		VaultID:         vaultID,
		IsCreatingVault: version == 1,
		AuthorKey:       f.identity.public.DeviceSignKey,
		Signature:       bytes.Repeat([]byte{0x5a}, 64),
		EncryptedBody:   sealed,
	}
	if n := len(f.catalog.entries); n > 0 {
		prev := (fakeConnectFormat{}).GetEntryID(f.catalog.entries[n-1])
		entry.PrevHash = prev[:]
	}
	f.catalog.entries = append(f.catalog.entries, entry)
	return entry
}

func TestListRemoteVaults_EmptyCatalog(t *testing.T) {
	f := newListFixture(t)
	listed, err := NewListRemoteVaults(f.deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("len = %d, want 0", len(listed))
	}
}

func TestListRemoteVaults_MergesVersionsFiltersRemovedAndMarksConnected(t *testing.T) {
	f := newListFixture(t)
	idA := bytes.Repeat([]byte{0x11}, 16)
	idB := bytes.Repeat([]byte{0x22}, 16)
	idC := bytes.Repeat([]byte{0x33}, 16)
	keyBytes := bytes.Repeat([]byte{0x44}, 32)

	f.appendEntry(t, idA, vaultlink.CatalogBody{LocalID: "v1", Name: "Old A", Key: keyBytes})
	f.appendEntry(t, idB, vaultlink.CatalogBody{LocalID: "v2", Name: "Vault B", Key: keyBytes})
	f.appendEntry(t, idC, vaultlink.CatalogBody{LocalID: "v3", Name: "Vault C", Key: keyBytes})
	f.appendEntry(t, idA, vaultlink.CatalogBody{LocalID: "v1", Name: "Renamed A", Key: keyBytes})
	f.appendEntry(t, idC, vaultlink.CatalogBody{Removed: true})

	f.links.links["v1"] = vaultlink.Link{RemoteVaultID: hex.EncodeToString(idA), Kind: vaultlink.KindOwn}
	f.links.links["v3"] = vaultlink.Link{RemoteVaultID: hex.EncodeToString(idB), Kind: vaultlink.KindReceived}
	f.cloud.usage = []vaultlink.VaultUsage{
		{VaultID: idA, UsedBytes: 4096},
		{VaultID: idC, UsedBytes: 999},
	}

	var openContexts [][]byte
	f.crypto.openFn = func(dataContext, sealed []byte) ([]byte, error) {
		openContexts = append(openContexts, append([]byte(nil), dataContext...))
		return bytes.TrimPrefix(sealed, []byte("sealed:")), nil
	}

	listed, err := NewListRemoteVaults(f.deps).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute err = %v", err)
	}
	if len(listed) != 2 {
		t.Fatalf("len = %d, want 2: %+v", len(listed), listed)
	}
	wantA := vaultlink.RemoteVault{
		RemoteID:    hex.EncodeToString(idA),
		Name:        "Renamed A",
		IsConnected: true,
		SizeBytes:   4096,
	}
	wantB := vaultlink.RemoteVault{
		RemoteID:    hex.EncodeToString(idB),
		Name:        "Vault B",
		IsConnected: false,
		SizeBytes:   0,
	}
	if listed[0] != wantA {
		t.Errorf("listed[0] = %+v, want %+v", listed[0], wantA)
	}
	if listed[1] != wantB {
		t.Errorf("listed[1] = %+v, want %+v", listed[1], wantB)
	}
	if f.journals.writeCalls != 1 {
		t.Errorf("journal writeCalls = %d, want 1", f.journals.writeCalls)
	}
	if len(openContexts) != 3 {
		t.Fatalf("openData calls = %d, want 3", len(openContexts))
	}
	if !bytes.Equal(openContexts[0], vaultlink.GetCatalogContext(idA, 4)) {
		t.Errorf("context[0] mismatch for idA version 4")
	}
	if !bytes.Equal(openContexts[1], vaultlink.GetCatalogContext(idB, 2)) {
		t.Errorf("context[1] mismatch for idB version 2")
	}
	if !bytes.Equal(openContexts[2], vaultlink.GetCatalogContext(idC, 5)) {
		t.Errorf("context[2] mismatch for idC version 5")
	}
}

func TestListRemoteVaults_KeepsACachedCatalogLongerThanTheLogOfTheServer(t *testing.T) {
	f := newListFixture(t)
	f.appendEntry(t, bytes.Repeat([]byte{0x11}, 16), vaultlink.CatalogBody{Name: "Notes"})
	f.appendEntry(t, bytes.Repeat([]byte{0x22}, 16), vaultlink.CatalogBody{Name: "Work"})
	if _, err := NewListRemoteVaults(f.deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := f.journals.journals[restore.KindCatalog].Entries; len(got) != 2 || !bytes.HasPrefix(got[0], []byte{1, 0x11}) || !bytes.HasPrefix(got[1], []byte{2, 0x22}) {
		t.Fatalf("cached entries = %x, want both of the server in its order", got)
	}
	f.catalog.entries = f.catalog.entries[:1]

	if _, err := NewListRemoteVaults(f.deps).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := f.journals.journals[restore.KindCatalog].Entries; len(got) != 2 {
		t.Errorf("cached entries = %x, want both kept when the server went back to one", got)
	}
}

func TestListRemoteVaults_ReadErrors(t *testing.T) {
	t.Run("identity error", func(t *testing.T) {
		f := newListFixture(t)
		wantErr := errors.New("identity failed")
		f.identity.pubErr = wantErr
		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("chain error", func(t *testing.T) {
		f := newListFixture(t)
		wantErr := errors.New("chain failed")
		f.chain.err = wantErr
		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("corrupt own chain", func(t *testing.T) {
		f := newListFixture(t)
		f.identity.public.Chain = []byte("bad-chain")
		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if err == nil {
			t.Fatal("expected error for corrupt chain")
		}
	})

	t.Run("catalog get entries error", func(t *testing.T) {
		f := newListFixture(t)
		wantErr := errors.New("catalog read failed")
		f.catalog.getErr = wantErr
		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("invalid catalog check", func(t *testing.T) {
		f := newListFixture(t)
		f.catalog.entries = []*vaultlink.CatalogEntry{{
			Version:   2,
			VaultID:   bytes.Repeat([]byte{0x11}, 16),
			AuthorKey: f.identity.public.DeviceSignKey,
			Signature: bytes.Repeat([]byte{0x5a}, 64),
		}}
		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if !errors.Is(err, ErrInvalidCatalog) {
			t.Fatalf("err = %v, want ErrInvalidCatalog", err)
		}
	})

	t.Run("journal keep error", func(t *testing.T) {
		f := newListFixture(t)
		f.appendEntry(t, bytes.Repeat([]byte{0x11}, 16), vaultlink.CatalogBody{Name: "A"})
		wantErr := errors.New("journal read failed")
		f.journals.readErr = wantErr
		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}

func TestListRemoteVaults_OpenBodyAndDownstreamErrors(t *testing.T) {
	t.Run("open data error", func(t *testing.T) {
		f := newListFixture(t)
		f.appendEntry(t, bytes.Repeat([]byte{0x11}, 16), vaultlink.CatalogBody{Name: "A"})
		wantErr := errors.New("decrypt failed")
		f.crypto.openFn = func(_, _ []byte) ([]byte, error) { return nil, wantErr }

		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if !errors.Is(err, wantErr) || !strings.Contains(err.Error(), "open the body of catalog entry 1") {
			t.Fatalf("err = %v, want wrapped %v", err, wantErr)
		}
	})

	t.Run("corrupt catalog body json", func(t *testing.T) {
		f := newListFixture(t)
		f.appendEntry(t, bytes.Repeat([]byte{0x11}, 16), vaultlink.CatalogBody{Name: "A"})
		f.crypto.openFn = func(_, _ []byte) ([]byte, error) { return []byte("{not-json"), nil }

		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if err == nil {
			t.Fatal("expected parse error for invalid body json")
		}
	})

	t.Run("host get vaults error", func(t *testing.T) {
		f := newListFixture(t)
		wantErr := errors.New("host list failed")
		f.host.listErr = wantErr

		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("read link non-not-connected error", func(t *testing.T) {
		f := newListFixture(t)
		wantErr := errors.New("corrupt link file")
		f.links.readErrs["v1"] = wantErr

		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("cloud usage error", func(t *testing.T) {
		f := newListFixture(t)
		wantErr := errors.New("usage failed")
		f.cloud.usageErr = wantErr

		_, err := NewListRemoteVaults(f.deps).Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})
}

func TestListVaultKeys_ReadsTheKeysAndWritesNoJournal(t *testing.T) {
	f := newListFixture(t)
	id := bytes.Repeat([]byte{0x11}, 16)
	key := bytes.Repeat([]byte{0x44}, 32)
	f.appendEntry(t, id, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: key})

	keys, err := NewListVaultKeys(f.deps).Execute(t.Context(), id)
	if err != nil {
		t.Fatalf("Execute err = %v", err)
	}

	if len(keys) != 1 || !bytes.Equal(keys[0].Key, key) {
		t.Errorf("keys = %+v, want the key of the entry", keys)
	}
	if f.journals.writeCalls != 0 {
		t.Errorf("journal writeCalls = %d, want 0", f.journals.writeCalls)
	}
}

func TestListVaultKeys_ReadsTheKeysOfTheLastEntryOfTheVault(t *testing.T) {
	f := newListFixture(t)
	notes, work := bytes.Repeat([]byte{0x11}, 16), bytes.Repeat([]byte{0x22}, 16)
	first, second := bytes.Repeat([]byte{0x44}, 32), bytes.Repeat([]byte{0x55}, 32)
	f.appendEntry(t, notes, vaultlink.CatalogBody{Name: "Notes", Key: first})
	f.appendEntry(t, notes, vaultlink.CatalogBody{Name: "Notes", Keys: []vaultlink.VaultKey{{Epoch: 0, Key: first}, {Epoch: 1, Key: second}}})
	f.appendEntry(t, work, vaultlink.CatalogBody{Name: "Work", Key: bytes.Repeat([]byte{0x66}, 32)})

	keys, err := NewListVaultKeys(f.deps).Execute(t.Context(), notes)
	if err != nil {
		t.Fatalf("Execute err = %v", err)
	}

	if len(keys) != 2 || !bytes.Equal(keys[0].Key, first) || keys[1].Epoch != 1 || !bytes.Equal(keys[1].Key, second) {
		t.Errorf("keys = %+v, want both keys of the last entry of the vault", keys)
	}
}

func TestListVaultKeys_ReturnsErrUnknownRemoteVaultForAVaultTheCatalogDoesNotHave(t *testing.T) {
	f := newListFixture(t)
	f.appendEntry(t, bytes.Repeat([]byte{0x11}, 16), vaultlink.CatalogBody{Name: "Notes", Key: bytes.Repeat([]byte{0x44}, 32)})

	keys, err := NewListVaultKeys(f.deps).Execute(t.Context(), bytes.Repeat([]byte{0x22}, 16))

	if !errors.Is(err, ErrUnknownRemoteVault) || keys != nil {
		t.Errorf("ListVaultKeys = (%+v, %v), want ErrUnknownRemoteVault", keys, err)
	}
}
