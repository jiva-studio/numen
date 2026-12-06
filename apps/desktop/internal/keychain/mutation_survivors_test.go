package keychain

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
	"golang.org/x/crypto/chacha20poly1305"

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
	store.kdf = kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1}
	store.backend = backend
	return store
}

func TestEncryptedFileHeaderFormatAndKDFBounds(t *testing.T) {
	defaults := getDefaultKDFParams()
	if defaults.memoryKiB != 64*1024 || defaults.time != 3 || defaults.threads != 1 {
		t.Fatalf("getDefaultKDFParams() = %+v, want {65536 3 1}", defaults)
	}

	salt := bytes.Repeat([]byte{0xab}, saltSize)
	header := writeHeader(kdfParams{memoryKiB: 0x00010203, time: 5, threads: 2}, salt)
	if len(header) != 32 {
		t.Fatalf("len(header) = %d, want 32", len(header))
	}
	if header[len(encryptedMagic)] != 1 {
		t.Fatalf("header version = %d, want 1", header[len(encryptedMagic)])
	}

	gotParams, gotSalt, err := readHeader(header)
	if err != nil {
		t.Fatalf("readHeader(valid) = %v", err)
	}
	if gotParams != (kdfParams{memoryKiB: 0x00010203, time: 5, threads: 2}) {
		t.Fatalf("params = %+v, want {66051 5 2}", gotParams)
	}
	if len(gotSalt) != 16 || !bytes.Equal(gotSalt, salt) {
		t.Fatalf("salt len = %d, match = %v", len(gotSalt), bytes.Equal(gotSalt, salt))
	}

	// Bad magic with valid version byte must fail.
	badMagic := append([]byte(nil), header...)
	badMagic[0] = 'X'
	if _, _, err := readHeader(badMagic); !errors.Is(err, errBadEncryptedFile) {
		t.Fatalf("readHeader(bad magic) = %v, want errBadEncryptedFile", err)
	}

	// Exact valid boundary parameters must be accepted.
	validCases := []kdfParams{
		{memoryKiB: 8, time: 1, threads: 1},
		{memoryKiB: 256 * 1024, time: 10, threads: 4},
	}
	for _, tc := range validCases {
		h := writeHeader(tc, salt)
		if _, _, err := readHeader(h); err != nil {
			t.Errorf("readHeader(%+v) = %v, want nil", tc, err)
		}
	}

	// One past each boundary must be rejected.
	invalidCases := []kdfParams{
		{memoryKiB: 7, time: 1, threads: 1},
		{memoryKiB: 256*1024 + 1, time: 1, threads: 1},
		{memoryKiB: 8, time: 0, threads: 1},
		{memoryKiB: 8, time: 11, threads: 1},
		{memoryKiB: 8, time: 1, threads: 0},
		{memoryKiB: 8, time: 1, threads: 5},
	}
	for _, tc := range invalidCases {
		h := writeHeader(tc, salt)
		if _, _, err := readHeader(h); !errors.Is(err, errBadEncryptedFile) {
			t.Errorf("readHeader(%+v) = %v, want errBadEncryptedFile", tc, err)
		}
	}
}

