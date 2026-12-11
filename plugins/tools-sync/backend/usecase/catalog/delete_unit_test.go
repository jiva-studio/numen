package catalog

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog/cataloglog"
)

type fakeShareCloser struct {
	vaults []domain.VaultID
	err    error
	errOn  domain.VaultID
}

func (f *fakeShareCloser) Execute(_ context.Context, id domain.VaultID) error {
	f.vaults = append(f.vaults, id)
	if f.err != nil && (f.errOn == "" || f.errOn == id) {
		return f.err
	}
	return nil
}

type fakeDeleteChallenges struct {
	challenge session.Challenge
	err       error
	gotKey    []byte
	gotVault  []byte
	calls     int
}

func (f *fakeDeleteChallenges) GetAccountDeleteChallenge(_ context.Context, _ []byte) (session.Challenge, error) {
	return session.Challenge{}, nil
}

func (f *fakeDeleteChallenges) GetVaultDeleteChallenge(_ context.Context, deviceSignKey, vaultID []byte) (session.Challenge, error) {
	f.calls++
	f.gotKey = append([]byte(nil), deviceSignKey...)
	f.gotVault = append([]byte(nil), vaultID...)
	if f.err != nil {
		return session.Challenge{}, f.err
	}
	return f.challenge, nil
}

type fakeDeleteLocker struct {
	lockOrder   []domain.VaultID
	unlockOrder []domain.VaultID
	failOn      domain.VaultID
	err         error
}

func (f *fakeDeleteLocker) LockVault(_ context.Context, id domain.VaultID) (func(), error) {
	f.lockOrder = append(f.lockOrder, id)
	if f.err != nil && (f.failOn == "" || f.failOn == id) {
		return nil, f.err
	}
	return func() { f.unlockOrder = append(f.unlockOrder, id) }, nil
}

func (f *fakeDeleteLocker) LockPass(ctx context.Context, id domain.VaultID) (context.Context, func(), error) {
	unlock, err := f.LockVault(ctx, id)
	return ctx, unlock, err
}

func (f *fakeDeleteLocker) CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error) {
	return f.LockVault(ctx, id)
}

func (f *fakeDeleteLocker) IsLocked(domain.VaultID) bool { return false }

type deleteFixture struct {
	catalog    *fakeConnectCatalog
	chain      *fakeConnectChain
	crypto     *fakeConnectCrypto
	identity   *fakeConnectIdentity
	host       *fakeConnectHost
	links      *fakeConnectLinks
	journals   *fakeCatalogJournals
	cloud      *fakeCloudVaults
	challenges *fakeDeleteChallenges
	forget     *fakeConnectForgetter
	locker     *fakeDeleteLocker
	shares     *fakeShareCloser
	uc         *DeleteCloudVault
}

func newDeleteFixture(t *testing.T) *deleteFixture {
	t.Helper()
	chainBytes, signKey := makeConnectTestChain(t)
	f := &deleteFixture{
		catalog:  &fakeConnectCatalog{},
		chain:    &fakeConnectChain{chain: chainBytes},
		crypto:   &fakeConnectCrypto{},
		identity: &fakeConnectIdentity{public: session.Identity{DeviceSignKey: signKey, Chain: chainBytes}},
		host: &fakeConnectHost{vaults: []domain.Vault{
			{ID: "v3", Name: "Third", Path: "/vaults/third"},
			{ID: "v2", Name: "Other", Path: "/vaults/other"},
			{ID: "v1", Name: "First", Path: "/vaults/first"},
		}},
		links:    newFakeConnectLinks(),
		journals: &fakeCatalogJournals{journals: map[restore.Kind]restore.Journal{}},
		cloud:    &fakeCloudVaults{},
		challenges: &fakeDeleteChallenges{
			challenge: session.Challenge{
				ID:      []byte("challenge-0001"),
				Message: []byte("delete-challenge-msg"),
			},
		},
		forget: &fakeConnectForgetter{},
		locker: &fakeDeleteLocker{},
		shares: &fakeShareCloser{},
	}
	f.uc = NewDeleteCloudVault(Deps{
		Log: cataloglog.NewLog(cataloglog.Deps{
			Catalog: f.catalog, Format: fakeConnectFormat{}, Bodies: syncformat.NewCatalogBodies(), Chain: f.chain, Crypto: f.crypto, Identity: f.identity,
			Journals: f.journals,
		}),
		Crypto:     f.crypto,
		Identity:   f.identity,
		Host:       f.host,
		State:      f.links,
		Cloud:      f.cloud,
		Challenges: f.challenges,
		Forget:     f.forget,
		Locker:     f.locker,
	}, f.shares)
	return f
}

