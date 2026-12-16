package keychain

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/keychain/credfile"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func writeEncryptedFileWithoutKeychain(t *testing.T, dir string) {
	t.Helper()
	useNoKeychain(t)
	if err := newPassphraseStore(dir, &fakeSource{passphrase: passphraseOne}).SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}
	keyring.MockInit()
}

func TestGetKeyReadsAFileKeyAfterTheKeychainAppears(t *testing.T) {
	dir := t.TempDir()
	writeEncryptedFileWithoutKeychain(t, dir)

	got, err := newPassphraseStore(dir, &fakeSource{passphrase: passphraseOne}).GetKey(t.Context(), entryName)

	if err != nil || got != seedValue {
		t.Fatalf("GetKey = %q, %v, want the key kept in the encrypted file before the keychain appeared", got, err)
	}
	if moved, err := keyring.Get(service, entryName); err != nil || moved != seedValue {
		t.Errorf("the keychain holds %q, %v after GetKey, want the key moved from the file", moved, err)
	}
}

func TestSetKeyIgnoresAnOldEncryptedFile(t *testing.T) {
	dir := t.TempDir()
	writeEncryptedFileWithoutKeychain(t, dir)

	err := NewStore(dir, waitOnTimer).SetKey(t.Context(), otherEntry, valueTwo)

	if err != nil {
		t.Fatalf("SetKey = %v, want success while the passphrase of the old encrypted file is not available", err)
	}
	if got, err := keyring.Get(service, otherEntry); err != nil || got != valueTwo {
		t.Errorf("the keychain holds %q, %v, want %q", got, err, valueTwo)
	}
}

func TestDeleteKeyIgnoresAnOldEncryptedFile(t *testing.T) {
	dir := t.TempDir()
	writeEncryptedFileWithoutKeychain(t, dir)
	if err := keyring.Set(service, otherEntry, valueTwo); err != nil {
		t.Fatal(err)
	}

	err := NewStore(dir, waitOnTimer).DeleteKey(t.Context(), otherEntry)

	if err != nil {
		t.Fatalf("DeleteKey = %v, want success while the passphrase of the old encrypted file is not available", err)
	}
	if _, err := keyring.Get(service, otherEntry); !errors.Is(err, keyring.ErrNotFound) {
		t.Errorf("the keychain still holds the deleted key: %v", err)
	}
}

func TestKeyFileIsLockedWithKeysInTheEncryptedFileAndAReachableKeychain(t *testing.T) {
	dir := t.TempDir()
	writeEncryptedFileWithoutKeychain(t, dir)
	file, store := newKeyFile(dir)
	store.UsePassphraseFile(file.passphrase)

	state, err := file.GetState(t.Context())
	if err != nil || !state.IsLocked {
		t.Fatalf("state = %+v, %v, want a locked file: the encrypted file still holds a key to move into the keychain", state, err)
	}
	if err := file.Unlock(t.Context(), passphraseOne); err != nil {
		t.Fatal(err)
	}

	got, err := store.GetKey(t.Context(), entryName)

	if err != nil || got != seedValue {
		t.Fatalf("GetKey = %q, %v after the passphrase is given, want the key from the encrypted file", got, err)
	}
	if _, err := os.Stat(credentialsPath(dir)); errors.Is(err, fs.ErrNotExist) {
		return
	}
	check := credfile.New(dir, waitOnTimer)
	check.UsePassphrase(&fakeSource{passphrase: passphraseOne})
	if _, err := check.Read(t.Context(), entryName); !errors.Is(err, plugin.ErrNoKey) {
		t.Errorf("the encrypted file still holds %s after the key moved into the keychain (err=%v)", entryName, err)
	}
}