func TestDecryptEntriesMinimumLengthBoundary(t *testing.T) {
	salt := bytes.Repeat([]byte{0x11}, saltSize)
	header := writeHeader(kdfParams{memoryKiB: minKDFMemoryKiB, time: 1, threads: 1}, salt)
	minLen := headerSize + chacha20poly1305.NonceSizeX + chacha20poly1305.Overhead

	tooShort := make([]byte, minLen-1)
	copy(tooShort, header)
	if _, err := decryptEntries(tooShort, "secret"); !errors.Is(err, errBadEncryptedFile) {
		t.Fatalf("decryptEntries(len=%d) = %v, want errBadEncryptedFile", len(tooShort), err)
	}

	exactMin := make([]byte, minLen)
	copy(exactMin, header)
	if _, err := decryptEntries(exactMin, "secret"); !errors.Is(err, ErrWrongPassphrase) {
		t.Fatalf("decryptEntries(len=%d) = %v, want ErrWrongPassphrase", len(exactMin), err)
	}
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

func TestCredentialsFileClassificationAndUnsetRemoval(t *testing.T) {
	dir := t.TempDir()
	store := newStubStore(dir, &stubBackend{
		getFn: func(string) (string, error) { return "", keyring.ErrUnsupportedPlatform },
	})

	if store.isFileEncrypted() {
		t.Fatal("isFileEncrypted() = true before file exists")
	}
	if store.isFilePlaintext() {
		t.Fatal("isFilePlaintext() = true before file exists")
	}

	// Write plaintext credentials with two keys.
	store.UsePlaintextFile()
	if err := store.SetKey(t.Context(), "first", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := store.SetKey(t.Context(), "second", "v2"); err != nil {
		t.Fatal(err)
	}
	if store.isFileEncrypted() {
		t.Fatal("isFileEncrypted() = true for plaintext file")
	}
	if !store.isFilePlaintext() {
		t.Fatal("isFilePlaintext() = false for plaintext file")
	}

	// Remove one key from a store whose fileMode is Unset; remaining key stays plaintext.
	unsetStore := newStubStore(dir, &stubBackend{
		getFn: func(string) (string, error) { return "", keyring.ErrUnsupportedPlatform },
	})
	if err := unsetStore.removeFromFile(t.Context(), "first"); err != nil {
		t.Fatalf("removeFromFile(unset) = %v", err)
	}
	if !unsetStore.isFilePlaintext() {
		t.Fatal("file is no longer plaintext after Unset removal")
	}
	got, err := store.GetKey(t.Context(), "second")
	if err != nil || got != "v2" {
		t.Fatalf("GetKey(second) = %q, %v, want v2, nil", got, err)
	}

	// writeEntries fails when the target directory path is blocked by a regular file.
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	blockedStore := newStubStore(blocker, &stubBackend{})
	if err := blockedStore.writeEntries(t.Context(), map[string]string{"a": "b"}, domainkeyfile.Plaintext); err == nil {
		t.Fatal("writeEntries() succeeded when parent path is a file")
	}

	// writeEntries fails when the target credentials file path is a directory.
	dirAsFile := t.TempDir()
	credDir := filepath.Join(dirAsFile, "credentials", "credentials.json")
	if err := os.MkdirAll(credDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dirTargetStore := newStubStore(dirAsFile, &stubBackend{})
	if err := dirTargetStore.writeEntries(t.Context(), map[string]string{"a": "b"}, domainkeyfile.Plaintext); err == nil {
		t.Fatal("writeEntries() succeeded when credentials file path is a directory")
	}
}

func TestLeftoverFileStateAndChangeFileModeWhenEmpty(t *testing.T) {
	dir := t.TempDir()
	absent := &stubBackend{
		getFn: func(string) (string, error) { return "", keyring.ErrUnsupportedPlatform },
	}
	store := newStubStore(dir, absent)
	pp := &Passphrase{}
	pp.Set("secret")
	store.UsePassphraseFile(pp)

	// No file yet -> leftover state is empty.
	if st := store.getLeftoverFileState(); st != (domainkeyfile.State{}) {
		t.Fatalf("getLeftoverFileState(no file) = %+v, want zero", st)
	}

	// Write an encrypted file while passphrase is held.
	if err := store.SetKey(t.Context(), "k1", "v1"); err != nil {
		t.Fatal(err)
	}
	if !store.hasPassphrase() {
		t.Fatal("hasPassphrase() = false after SetKey")
	}
	// Passphrase is held -> leftover state is empty.
	if st := store.getLeftoverFileState(); st != (domainkeyfile.State{}) {
		t.Fatalf("getLeftoverFileState(unlocked) = %+v, want zero", st)
	}

	// Forget passphrase -> leftover state reports locked encrypted file.
	store.forgetPassphrase()
	if store.hasPassphrase() {
		t.Fatal("hasPassphrase() = true after forgetPassphrase")
	}
	wantLocked := domainkeyfile.State{IsInUse: true, Mode: domainkeyfile.Passphrase, IsLocked: true}
	if st := store.getLeftoverFileState(); st != wantLocked {
		t.Fatalf("getLeftoverFileState(locked) = %+v, want %+v", st, wantLocked)
	}

	// Plaintext mode with encrypted file on disk -> leftover state is empty.
	store.UsePlaintextFile()
	if st := store.getLeftoverFileState(); st != (domainkeyfile.State{}) {
		t.Fatalf("getLeftoverFileState(plaintext mode) = %+v, want zero", st)
	}

	// ChangeFileMode on an empty directory must not create a credentials file.
	emptyDir := t.TempDir()
	emptyStore := newStubStore(emptyDir, absent)
	if err := emptyStore.ChangeFileMode(t.Context(), func() { emptyStore.UsePlaintextFile() }); err != nil {
		t.Fatalf("ChangeFileMode(empty) = %v", err)
	}
	if _, err := os.Stat(emptyStore.getCredentialsFile()); !errors.Is(err, fs.ErrNotExist) {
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
	if _, err := os.Stat(setOK.getCredentialsFile()); !errors.Is(err, fs.ErrNotExist) {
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
	if store.getFileMode() != domainkeyfile.Plaintext {
		t.Fatalf("mode = %v, want Plaintext", store.getFileMode())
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
	if err := os.MkdirAll(filepath.Dir(corruptStore.getCredentialsFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corruptStore.getCredentialsFile(), []byte("NMCREDshort"), 0o600); err != nil {
		t.Fatal(err)
	}
	corruptKF := NewKeyFile(corruptStore, corruptPP)
	if err := corruptKF.Unlock(t.Context(), "any"); !errors.Is(err, errBadEncryptedFile) {
		t.Fatalf("Unlock(corrupt) = %v, want errBadEncryptedFile", err)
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
	if err := os.MkdirAll(filepath.Dir(corrupt.getCredentialsFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(corrupt.getCredentialsFile(), []byte("{not-json"), 0o600); err != nil {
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
