package rotatevaultkeys

import (
	"bytes"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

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

		if err != nil || rotated != 0 {
			t.Fatalf("got (%d, %v), want (0, nil)", rotated, err)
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
