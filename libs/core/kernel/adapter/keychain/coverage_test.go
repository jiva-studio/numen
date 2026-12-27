package keychain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

type unavailableKeychain struct{}

func (unavailableKeychain) Get(string) (string, error) { return "", keyring.ErrUnsupportedPlatform }
func (unavailableKeychain) Set(string, string) error   { return keyring.ErrUnsupportedPlatform }
func (unavailableKeychain) Delete(string) error        { return keyring.ErrUnsupportedPlatform }

func newTestFallbackStore(t *testing.T, dir string) *Store {
	t.Helper()
	store := NewStore(dir, func(ctx context.Context, _ time.Duration) error { return ctx.Err() })
	store.backend = unavailableKeychain{}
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

func TestKeyFileGetStateError(t *testing.T) {
	for _, isKeychainUp := range []bool{false, true} {
		store := newTestFallbackStore(t, t.TempDir())
		store.isKeychainUp = isKeychainUp
		kf := NewKeyFile(store, &Passphrase{})
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := kf.GetState(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("GetState(canceled) with a reachable keychain %t = %v, want context.Canceled", isKeychainUp, err)
		}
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
		if err := os.MkdirAll(filepath.Dir(store.file.GetPath()), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(store.file.GetPath(), []byte("{corrupt"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := store.ChangeFileMode(t.Context(), func() { store.UsePlaintextFile() }); err == nil {
			t.Fatal("ChangeFileMode(corrupt) = nil, want error")
		}
	})
}
