package rotatevaultkeys

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
)

func TestExecute_SkipsWhenIdentityUnavailableEpochZeroOrRevoked(t *testing.T) {
	t.Parallel()

	t.Run("identity error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("no identity service")
		f.identity.getErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if !errors.Is(err, wantErr) || rotated != 0 || f.host.calls != 0 {
			t.Fatalf("got (%d, %v), host calls = %d, want (0, %v) and 0 host calls", rotated, err, f.host.calls, wantErr)
		}
	})

	t.Run("epoch zero", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 0)

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 || f.host.calls != 0 {
			t.Fatalf("got (%d, %v), host calls = %d, want (0, nil) and 0 host calls", rotated, err, f.host.calls)
		}
	})

	t.Run("revoked device", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 2)
		f.identity.identity.IsRevoked = true

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 || f.host.calls != 0 {
			t.Fatalf("got (%d, %v), host calls = %d, want (0, nil) and 0 host calls", rotated, err, f.host.calls)
		}
	})
}

func TestExecute_ReturnsErrorWhenHostGetVaultsFails(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	wantErr := errors.New("host down")
	f.host.err = wantErr

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if !errors.Is(err, wantErr) || rotated != 0 {
		t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
	}
}

func TestExecute_RotatesConnectedVaultsAndSkipsUnconnectedOrUpToDate(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 2)
	remote2 := bytes.Repeat([]byte{0x22}, 16)
	remote3 := bytes.Repeat([]byte{0x33}, 16)
	sealed2, err := f.crypto.SealData(t.Context(), vaultlink.GetStateKeyContext(remote2), f.key0)
	if err != nil {
		t.Fatal(err)
	}
	sealed3, err := f.crypto.SealData(t.Context(), vaultlink.GetStateKeyContext(remote3), f.key0)
	if err != nil {
		t.Fatal(err)
	}
	sealed3Epoch2, err := f.crypto.SealData(t.Context(), vaultlink.GetEpochKeyContext(remote3, 2), bytes.Repeat([]byte{0x44}, keySize))
	if err != nil {
		t.Fatal(err)
	}
	f.host.vaults = []domain.Vault{
		{ID: "v1", Name: "Notes"},
		{ID: "unconnected", Name: "LocalOnly"},
		{ID: "already-rotated", Name: "UpToDate"},
		{ID: "v2", Name: "Work"},
	}
	f.links.links["already-rotated"] = vaultlink.Link{
		RemoteVaultID: hex.EncodeToString(remote3),
		SealedKey:     sealed3,
		LaterKeys:     []vaultlink.SealedKey{{Epoch: 1, Sealed: sealed3Epoch2}, {Epoch: 2, Sealed: sealed3Epoch2}},
	}
	f.links.links["v2"] = vaultlink.Link{
		RemoteVaultID: hex.EncodeToString(remote2),
		SealedKey:     sealed2,
	}
	f.addSignedEntry(t, remote2, vaultlink.CatalogBody{LocalID: "v2", Name: "Work", Key: f.key0}, true)

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 2 {
		t.Fatalf("got (%d, %v), want (2, nil)", rotated, err)
	}
	if len(f.catalog.appended) != 2 {
		t.Fatalf("appended %d entries, want 2", len(f.catalog.appended))
	}
	if got := f.links.links["v1"].LaterKeys; len(got) != 1 || got[0].Epoch != 2 {
		t.Errorf("v1 later keys = %+v, want epoch 2", got)
	}
	if got := f.links.links["v2"].LaterKeys; len(got) != 1 || got[0].Epoch != 2 {
		t.Errorf("v2 later keys = %+v, want epoch 2", got)
	}
}

func TestExecute_ReturnsPartialCountWhenLaterVaultFails(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	wantErr := errors.New("corrupt link")
	f.host.vaults = []domain.Vault{{ID: "v1"}, {ID: "v2"}, {ID: "v3"}}
	f.links.readErr["v2"] = wantErr

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if !errors.Is(err, wantErr) || rotated != 1 {
		t.Fatalf("got (%d, %v), want (1, %v)", rotated, err, wantErr)
	}
}

func TestExecute_RejectsInvalidRemoteVaultIDHex(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "not-valid-hex!"}

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err == nil || rotated != 0 {
		t.Fatalf("got (%d, %v), want hex decode error", rotated, err)
	}
}

func TestExecute_SkipsAVaultWithAKeyOfTheAccountEpochOrALaterOneWithoutServerCalls(t *testing.T) {
	t.Parallel()
	for _, epoch := range []uint32{1, 3} {
		f := newRotateFixture(t, 1)
		link := f.links.links["v1"]
		link.LaterKeys = []vaultlink.SealedKey{{Epoch: epoch, Sealed: []byte("sealed")}}
		f.links.links["v1"] = link

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 {
			t.Fatalf("epoch %d: got (%d, %v), want (0, nil)", epoch, rotated, err)
		}
		if f.chain.calls != 0 || f.catalog.getCalls != 0 {
			t.Errorf("epoch %d: chain calls = %d, catalog calls = %d, want 0", epoch, f.chain.calls, f.catalog.getCalls)
		}
	}
}

