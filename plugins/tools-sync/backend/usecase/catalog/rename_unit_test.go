package catalog

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

type fakeRenameLinks struct {
	links       map[domain.VaultID]vaultlink.Link
	readErr     error
	updateErr   error
	updateCalls int
}

func (f *fakeRenameLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if f.readErr != nil {
		return vaultlink.Link{}, f.readErr
	}
	link, ok := f.links[id]
	if !ok {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (f *fakeRenameLinks) WriteLink(_ context.Context, id domain.VaultID, link vaultlink.Link) error {
	f.links[id] = link
	return nil
}

func (f *fakeRenameLinks) UpdateLink(_ context.Context, id domain.VaultID, change func(*vaultlink.Link) error) error {
	f.updateCalls++
	if f.updateErr != nil {
		return f.updateErr
	}
	link := f.links[id]
	if err := change(&link); err != nil {
		return err
	}
	f.links[id] = link
	return nil
}

type fakeRenameCatalog struct {
	entries  []*vaultlink.CatalogEntry
	getCalls int
	getFn    func(call int) ([]*vaultlink.CatalogEntry, error)
	appended []*vaultlink.CatalogEntry
	appendFn func(entry *vaultlink.CatalogEntry) (bool, error)
}

func (f *fakeRenameCatalog) GetEntries(_ context.Context) ([]*vaultlink.CatalogEntry, error) {
	f.getCalls++
	if f.getFn != nil {
		return f.getFn(f.getCalls)
	}
	return append([]*vaultlink.CatalogEntry(nil), f.entries...), nil
}

func (f *fakeRenameCatalog) AppendEntry(_ context.Context, entry *vaultlink.CatalogEntry) (bool, error) {
	f.appended = append(f.appended, entry)
	if f.appendFn != nil {
		return f.appendFn(entry)
	}
	f.entries = append(f.entries, entry)
	return true, nil
}

type renameFixture struct {
	catalog  *fakeRenameCatalog
	chain    *fakeConnectChain
	crypto   *fakeConnectCrypto
	identity *fakeConnectIdentity
	host     *fakeConnectHost
	links    *fakeRenameLinks
	journals *fakeCatalogJournals
	forget   *fakeConnectForgetter
	remoteID []byte
	vaultKey []byte
	uc       *RenameRemoteVault
}

func newRenameFixture(t *testing.T) *renameFixture {
	t.Helper()
	chainBytes, signKey := makeConnectTestChain(t)
	remoteID := bytes.Repeat([]byte{0x2a}, 16)
	vaultKey := bytes.Repeat([]byte{0x6c}, 32)
	crypto := &fakeConnectCrypto{}
	sealed0, later, err := vaultlink.SealKeys(t.Context(), crypto, remoteID, []vaultlink.VaultKey{
		{Epoch: 0, Key: vaultKey},
	})
	if err != nil {
		t.Fatal(err)
	}
	links := &fakeRenameLinks{
		links: map[domain.VaultID]vaultlink.Link{
			"v1": {
				RemoteVaultID: hex.EncodeToString(remoteID),
				SealedKey:     sealed0,
				LaterKeys:     later,
				CatalogName:   "Old Name",
				Kind:          vaultlink.KindOwn,
			},
		},
	}
	f := &renameFixture{
		catalog:  &fakeRenameCatalog{},
		chain:    &fakeConnectChain{chain: chainBytes},
		crypto:   crypto,
		identity: &fakeConnectIdentity{public: session.Identity{DeviceSignKey: signKey, Chain: chainBytes}},
		host: &fakeConnectHost{vaults: []domain.Vault{
			{ID: "v2", Name: "Other", Path: "/vaults/other"},
			{ID: "v1", Name: "New Name", Path: "/vaults/notes"},
		}},
		links:    links,
		journals: &fakeCatalogJournals{journals: map[restore.Kind]restore.Journal{}},
		forget:   &fakeConnectForgetter{},
		remoteID: remoteID,
		vaultKey: vaultKey,
	}
	f.uc = NewRenameRemoteVault(Deps{
		Catalog:  f.catalog,
		Format:   fakeConnectFormat{},
		Chain:    f.chain,
		Crypto:   f.crypto,
		Identity: f.identity,
		Host:     f.host,
		State:    f.links,
		Journals: f.journals,
		Forget:   f.forget,
	})
	return f
}

func (f *renameFixture) addCatalogEntry(t *testing.T, vaultID []byte, body vaultlink.CatalogBody) *vaultlink.CatalogEntry {
	t.Helper()
	plain, err := body.Encode()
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

func TestRenameRemoteVault_ReadLinkError(t *testing.T) {
	f := newRenameFixture(t)
	renamed, err := f.uc.Execute(t.Context(), "missing")
	if renamed || !errors.Is(err, vaultlink.ErrNotConnected) {
		t.Fatalf("got (%v, %v), want (false, ErrNotConnected)", renamed, err)
	}
}

func TestRenameRemoteVault_DropRemovedPaths(t *testing.T) {
	t.Run("invalid remote id hex", func(t *testing.T) {
		f := newRenameFixture(t)
		link := f.links.links["v1"]
		link.RemoteVaultID = "zz-not-hex"
		f.links.links["v1"] = link

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if renamed || err == nil || !strings.Contains(err.Error(), "read the remote id of the link") {
			t.Fatalf("got (%v, %v), want remote id decode error", renamed, err)
		}
	})

	t.Run("catalog read error", func(t *testing.T) {
		f := newRenameFixture(t)
		wantErr := errors.New("catalog read failed")
		f.catalog.getFn = func(int) ([]*vaultlink.CatalogEntry, error) { return nil, wantErr }

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if renamed || !errors.Is(err, wantErr) {
			t.Fatalf("got (%v, %v), want (false, %v)", renamed, err, wantErr)
		}
	})

	t.Run("open body error", func(t *testing.T) {
		f := newRenameFixture(t)
		f.addCatalogEntry(t, f.remoteID, vaultlink.CatalogBody{Name: "Old Name"})
		wantErr := errors.New("open failed")
		f.crypto.openFn = func(_, _ []byte) ([]byte, error) { return nil, wantErr }

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if renamed || !errors.Is(err, wantErr) {
			t.Fatalf("got (%v, %v), want (false, %v)", renamed, err, wantErr)
		}
	})

	t.Run("removed vault forgets and returns ErrNotConnected", func(t *testing.T) {
		f := newRenameFixture(t)
		f.addCatalogEntry(t, f.remoteID, vaultlink.CatalogBody{Name: "Old Name"})
		f.addCatalogEntry(t, f.remoteID, vaultlink.CatalogBody{Removed: true})

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if renamed || !errors.Is(err, vaultlink.ErrNotConnected) {
			t.Fatalf("got (%v, %v), want (false, ErrNotConnected)", renamed, err)
		}
		if len(f.forget.forgotten) != 1 || f.forget.forgotten[0] != "v1" {
			t.Errorf("forgotten = %v, want [v1]", f.forget.forgotten)
		}
	})

	t.Run("removed vault forget error", func(t *testing.T) {
		f := newRenameFixture(t)
		f.addCatalogEntry(t, f.remoteID, vaultlink.CatalogBody{Removed: true})
		wantErr := errors.New("forget failed")
		f.forget.err = wantErr

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if renamed || !errors.Is(err, wantErr) {
			t.Fatalf("got (%v, %v), want (false, %v)", renamed, err, wantErr)
		}
	})
}

func TestRenameRemoteVault_HostAndNoOpCases(t *testing.T) {
	t.Run("host get vaults error", func(t *testing.T) {
		f := newRenameFixture(t)
		wantErr := errors.New("host list failed")
		f.host.listErr = wantErr

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if renamed || !errors.Is(err, wantErr) {
			t.Fatalf("got (%v, %v), want (false, %v)", renamed, err, wantErr)
		}
	})

	t.Run("unchanged name returns false nil", func(t *testing.T) {
		f := newRenameFixture(t)
		f.host.vaults = []domain.Vault{{ID: "v1", Name: "Old Name"}}

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if renamed || err != nil {
			t.Fatalf("got (%v, %v), want (false, nil)", renamed, err)
		}
		if len(f.catalog.appended) != 0 || f.links.updateCalls != 0 {
			t.Errorf("unexpected append=%d update=%d", len(f.catalog.appended), f.links.updateCalls)
		}
	})

	t.Run("vault absent from host list returns false nil", func(t *testing.T) {
		f := newRenameFixture(t)
		f.host.vaults = []domain.Vault{{ID: "v2", Name: "Other"}}

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if renamed || err != nil {
			t.Fatalf("got (%v, %v), want (false, nil)", renamed, err)
		}
	})
}

func TestRenameRemoteVault_SuccessPreservesKeysAndUpdatesLink(t *testing.T) {
	f := newRenameFixture(t)
	otherID := bytes.Repeat([]byte{0x99}, 16)
	existingKeys := []vaultlink.VaultKey{
		{Epoch: 0, Key: f.vaultKey},
		{Epoch: 1, Key: bytes.Repeat([]byte{0x7d}, 32)},
	}
	f.addCatalogEntry(t, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Initial", Key: f.vaultKey})
	f.addCatalogEntry(t, otherID, vaultlink.CatalogBody{LocalID: "v2", Name: "Other"})
	prev := f.addCatalogEntry(t, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Old Name", Key: f.vaultKey, Keys: existingKeys})

	renamed, err := f.uc.Execute(t.Context(), "v1")
	if !renamed || err != nil {
		t.Fatalf("got (%v, %v), want (true, nil)", renamed, err)
	}
	if len(f.catalog.appended) != 1 {
		t.Fatalf("appended = %d, want 1", len(f.catalog.appended))
	}
	entry := f.catalog.appended[0]
	if !bytes.Equal(entry.VaultID, f.remoteID) || entry.IsCreatingVault || entry.Version != 4 {
		t.Errorf("unexpected entry metadata: %+v", entry)
	}
	wantPrev := (fakeConnectFormat{}).GetEntryID(prev)
	if !bytes.Equal(entry.PrevHash, wantPrev[:]) {
		t.Errorf("PrevHash mismatch")
	}
	plain, err := f.crypto.OpenData(t.Context(), vaultlink.GetCatalogContext(entry.VaultID, entry.Version), entry.EncryptedBody)
	if err != nil {
		t.Fatalf("open appended body: %v", err)
	}
	body, err := vaultlink.ParseCatalogBody(plain)
	if err != nil {
		t.Fatalf("parse appended body: %v", err)
	}
	if body.LocalID != "v1" || body.Name != "New Name" || body.Removed {
		t.Errorf("unexpected body: %+v", body)
	}
	if !bytes.Equal(body.Key, f.vaultKey) {
		t.Errorf("body.Key mismatch")
	}
	if len(body.Keys) != 2 || body.Keys[1].Epoch != 1 {
		t.Errorf("body.Keys = %+v, want preserved 2 keys", body.Keys)
	}
	if f.links.links["v1"].CatalogName != "New Name" || f.links.updateCalls != 1 {
		t.Errorf("link CatalogName=%q updateCalls=%d", f.links.links["v1"].CatalogName, f.links.updateCalls)
	}
}

func TestRenameRemoteVault_SuccessWhenCatalogHasNoPriorEntry(t *testing.T) {
	f := newRenameFixture(t)
	renamed, err := f.uc.Execute(t.Context(), "v1")
	if !renamed || err != nil {
		t.Fatalf("got (%v, %v), want (true, nil)", renamed, err)
	}
	if len(f.catalog.appended) != 1 {
		t.Fatalf("appended = %d, want 1", len(f.catalog.appended))
	}
	entry := f.catalog.appended[0]
	plain, err := f.crypto.OpenData(t.Context(), vaultlink.GetCatalogContext(entry.VaultID, entry.Version), entry.EncryptedBody)
	if err != nil {
		t.Fatalf("open body: %v", err)
	}
	body, err := vaultlink.ParseCatalogBody(plain)
	if err != nil {
		t.Fatalf("parse body: %v", err)
	}
	if body.Name != "New Name" || len(body.Keys) != 0 || !bytes.Equal(body.Key, f.vaultKey) {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestRenameRemoteVault_RenameStepErrors(t *testing.T) {
	t.Run("open keys error", func(t *testing.T) {
		f := newRenameFixture(t)
		wantErr := errors.New("open key failed")
		f.crypto.openFn = func(_, _ []byte) ([]byte, error) { return nil, wantErr }

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if !renamed || !errors.Is(err, wantErr) {
			t.Fatalf("got (%v, %v), want (true, %v)", renamed, err, wantErr)
		}
	})

	t.Run("readKeys catalog error on second read", func(t *testing.T) {
		f := newRenameFixture(t)
		wantErr := errors.New("second read failed")
		f.catalog.getFn = func(call int) ([]*vaultlink.CatalogEntry, error) {
			if call == 2 {
				return nil, wantErr
			}
			return nil, nil
		}

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if !renamed || !errors.Is(err, wantErr) {
			t.Fatalf("got (%v, %v), want (true, %v)", renamed, err, wantErr)
		}
	})

	t.Run("append error skips UpdateLink", func(t *testing.T) {
		f := newRenameFixture(t)
		wantErr := errors.New("append failed")
		f.catalog.appendFn = func(*vaultlink.CatalogEntry) (bool, error) { return false, wantErr }

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if !renamed || !errors.Is(err, wantErr) {
			t.Fatalf("got (%v, %v), want (true, %v)", renamed, err, wantErr)
		}
		if f.links.updateCalls != 0 {
			t.Errorf("updateCalls = %d, want 0", f.links.updateCalls)
		}
	})

	t.Run("update link error", func(t *testing.T) {
		f := newRenameFixture(t)
		wantErr := errors.New("update link failed")
		f.links.updateErr = wantErr

		renamed, err := f.uc.Execute(t.Context(), "v1")
		if !renamed || !errors.Is(err, wantErr) {
			t.Fatalf("got (%v, %v), want (true, %v)", renamed, err, wantErr)
		}
	})
}

func TestGetLastEntry_ReturnsLatestMatchingEntry(t *testing.T) {
	idA := bytes.Repeat([]byte{0x01}, 16)
	idB := bytes.Repeat([]byte{0x02}, 16)
	e1 := &vaultlink.CatalogEntry{Version: 1, VaultID: idA}
	e2 := &vaultlink.CatalogEntry{Version: 2, VaultID: idB}
	e3 := &vaultlink.CatalogEntry{Version: 3, VaultID: idA}

	if got := getLastEntry([]*vaultlink.CatalogEntry{e1, e2, e3}, idA); got != e3 {
		t.Fatalf("got %v, want e3", got)
	}
	if got := getLastEntry([]*vaultlink.CatalogEntry{e1, e2, e3}, idB); got != e2 {
		t.Fatalf("got %v, want e2", got)
	}
	if got := getLastEntry([]*vaultlink.CatalogEntry{e1, e2}, bytes.Repeat([]byte{0x03}, 16)); got != nil {
		t.Fatalf("got %v, want nil", got)
	}
}
