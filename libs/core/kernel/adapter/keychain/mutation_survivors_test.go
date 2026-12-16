package keychain

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/keychain/credfile"
	domainkeyfile "github.com/jiva-studio/numen/libs/core/kernel/domain/keyfile"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

type stubBackend struct {
	getFn    func(name string) (string, error)
	setFn    func(name, key string) error
	deleteFn func(name string) error
}

func (b *stubBackend) Get(name string) (string, error) {
	if b.getFn != nil {
		return b.getFn(name)
	}
	return "", keyring.ErrNotFound
}

func (b *stubBackend) Set(name, key string) error {
	if b.setFn != nil {
		return b.setFn(name, key)
	}
	return nil
}

func (b *stubBackend) Delete(name string) error {
	if b.deleteFn != nil {
		return b.deleteFn(name)
	}
	return keyring.ErrNotFound
}

func newStubStore(dir string, backend keychainBackend) *Store {
	store := NewStore(dir, waitOnTimer)
	store.backend = backend
	return store
}

func TestWaitOnTimerZeroDurationRespectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range 50 {
		if err := waitOnTimer(ctx, 0); !errors.Is(err, context.Canceled) {
			t.Fatalf("waitOnTimer(canceled, 0) = %v, want context.Canceled", err)
		}
	}
}

func TestChangeFileModeEmptyCreatesNoFile(t *testing.T) {
	absent := &stubBackend{
		getFn: func(string) (string, error) { return "", keyring.ErrUnsupportedPlatform },
	}
	emptyDir := t.TempDir()
	emptyStore := newStubStore(emptyDir, absent)
	if err := emptyStore.ChangeFileMode(t.Context(), func() { emptyStore.UsePlaintextFile() }); err != nil {
		t.Fatalf("ChangeFileMode(empty) = %v", err)
	}
	if _, err := os.Stat(emptyStore.file.GetPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("credentials file stat = %v, want ErrNotExist", err)
	}
}

func TestMoveFileKeysBranches(t *testing.T) {
	// Empty dir -> no-op.
	noDir := newStubStore("", &stubBackend{})
	if err := noDir.MoveFileKeys(t.Context()); err != nil {
		t.Fatalf("MoveFileKeys(empty dir) = %v, want nil", err)
	}

	// Probe error propagates.
	probeFail := newStubStore(t.TempDir(), &stubBackend{
		getFn: func(string) (string, error) { return "", errors.New("backend broken") },
	})
	if err := probeFail.MoveFileKeys(t.Context()); !errors.Is(err, plugin.ErrNoKeyStore) {
		t.Fatalf("MoveFileKeys(probe error) = %v, want ErrNoKeyStore", err)
	}

	// Reachable keychain with no credentials file -> nil.
	emptyUp := newStubStore(t.TempDir(), &stubBackend{})
	if err := emptyUp.MoveFileKeys(t.Context()); err != nil {
		t.Fatalf("MoveFileKeys(no file) = %v, want nil", err)
	}

	// Reachable keychain where backend Set fails -> returns mapped error and keeps file.
	dir := t.TempDir()
	seedStore := newStubStore(dir, &stubBackend{
		getFn: func(string) (string, error) { return "", keyring.ErrUnsupportedPlatform },
	})
	seedStore.UsePlaintextFile()
	if err := seedStore.SetKey(t.Context(), "api-key", "val"); err != nil {
		t.Fatal(err)
	}

	setFail := newStubStore(dir, &stubBackend{
		setFn: func(string, string) error { return errors.New("write denied") },
	})
	setFail.UsePlaintextFile()
	if err := setFail.MoveFileKeys(t.Context()); !errors.Is(err, plugin.ErrNoKeyStore) {
		t.Fatalf("MoveFileKeys(set error) = %v, want ErrNoKeyStore", err)
	}

	// Reachable keychain where backend Set succeeds -> moves key and removes file.
	moved := map[string]string{}
	setOK := newStubStore(dir, &stubBackend{
		getFn: func(name string) (string, error) {
			if v, ok := moved[name]; ok {
				return v, nil
			}
			return "", keyring.ErrNotFound
		},
		setFn: func(name, key string) error {
			moved[name] = key
			return nil
		},
	})
	setOK.UsePlaintextFile()
	if err := setOK.MoveFileKeys(t.Context()); err != nil {
		t.Fatalf("MoveFileKeys(ok) = %v", err)
	}
	if moved["api-key"] != "val" {
		t.Fatalf("moved[api-key] = %q, want val", moved["api-key"])
	}
	if _, err := os.Stat(setOK.file.GetPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("credentials file after move: %v, want ErrNotExist", err)
	}
}

