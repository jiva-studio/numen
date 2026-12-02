package keychain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/chacha20poly1305"

	domainkeyfile "github.com/jiva-studio/numen/libs/core/kernel/domain/keyfile"
)

type emptyPassphraseSource struct{}

func (emptyPassphraseSource) GetPassphrase(context.Context) (string, error) {
	return "", nil
}

type unavailableKeychain struct{}

func (unavailableKeychain) Get(string) (string, error) { return "", keyring.ErrUnsupportedPlatform }
func (unavailableKeychain) Set(string, string) error   { return keyring.ErrUnsupportedPlatform }
func (unavailableKeychain) Delete(string) error        { return keyring.ErrUnsupportedPlatform }

func newTestFallbackStore(t *testing.T, dir string) *Store {
	t.Helper()
	store := NewStore(dir, func(ctx context.Context, _ time.Duration) error { return ctx.Err() })
	store.backend = unavailableKeychain{}
	store.kdf = kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1}
	return store
}

func TestMapErrorContext(t *testing.T) {
	if err := mapError("k", context.Canceled); !errors.Is(err, context.Canceled) {
		t.Errorf("mapError(Canceled) = %v, want context.Canceled", err)
	}
	if err := mapError("k", context.DeadlineExceeded); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("mapError(DeadlineExceeded) = %v, want context.DeadlineExceeded", err)
	}
}

func TestReadModeUnknown(t *testing.T) {
	if got := readMode(FileMode(99)); got != domainkeyfile.Unset {
		t.Errorf("readMode(99) = %v, want Unset", got)
	}
}

func TestKeyFileGetStateError(t *testing.T) {
	store := newTestFallbackStore(t, t.TempDir())
	kf := NewKeyFile(store, &Passphrase{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := kf.GetState(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("GetState(canceled) = %v, want context.Canceled", err)
	}
}

func TestChangeFileModeEdgeCases(t *testing.T) {
	t.Run("empty file applies mode without writing", func(t *testing.T) {
		store := newTestFallbackStore(t, t.TempDir())
		called := false
		if err := store.ChangeFileMode(t.Context(), func() {
			called = true
			store.UsePlaintextFile()
		}); err != nil {
			t.Fatalf("ChangeFileMode(empty) = %v, want nil", err)
		}
		if !called {
			t.Error("apply callback was not invoked")
		}
	})

	t.Run("corrupt file returns read error", func(t *testing.T) {
		store := newTestFallbackStore(t, t.TempDir())
		if err := os.MkdirAll(filepath.Dir(store.getCredentialsFile()), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(store.getCredentialsFile(), []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := store.ChangeFileMode(t.Context(), func() { store.UsePlaintextFile() }); err == nil {
			t.Fatal("ChangeFileMode(corrupt) = nil, want error")
		}
	})
}

func TestGetPassphraseEmpty(t *testing.T) {
	store := newTestFallbackStore(t, t.TempDir())
	store.UsePassphraseFile(emptyPassphraseSource{})
	if _, err := store.getPassphrase(t.Context()); !errors.Is(err, errEmptyPassphrase) {
		t.Errorf("getPassphrase(empty) = %v, want errEmptyPassphrase", err)
	}
}

func TestGetKDFParamsDefault(t *testing.T) {
	store := &Store{}
	if got, want := store.getKDFParams(), getDefaultKDFParams(); got != want {
		t.Errorf("getKDFParams() = %+v, want %+v", got, want)
	}
}

func TestRemoveFromFileUnsetMode(t *testing.T) {
	store := newTestFallbackStore(t, t.TempDir())
	if err := os.MkdirAll(filepath.Dir(store.getCredentialsFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.getCredentialsFile(), []byte(`{"alpha":"1","beta":"2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.removeFromFile(t.Context(), "alpha"); err != nil {
		t.Fatalf("removeFromFile() = %v, want nil", err)
	}
	got, err := store.readEntries(t.Context())
	if err != nil {
		t.Fatalf("readEntries() = %v", err)
	}
	if _, ok := got["alpha"]; ok {
		t.Error("alpha was not removed")
	}
	if got["beta"] != "2" {
		t.Errorf("beta = %q, want %q", got["beta"], "2")
	}
}

func TestDecryptEntriesEdgeCases(t *testing.T) {
	t.Run("truncated payload", func(t *testing.T) {
		if _, err := decryptEntries([]byte(encryptedMagic), "pass"); !errors.Is(err, errBadEncryptedFile) {
			t.Errorf("decryptEntries(short) = %v, want errBadEncryptedFile", err)
		}
	})

	t.Run("decrypted payload is not valid json", func(t *testing.T) {
		params := kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1}
		salt := make([]byte, saltSize)
		nonce := make([]byte, chacha20poly1305.NonceSizeX)
		header := writeHeader(params, salt)
		aead, err := chacha20poly1305.NewX(deriveKey("pass", salt, params))
		if err != nil {
			t.Fatal(err)
		}
		raw := aead.Seal(slices.Concat(header, nonce), nonce, []byte("not-json"), header)
		if _, err := decryptEntries(raw, "pass"); !errors.Is(err, errBadEncryptedFile) {
			t.Errorf("decryptEntries(non-json) = %v, want errBadEncryptedFile", err)
		}
	})
}
