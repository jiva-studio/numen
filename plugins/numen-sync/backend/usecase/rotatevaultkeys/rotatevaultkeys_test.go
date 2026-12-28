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

func TestExecute_RetriesAppendConflictUpToMaxTries(t *testing.T) {
	t.Parallel()

	t.Run("succeeds on third try", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.catalog.commitSeq = []bool{false, false, true}

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 1 {
			t.Fatalf("got (%d, %v), want (1, nil)", rotated, err)
		}
		if f.catalog.appendCall != maxTries {
			t.Errorf("append calls = %d, want %d", f.catalog.appendCall, maxTries)
		}
	})

	t.Run("returns ErrCatalogBusy after exhausting retries", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.catalog.commitSeq = []bool{false, false, false}

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if !errors.Is(err, ErrCatalogBusy) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, ErrCatalogBusy)", rotated, err)
		}
		if f.catalog.appendCall != maxTries {
			t.Errorf("append calls = %d, want %d", f.catalog.appendCall, maxTries)
		}
	})

	t.Run("adopts winner key on retry after conflict", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		winnerKey := bytes.Repeat([]byte{0xAA}, keySize)
		f.catalog.appendFn = func(*vaultlink.CatalogEntry) (bool, error) {
			f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{
				LocalID: "v1",
				Name:    "Notes",
				Key:     f.key0,
				Keys:    []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 1, Key: winnerKey}},
			}, false)
			return false, nil
		}

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

		if err != nil || rotated != 1 {
			t.Fatalf("got (%d, %v), want (1, nil)", rotated, err)
		}
		if f.catalog.appendCall != 1 {
			t.Errorf("append calls = %d, want 1", f.catalog.appendCall)
		}
		keys, err := vaultlink.OpenKeys(t.Context(), f.crypto, f.links.links["v1"])
		if err != nil {
			t.Fatal(err)
		}
		if len(keys) != 2 || !bytes.Equal(keys[1].Key, winnerKey) {
			t.Errorf("stored keys = %+v, want winner key adopted", keys)
		}
	})
}

func TestExecute_PropagatesDependencyErrors(t *testing.T) {
	t.Parallel()

	t.Run("chain get error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("chain failed")
		f.chain.getErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("invalid stored chain", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.chain.bytes = []byte("not-a-chain")

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if err == nil || rotated != 0 {
			t.Fatalf("got (%d, %v), want chain parse error", rotated, err)
		}
	})

	t.Run("catalog get error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("catalog unavailable")
		f.catalog.getErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("catalog verification error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		f.format.checkErr = errors.New("bad format")

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, ErrInvalidCatalog) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, ErrInvalidCatalog)", rotated, err)
		}
	})

	t.Run("open body crypto error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("decrypt failed")
		f.crypto.openErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("open body invalid json", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		badBody, err := f.crypto.SealData(t.Context(), vaultlink.GetCatalogContext(f.remoteID, 1), []byte("{invalid"))
		if err != nil {
			t.Fatal(err)
		}
		f.catalog.entries[0].EncryptedBody = badBody
		f.catalog.entries[0].Signature = signFakeBytes(f.identity.identity.DeviceSignKey, f.format.GetEntryMessage(f.catalog.entries[0]))

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if err == nil || rotated != 0 {
			t.Fatalf("got (%d, %v), want json parse error", rotated, err)
		}
	})

	t.Run("random reader error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("entropy exhausted")
		f.random = failingReader{err: wantErr}

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("seal entry body error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("seal body failed")
		f.crypto.sealCalls = 0
		f.crypto.sealFailN = 1
		f.crypto.sealErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("sign entry error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("sign failed")
		f.identity.signErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("append entry error", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("append failed")
		f.catalog.appendErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("store keys seal error after commit", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("seal link key failed")
		f.crypto.sealCalls = 0
		f.crypto.sealFailN = 2
		f.crypto.sealErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})

	t.Run("store keys update link error before append", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 2)
		f.addSignedEntry(t, f.remoteID, vaultlink.CatalogBody{
			LocalID: "v1",
			Name:    "Notes",
			Key:     f.key0,
			Keys:    []vaultlink.VaultKey{{Epoch: 0, Key: f.key0}, {Epoch: 1, Key: bytes.Repeat([]byte{0x44}, keySize)}},
		}, false)
		wantErr := errors.New("write link before append failed")
		f.links.updateErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 || f.catalog.appendCall != 0 {
			t.Fatalf("got (%d, %v), append calls = %d, want (0, %v) and 0 appends", rotated, err, f.catalog.appendCall, wantErr)
		}
	})

	t.Run("store keys update link error after commit", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		wantErr := errors.New("write link failed")
		f.links.updateErr = wantErr

		rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())
		if !errors.Is(err, wantErr) || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, %v)", rotated, err, wantErr)
		}
	})
}

func TestNewEntry_HandlesEmptyCatalogHistory(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	u := NewRotateVaultKeys(f.deps())

	entry, err := u.deps.newCatalog().newEntry(t.Context(), nil, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0}, f.identity.identity)

	if err != nil {
		t.Fatal(err)
	}
	if entry.Version != 1 || entry.PrevHash != nil {
		t.Errorf("entry = version %d prevHash %x, want version 1 and nil prevHash", entry.Version, entry.PrevHash)
	}
}

func TestExecute_SkipsAReceivedShareWithoutServerCalls(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 2)
	f.host.vaults = []domain.Vault{{ID: "received", Name: "Food"}}
	f.links.links["received"] = vaultlink.Link{
		RemoteVaultID: hex.EncodeToString(bytes.Repeat([]byte{0x55}, 16)),
		Kind:          vaultlink.KindReceived,
		Received:      &vaultlink.ShareRecord{ShareRootID: hex.EncodeToString(bytes.Repeat([]byte{0x66}, 16)), Name: "Food"},
	}

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 0 {
		t.Fatalf("got (%d, %v), want (0, nil)", rotated, err)
	}
	if f.catalog.getCalls != 0 || f.chain.calls != 0 {
		t.Errorf("catalog reads = %d, chain reads = %d, want none for a share only its owner can rotate", f.catalog.getCalls, f.chain.calls)
	}
}