func TestKeyFileEdgeCases(t *testing.T) {
	absent := &stubBackend{
		getFn: func(string) (string, error) { return "", keyring.ErrUnsupportedPlatform },
	}

	// UsePlaintext from Unset clears any stored passphrase without touching files.
	dir := t.TempDir()
	store := newStubStore(dir, absent)
	pp := &Passphrase{}
	pp.Set("old-pass")
	kf := NewKeyFile(store, pp)
	if err := kf.UsePlaintext(t.Context()); err != nil {
		t.Fatalf("UsePlaintext(Unset) = %v", err)
	}
	if _, err := pp.GetPassphrase(t.Context()); !errors.Is(err, ErrPassphraseNeeded) {
		t.Fatalf("passphrase after UsePlaintext = %v, want ErrPassphraseNeeded", err)
	}
	if store.file.GetMode() != domainkeyfile.Plaintext {
		t.Fatalf("mode = %v, want Plaintext", store.file.GetMode())
	}

	// UsePassphrase when already in Passphrase mode re-encrypts with the new passphrase.
	if err := kf.UsePassphrase(t.Context(), "pass-one"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetKey(t.Context(), "k", "secret-val"); err != nil {
		t.Fatal(err)
	}
	if err := kf.UsePassphrase(t.Context(), "pass-two"); err != nil {
		t.Fatalf("UsePassphrase(change) = %v", err)
	}
	reopened := newStubStore(dir, absent)
	reopenedPP := &Passphrase{}
	reopened.UsePassphraseFile(reopenedPP)
	reopenedKF := NewKeyFile(reopened, reopenedPP)
	if err := reopenedKF.Unlock(t.Context(), "pass-one"); !errors.Is(err, domainkeyfile.ErrWrongPassphrase) {
		t.Fatalf("Unlock(old pass) = %v, want ErrWrongPassphrase", err)
	}
	if _, err := reopenedPP.GetPassphrase(t.Context()); !errors.Is(err, ErrPassphraseNeeded) {
		t.Fatalf("passphrase after wrong Unlock = %v, want ErrPassphraseNeeded", err)
	}

	// Unlock propagates MoveFileKeys error when keychain is reachable and Set fails.
	moveFailStore := newStubStore(dir, &stubBackend{
		setFn: func(string, string) error { return errors.New("denied") },
	})
	moveFailPP := &Passphrase{}
	moveFailStore.UsePassphraseFile(moveFailPP)
	moveFailKF := NewKeyFile(moveFailStore, moveFailPP)
	if err := moveFailKF.Unlock(t.Context(), "pass-two"); !errors.Is(err, plugin.ErrNoKeyStore) {
		t.Fatalf("Unlock(move fail) = %v, want ErrNoKeyStore", err)
	}

	// check returns non-wrong-passphrase errors (e.g. corrupt file).
	corruptDir := t.TempDir()
	corruptStore := newStubStore(corruptDir, absent)
	corruptPP := &Passphrase{}
	corruptStore.UsePassphraseFile(corruptPP)
	if err := os.MkdirAll(filepath.Dir(corruptStore.file.GetPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corruptStore.file.GetPath(), []byte("NMCREDshort"), 0o600); err != nil {
		t.Fatal(err)
	}
	corruptKF := NewKeyFile(corruptStore, corruptPP)
	if err := corruptKF.Unlock(t.Context(), "any"); !errors.Is(err, credfile.ErrBadEncryptedFile) {
		t.Fatalf("Unlock(corrupt) = %v, want ErrBadEncryptedFile", err)
	}
}

func TestKeychainFileLockedAndMoveErrorPaths(t *testing.T) {
	if !isFileLocked(ErrPassphraseNeeded) {
		t.Fatal("isFileLocked(ErrPassphraseNeeded) = false, want true")
	}

	// Store with empty dir always reports keychain reachable.
	emptyDirStore := newStubStore("", &stubBackend{
		getFn: func(string) (string, error) { return "", keyring.ErrUnsupportedPlatform },
	})
	isUp, err := emptyDirStore.isKeychainReachable(t.Context())
	if err != nil || !isUp {
		t.Fatalf("isKeychainReachable(empty dir) = %v, %v, want true, nil", isUp, err)
	}

	// Create an encrypted file so reads without passphrase return ErrPassphraseNeeded.
	dir := t.TempDir()
	absent := &stubBackend{
		getFn: func(string) (string, error) { return "", keyring.ErrUnsupportedPlatform },
	}
	writer := newStubStore(dir, absent)
	writerPP := &Passphrase{}
	writerPP.Set("pw")
	writer.UsePassphraseFile(writerPP)
	if err := writer.SetKey(t.Context(), "k", "v"); err != nil {
		t.Fatal(err)
	}

	// Locked store: moveFromFile returns errNoKey when file is locked.
	locked := newStubStore(dir, &stubBackend{})
	locked.UsePassphraseFile(&Passphrase{})
	if _, err := locked.moveFromFile(t.Context(), "k", plugin.ErrNoKey); !errors.Is(err, plugin.ErrNoKey) {
		t.Fatalf("moveFromFile(locked) = %v, want ErrNoKey", err)
	}

	// deleteFromFile: locked file with keychain DOWN returns ErrPassphraseNeeded.
	removed, err := locked.deleteFromFile(t.Context(), "k", false)
	if removed || !errors.Is(err, ErrPassphraseNeeded) {
		t.Fatalf("deleteFromFile(locked, down) = %v, %v, want false, ErrPassphraseNeeded", removed, err)
	}

	// deleteFromFile: locked file with keychain UP returns false, nil.
	removed, err = locked.deleteFromFile(t.Context(), "k", true)
	if removed || err != nil {
		t.Fatalf("deleteFromFile(locked, up) = %v, %v, want false, nil", removed, err)
	}

	// deleteFromFile: corrupt file with keychain UP still returns the error.
	corruptDir := t.TempDir()
	corrupt := newStubStore(corruptDir, &stubBackend{})
	corrupt.UsePlaintextFile()
	if err := os.MkdirAll(filepath.Dir(corrupt.file.GetPath()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corrupt.file.GetPath(), []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	removed, err = corrupt.deleteFromFile(t.Context(), "k", true)
	if removed || err == nil {
		t.Fatalf("deleteFromFile(corrupt, up) = %v, %v, want false, non-nil", removed, err)
	}

	// moveFromFile: backend Set error is mapped and returned.
	plainDir := t.TempDir()
	plainWriter := newStubStore(plainDir, absent)
	plainWriter.UsePlaintextFile()
	if err := plainWriter.SetKey(t.Context(), "k", "v"); err != nil {
		t.Fatal(err)
	}
	moveSetFail := newStubStore(plainDir, &stubBackend{
		setFn: func(string, string) error { return errors.New("denied") },
	})
	moveSetFail.UsePlaintextFile()
	if _, err := moveSetFail.moveFromFile(t.Context(), "k", plugin.ErrNoKey); !errors.Is(err, plugin.ErrNoKeyStore) {
		t.Fatalf("moveFromFile(set fail) = %v, want ErrNoKeyStore", err)
	}
}