func (f *deleteFixture) addCatalogEntry(t *testing.T, vaultID []byte, body vaultlink.CatalogBody) {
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
}

func TestDeleteCloudVault_InvalidHexReturnsUnknownRemoteVault(t *testing.T) {
	f := newDeleteFixture(t)
	err := f.uc.Execute(t.Context(), "not-hex!!")
	if !errors.Is(err, ErrUnknownRemoteVault) {
		t.Fatalf("err = %v, want ErrUnknownRemoteVault", err)
	}
}

func TestDeleteCloudVault_SuccessSortsLocksMarksRemovedDeletesAndForgets(t *testing.T) {
	f := newDeleteFixture(t)
	targetID := bytes.Repeat([]byte{0x12}, 16)
	otherID := bytes.Repeat([]byte{0x34}, 16)
	targetHex := hex.EncodeToString(targetID)

	f.addCatalogEntry(t, targetID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: bytes.Repeat([]byte{0x77}, 32)})
	f.links.links["v3"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
	f.links.links["v1"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
	f.links.links["v2"] = vaultlink.Link{RemoteVaultID: hex.EncodeToString(otherID), Kind: vaultlink.KindOwn}

	var signedMessages [][]byte
	wantSig := bytes.Repeat([]byte{0x6b}, 64)
	f.identity.signFn = func(msg []byte) ([]byte, error) {
		signedMessages = append(signedMessages, append([]byte(nil), msg...))
		return wantSig, nil
	}

	if err := f.uc.Execute(t.Context(), targetHex); err != nil {
		t.Fatalf("Execute err = %v", err)
	}

	wantOrder := []domain.VaultID{"v1", "v3"}
	if !slices.Equal(f.locker.lockOrder, wantOrder) {
		t.Errorf("lockOrder = %v, want %v", f.locker.lockOrder, wantOrder)
	}
	wantUnlock := []domain.VaultID{"v3", "v1"}
	if !slices.Equal(f.locker.unlockOrder, wantUnlock) {
		t.Errorf("unlockOrder = %v, want %v", f.locker.unlockOrder, wantUnlock)
	}
	if !slices.Equal(f.shares.vaults, wantOrder) {
		t.Errorf("shares closed = %v, want %v", f.shares.vaults, wantOrder)
	}
	if !bytes.Equal(f.challenges.gotKey, f.identity.public.DeviceSignKey) || !bytes.Equal(f.challenges.gotVault, targetID) {
		t.Errorf("challenge args mismatch")
	}
	if len(signedMessages) == 0 || !bytes.Equal(signedMessages[0], f.challenges.challenge.Message) {
		t.Errorf("first signed message should be challenge message")
	}
	if len(f.catalog.appended) != 1 {
		t.Fatalf("appended entries = %d, want 1", len(f.catalog.appended))
	}
	appended := f.catalog.appended[0]
	if !bytes.Equal(appended.VaultID, targetID) || appended.IsCreatingVault {
		t.Errorf("appended entry VaultID/IsCreatingVault mismatch: %+v", appended)
	}
	plain, err := f.crypto.OpenData(t.Context(), vaultlink.GetCatalogContext(appended.VaultID, appended.Version), appended.EncryptedBody)
	if err != nil {
		t.Fatalf("open appended body: %v", err)
	}
	body, err := syncformat.NewCatalogBodies().ParseCatalogBody(plain)
	if err != nil {
		t.Fatalf("parse appended body: %v", err)
	}
	if !body.Removed {
		t.Errorf("appended body.Removed = false, want true")
	}
	if f.cloud.deleteCalled != 1 || !bytes.Equal(f.cloud.deletedID, targetID) || !bytes.Equal(f.cloud.deletedChal, f.challenges.challenge.ID) || !bytes.Equal(f.cloud.deletedSig, wantSig) {
		t.Errorf("cloud delete call mismatch: called=%d", f.cloud.deleteCalled)
	}
	if !slices.Equal(f.forget.forgotten, wantOrder) {
		t.Errorf("forgotten = %v, want %v", f.forget.forgotten, wantOrder)
	}
}

func TestDeleteCloudVault_ExecuteHeldSkipsLockingHeldVault(t *testing.T) {
	f := newDeleteFixture(t)
	targetID := bytes.Repeat([]byte{0x15}, 16)
	targetHex := hex.EncodeToString(targetID)
	f.links.links["v1"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
	f.links.links["v3"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}

	if err := f.uc.ExecuteHeld(t.Context(), targetHex, "v1"); err != nil {
		t.Fatalf("ExecuteHeld err = %v", err)
	}
	if !slices.Equal(f.locker.lockOrder, []domain.VaultID{"v3"}) {
		t.Errorf("lockOrder = %v, want [v3]", f.locker.lockOrder)
	}
	if !slices.Equal(f.locker.unlockOrder, []domain.VaultID{"v3"}) {
		t.Errorf("unlockOrder = %v, want [v3]", f.locker.unlockOrder)
	}
	if !slices.Equal(f.shares.vaults, []domain.VaultID{"v1", "v3"}) {
		t.Errorf("shares = %v, want [v1 v3]", f.shares.vaults)
	}
	if !slices.Equal(f.forget.forgotten, []domain.VaultID{"v1", "v3"}) {
		t.Errorf("forgotten = %v, want [v1 v3]", f.forget.forgotten)
	}
}

func TestDeleteCloudVault_UnknownOrAlreadyRemovedCatalogSkipsAppend(t *testing.T) {
	t.Run("not in catalog", func(t *testing.T) {
		f := newDeleteFixture(t)
		targetID := bytes.Repeat([]byte{0x16}, 16)
		if err := f.uc.Execute(t.Context(), hex.EncodeToString(targetID)); err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if len(f.catalog.appended) != 0 {
			t.Errorf("appended = %d, want 0", len(f.catalog.appended))
		}
		if f.cloud.deleteCalled != 1 {
			t.Errorf("deleteCalled = %d, want 1", f.cloud.deleteCalled)
		}
	})

	t.Run("already marked removed", func(t *testing.T) {
		f := newDeleteFixture(t)
		targetID := bytes.Repeat([]byte{0x17}, 16)
		f.addCatalogEntry(t, targetID, vaultlink.CatalogBody{Removed: true})

		if err := f.uc.Execute(t.Context(), hex.EncodeToString(targetID)); err != nil {
			t.Fatalf("Execute err = %v", err)
		}
		if len(f.catalog.appended) != 0 {
			t.Errorf("appended = %d, want 0", len(f.catalog.appended))
		}
		if f.cloud.deleteCalled != 1 {
			t.Errorf("deleteCalled = %d, want 1", f.cloud.deleteCalled)
		}
	})
}

func TestDeleteCloudVault_ErrorPaths(t *testing.T) {
	targetID := bytes.Repeat([]byte{0x18}, 16)
	targetHex := hex.EncodeToString(targetID)

	t.Run("list linked vaults error", func(t *testing.T) {
		f := newDeleteFixture(t)
		wantErr := errors.New("host list failed")
		f.host.listErr = wantErr
		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("lock failure unlocks earlier vaults", func(t *testing.T) {
		f := newDeleteFixture(t)
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
		f.links.links["v3"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
		wantErr := errors.New("lock failed")
		f.locker.failOn = "v3"
		f.locker.err = wantErr

		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if !slices.Equal(f.locker.unlockOrder, []domain.VaultID{"v1"}) {
			t.Errorf("unlockOrder = %v, want [v1]", f.locker.unlockOrder)
		}
		if len(f.shares.vaults) != 0 || f.cloud.deleteCalled != 0 {
			t.Errorf("should stop before closing shares or deleting")
		}
	})

	t.Run("share closer error", func(t *testing.T) {
		f := newDeleteFixture(t)
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
		wantErr := errors.New("close share failed")
		f.shares.err = wantErr

		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if f.challenges.calls != 0 || f.cloud.deleteCalled != 0 {
			t.Errorf("should stop after share closer failure")
		}
	})

	t.Run("identity error in signDelete", func(t *testing.T) {
		f := newDeleteFixture(t)
		wantErr := errors.New("identity failed")
		f.identity.pubErr = wantErr
		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("challenge error in signDelete", func(t *testing.T) {
		f := newDeleteFixture(t)
		wantErr := errors.New("challenge failed")
		f.challenges.err = wantErr
		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("sign error in signDelete", func(t *testing.T) {
		f := newDeleteFixture(t)
		wantErr := errors.New("sign failed")
		f.identity.signFn = func([]byte) ([]byte, error) { return nil, wantErr }
		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("markRemoved catalog read error", func(t *testing.T) {
		f := newDeleteFixture(t)
		wantErr := errors.New("catalog read failed")
		f.catalog.getErr = wantErr
		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if f.cloud.deleteCalled != 0 {
			t.Errorf("should not call cloud delete when markRemoved fails")
		}
	})

	t.Run("markRemoved openBody error", func(t *testing.T) {
		f := newDeleteFixture(t)
		f.addCatalogEntry(t, targetID, vaultlink.CatalogBody{Name: "Notes"})
		wantErr := errors.New("open failed")
		f.crypto.openFn = func(_, _ []byte) ([]byte, error) { return nil, wantErr }
		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("markRemoved append error", func(t *testing.T) {
		f := newDeleteFixture(t)
		f.addCatalogEntry(t, targetID, vaultlink.CatalogBody{Name: "Notes"})
		wantErr := errors.New("append failed")
		f.catalog.appendFn = func(*vaultlink.CatalogEntry) (bool, error) { return false, wantErr }
		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if f.cloud.deleteCalled != 0 {
			t.Errorf("should not call cloud delete when append fails")
		}
	})

	t.Run("cloud delete error", func(t *testing.T) {
		f := newDeleteFixture(t)
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
		wantErr := errors.New("server delete failed")
		f.cloud.deleteErr = wantErr
		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		if len(f.forget.forgotten) != 0 {
			t.Errorf("should not forget vaults when cloud delete fails")
		}
	})

	t.Run("forget error", func(t *testing.T) {
		f := newDeleteFixture(t)
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
		wantErr := errors.New("forget failed")
		f.forget.err = wantErr
		if err := f.uc.Execute(t.Context(), targetHex); !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
	})

	t.Run("a vault that cannot be forgotten leaves the others forgotten", func(t *testing.T) {
		f := newDeleteFixture(t)
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
		f.links.links["v2"] = vaultlink.Link{RemoteVaultID: targetHex, Kind: vaultlink.KindOwn}
		f.forget.err = errors.New("forget failed")
		if err := f.uc.Execute(t.Context(), targetHex); err == nil {
			t.Fatal("Execute returned no error")
		}
		if !slices.Equal(f.forget.forgotten, []domain.VaultID{"v1", "v2"}) {
			t.Errorf("forgotten = %v, want [v1 v2]: the failure of the first stopped the second", f.forget.forgotten)
		}
	})
}