func TestExecute_UsesLastCatalogEntryAndNextCatalogVersion(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 2)
	otherVault := bytes.Repeat([]byte{0x99}, 16)
	key1 := bytes.Repeat([]byte{0x55}, keySize)
	f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{
		LocalID: "v1",
		Name:    "Notes Renamed",
		Key:     f.key0,
		Keys:    []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 1, Key: key1}},
	}, false)
	otherEntry := f.addSignedEntry(t, otherVault, vaultlink.CatalogBody{LocalID: "other", Name: "Other", Key: f.key0}, true)
	expectedPrev := f.format.GetEntryID(otherEntry)

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 1 {
		t.Fatalf("got (%d, %v), want (1, nil)", rotated, err)
	}
	if len(f.catalog.appended) != 1 {
		t.Fatalf("appended = %d, want 1", len(f.catalog.appended))
	}
	appended := f.catalog.appended[0]
	if appended.Version != 4 {
		t.Errorf("version = %d, want 4", appended.Version)
	}
	if !bytes.Equal(appended.PrevHash, expectedPrev[:]) {
		t.Errorf("prevHash = %x, want %x", appended.PrevHash, expectedPrev[:])
	}
	if appended.IsCreatingVault {
		t.Error("IsCreatingVault = true, want false")
	}
	plain, err := f.crypto.OpenData(t.Context(), vaultlink.GetCatalogContext(f.remoteID, appended.Version), appended.EncryptedBody)
	if err != nil {
		t.Fatal(err)
	}
	body, err := syncformat.NewCatalogBodies().ParseCatalogBody(plain)
	if err != nil {
		t.Fatal(err)
	}
	if body.Name != "Notes Renamed" || body.LocalID != "v1" || body.Removed {
		t.Errorf("body = %+v, want preserved name/localID and Removed=false", body)
	}
	if len(body.Keys) != 3 || body.Keys[0].Epoch != 0 || body.Keys[1].Epoch != 1 || body.Keys[2].Epoch != 2 {
		t.Fatalf("keys = %+v, want epochs 0, 1, 2", body.Keys)
	}
	if !bytes.Equal(body.Keys[2].Key, bytes.Repeat([]byte{0x77}, keySize)) {
		t.Errorf("new key = %x, want deterministic random bytes", body.Keys[2].Key)
	}
	keys, err := vaultlink.OpenKeys(t.Context(), f.crypto, f.links.links["v1"])
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 3 || keys[2].Epoch != 2 || !bytes.Equal(keys[2].Key, body.Keys[2].Key) {
		t.Errorf("stored keys = %+v, want 3 keys ending with epoch 2", keys)
	}
}

func TestExecute_HandlesMissingAndRemovedCatalogEntries(t *testing.T) {
	t.Parallel()

	t.Run("vault absent from catalog", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.catalog.entries = nil
		f.addSignedEntry(t, bytes.Repeat([]byte{0x99}, 16), vaultlink.CatalogBody{LocalID: "other", Name: "Other", Key: f.key0}, true)

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 || len(f.catalog.appended) != 0 {
			t.Fatalf("got (%d, %v), appended = %d, want (0, nil) and 0 appended", rotated, err, len(f.catalog.appended))
		}
	})

	t.Run("vault marked removed in catalog", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0, Removed: true}, false)

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 0 || len(f.catalog.appended) != 0 || f.links.updates != 0 {
			t.Fatalf("got (%d, %v), appended = %d, updates = %d, want no changes", rotated, err, len(f.catalog.appended), f.links.updates)
		}
	})
}

func TestExecute_AdoptsExistingKeyAtOrAboveAccountEpochWithoutAppending(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 2)
	key2 := bytes.Repeat([]byte{0x66}, keySize)
	f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{
		LocalID: "v1",
		Name:    "Notes",
		Key:     f.key0,
		Keys:    []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 2, Key: key2}},
	}, false)

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 1 || len(f.catalog.appended) != 0 {
		t.Fatalf("got (%d, %v), appended = %d, want (1, nil) and 0 appended", rotated, err, len(f.catalog.appended))
	}
	if f.links.updates != 1 {
		t.Errorf("link updates = %d, want 1", f.links.updates)
	}
	keys, err := vaultlink.OpenKeys(t.Context(), f.crypto, f.links.links["v1"])
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[1].Epoch != 2 || !bytes.Equal(keys[1].Key, key2) {
		t.Errorf("stored keys = %+v, want adopted epoch 2 key", keys)
	}
}

func TestExecute_ReturnsErrOlderKeyWhenCatalogEpochLagsStoredLink(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 3)
	sealed1, err := f.crypto.SealData(t.Context(), vaultlink.GetEpochKeyContext(f.remoteID, 1), bytes.Repeat([]byte{0x33}, keySize))
	if err != nil {
		t.Fatal(err)
	}
	link := f.links.links["v1"]
	link.LaterKeys = []vaultlink.SealedKey{{Epoch: 1, Sealed: sealed1}}
	f.links.links["v1"] = link

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if !errors.Is(err, ErrOlderKey) || rotated != 0 {
		t.Fatalf("got (%d, %v), want (0, ErrOlderKey)", rotated, err)
	}
}
