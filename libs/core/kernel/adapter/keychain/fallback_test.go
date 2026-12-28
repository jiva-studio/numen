package keychain

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	domainkeyfile "github.com/jiva-studio/numen/libs/core/kernel/domain/keyfile"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/zalando/go-keyring"
)

const (
	entryName  = "connection/c0a1b2c3d/apiKey"
	otherEntry = "connection/c0e5f6a7b/apiKey"
	valueOne   = "value-one-for-tests"
	valueTwo   = "value-two-for-tests"
)

func credentialsPath(dir string) string {
	return filepath.Join(dir, "credentials", "credentials.json")
}

func useNoKeychain(t *testing.T) {
	t.Helper()
	keyring.MockInitWithError(fmt.Errorf("the secret service is not running: %w", keyring.ErrUnsupportedPlatform))
}

func readCredentials(t *testing.T, dir string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(credentialsPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]string{}
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("the credentials file is not one flat JSON object: %v\n%s", err, raw)
	}
	return entries
}

func TestAValueGoesToTheCredentialsFileWhenTheMachineHasNoKeychain(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	store := newTestStore(dir)

	if err := store.SetKey(t.Context(), entryName, valueOne); err != nil {
		t.Fatal(err)
	}
	if got := readCredentials(t, dir); got[entryName] != valueOne || len(got) != 1 {
		t.Errorf("the credentials file holds %v, want %s under %s", got, valueOne, entryName)
	}
	if got, err := store.GetKey(t.Context(), entryName); err != nil || got != valueOne {
		t.Errorf("read %q, %v", got, err)
	}
}

func TestTheCredentialsFileIsPrivateToTheUser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mode bits do not apply")
	}
	useNoKeychain(t)
	dir := filepath.Join(t.TempDir(), "settings")
	if err := newTestStore(dir).SetKey(t.Context(), entryName, valueOne); err != nil {
		t.Fatal(err)
	}
	root, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Stat(credentialsPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	folder, err := os.Stat(filepath.Dir(credentialsPath(dir)))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := os.Stat(filepath.Join(dir, "credentials.json.lock"))
	if err != nil {
		t.Fatal(err)
	}
	if root.Mode().Perm() != 0o700 {
		t.Errorf("settings directory mode = %v, want 0700", root.Mode().Perm())
	}
	if file.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", file.Mode().Perm())
	}
	if folder.Mode().Perm() != 0o700 {
		t.Errorf("directory mode = %v, want 0700", folder.Mode().Perm())
	}
	if lock.Mode().Perm() != 0o600 {
		t.Errorf("lock file mode = %v, want 0600", lock.Mode().Perm())
	}
}

func TestEachWriteReplacesTheCredentialsFileThroughARename(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	store := newTestStore(dir)
	if err := store.SetKey(t.Context(), entryName, valueOne); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(credentialsPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	// On Windows os.Stat leaves the file ID to the first SameFile, which reads it by the path, so it is
	// read now, while the first file is still at the path.
	if !os.SameFile(before, before) {
		t.Fatal("the stat of the credentials file is not the same file as itself")
	}
	if err := store.SetKey(t.Context(), otherEntry, valueTwo); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(credentialsPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(before, after) {
		t.Error("the file was rewritten in place, so a crash can leave half of it")
	}
	entries, err := os.ReadDir(filepath.Dir(credentialsPath(dir)))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("the directory holds %d entries after the writes, want only credentials.json", len(entries))
	}
	if got := readCredentials(t, dir); got[entryName] != valueOne || got[otherEntry] != valueTwo {
		t.Errorf("the file holds %v, want both entries", got)
	}
}

func TestADeleteRemovesTheEntryFromTheCredentialsFileAndKeepsTheOthers(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	store := newTestStore(dir)
	for name, value := range map[string]string{entryName: valueOne, otherEntry: valueTwo} {
		if err := store.SetKey(t.Context(), name, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.DeleteKey(t.Context(), entryName); err != nil {
		t.Fatal(err)
	}
	got := readCredentials(t, dir)
	if _, found := got[entryName]; found || got[otherEntry] != valueTwo {
		t.Errorf("the file holds %v", got)
	}
	if _, err := store.GetKey(t.Context(), entryName); !errors.Is(err, plugin.ErrNoKey) {
		t.Errorf("a deleted value read as %v, want ErrNoKey", err)
	}
}

func TestAKeychainThatAppearsLaterIsUsedAndReceivesTheKeysOfTheFile(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	store := newTestStore(dir)
	if err := store.SetKey(t.Context(), entryName, valueOne); err != nil {
		t.Fatal(err)
	}

	keyring.MockInit()
	if err := store.SetKey(t.Context(), otherEntry, valueTwo); err != nil {
		t.Fatal(err)
	}
	if got, err := keyring.Get(service, otherEntry); err != nil || got != valueTwo {
		t.Errorf("a write after the keychain appeared did not reach it: %q, %v", got, err)
	}
	if got, err := store.GetKey(t.Context(), entryName); err != nil || got != valueOne {
		t.Errorf("a key kept in the file read as %q, %v while the keychain is reachable, want %q", got, err, valueOne)
	}
	if got, err := keyring.Get(service, entryName); err != nil || got != valueOne {
		t.Errorf("the keychain holds %q, %v after the read, want the key moved from the file", got, err)
	}
}

func TestAKeyStoredInTheKeychainIsRemovedFromTheFile(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	store := newTestStore(dir)
	for name, value := range map[string]string{entryName: valueOne, otherEntry: valueTwo} {
		if err := store.SetKey(t.Context(), name, value); err != nil {
			t.Fatal(err)
		}
	}

	keyring.MockInit()
	other := newTestStore(dir)
	if err := other.SetKey(t.Context(), entryName, "rotated-value"); err != nil {
		t.Fatal(err)
	}
	got := readCredentials(t, dir)
	if _, found := got[entryName]; found || got[otherEntry] != valueTwo {
		t.Errorf("the file holds %v after the key moved to the keychain, want only %s", got, otherEntry)
	}
	if value, err := keyring.Get(service, entryName); err != nil || value != "rotated-value" {
		t.Errorf("the keychain holds %q, %v", value, err)
	}

	if err := os.WriteFile(credentialsPath(dir), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := other.SetKey(t.Context(), entryName, "second-rotation"); err == nil {
		t.Error("expected SetKey to report corrupt credentials file during stale copy cleanup")
	}
}

func TestWithAReachableKeychainTheCredentialsFileIsNotCreated(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	store := newTestStore(dir)

	if err := store.SetKey(t.Context(), entryName, valueOne); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "credentials.json.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the lock file exists after SetKey when the credentials file was never created: %v", err)
	}
	if got, err := store.GetKey(t.Context(), entryName); err != nil || got != valueOne {
		t.Fatalf("read %q, %v", got, err)
	}
	if err := store.DeleteKey(t.Context(), entryName); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "credentials")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the credentials directory exists with a working keychain: %v", err)
	}
}

func TestAKeyOnlyInTheCredentialsFileMovesIntoTheReachableKeychain(t *testing.T) {
	keyring.MockInit()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(credentialsPath(dir)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialsPath(dir), []byte(`{"`+entryName+`":"`+valueOne+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store := newTestStore(dir)

	if got, err := store.GetKey(t.Context(), entryName); err != nil || got != valueOne {
		t.Errorf("read %q, %v, want the value of the file", got, err)
	}
	if got, err := keyring.Get(service, entryName); err != nil || got != valueOne {
		t.Errorf("the keychain holds %q, %v, want the key moved from the file", got, err)
	}
	if got := readCredentials(t, dir); len(got) != 0 {
		t.Errorf("the file holds %v after the key moved to the keychain, want no entries", got)
	}
	if err := keyring.Set(service, entryName, valueTwo); err != nil {
		t.Fatal(err)
	}
	if got, err := store.GetKey(t.Context(), entryName); err != nil || got != valueTwo {
		t.Errorf("read %q, %v, want the value of the keychain", got, err)
	}
}

func TestAValueWithNoEntryAnywhereIsNoKey(t *testing.T) {
	keyring.MockInit()
	if _, err := newTestStore(t.TempDir()).GetKey(t.Context(), entryName); !errors.Is(err, plugin.ErrNoKey) {
		t.Errorf("error = %v, want ErrNoKey", err)
	}
}

func TestAValueOverTheSmallestKeychainLimitFailsNamingTheLimitAndStoresNothing(t *testing.T) {
	tooLong := strings.Repeat("v", 2561)
	atLimit := strings.Repeat("v", 2560)

	t.Run("keychain", func(t *testing.T) {
		keyring.MockInit()
		store := Store{}
		err := store.SetKey(t.Context(), entryName, tooLong)
		if !errors.Is(err, errTooLong) || !strings.Contains(err.Error(), "2560") || strings.Contains(err.Error(), tooLong) {
			t.Fatalf("error = %v, want errTooLong that names 2560 and not the value", err)
		}
		if _, err := keyring.Get(service, entryName); !errors.Is(err, keyring.ErrNotFound) {
			t.Errorf("a value over the limit was stored: %v", err)
		}
		if err := store.SetKey(t.Context(), entryName, atLimit); err != nil {
			t.Errorf("a value of exactly 2560 bytes: %v", err)
		}
	})
	t.Run("file", func(t *testing.T) {
		useNoKeychain(t)
		dir := t.TempDir()
		store := newTestStore(dir)
		err := store.SetKey(t.Context(), entryName, tooLong)
		if !errors.Is(err, errTooLong) || !strings.Contains(err.Error(), "2560") || strings.Contains(err.Error(), tooLong) {
			t.Fatalf("error = %v, want errTooLong that names 2560 and not the value", err)
		}
		if raw, err := os.ReadFile(credentialsPath(dir)); err == nil && strings.Contains(string(raw), tooLong) {
			t.Error("a value over the limit was written to the file")
		}
		if err := store.SetKey(t.Context(), entryName, atLimit); err != nil {
			t.Errorf("a value of exactly 2560 bytes: %v", err)
		}
	})
}

func TestNoErrorOfAFailingStoreCarriesTheValue(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	// The credentials directory is a file, so the fallback cannot be written either.
	if err := os.WriteFile(filepath.Join(dir, "credentials"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := newTestStore(dir).SetKey(t.Context(), entryName, valueOne)
	if pathErr, ok := errors.AsType[*fs.PathError](err); !ok || pathErr == nil {
		t.Fatalf("a write with no place to go returned %v, want wrapped *fs.PathError", err)
	}
	if strings.Contains(err.Error(), valueOne) {
		t.Errorf("the error carries the value: %v", err)
	}
}

func writeCredentials(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(credentialsPath(dir)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialsPath(dir), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestChangeFileModeWithoutAFileChangesOnlyTheMode(t *testing.T) {
	store := newStubStore(t.TempDir(), unavailableKeychain{})

	err := store.ChangeFileMode(t.Context(), func() { store.UsePlaintextFile() })

	if err != nil || store.file.GetMode() != domainkeyfile.Plaintext {
		t.Fatalf("ChangeFileMode = %v with mode %v, want Plaintext", err, store.file.GetMode())
	}
	if _, err := os.Stat(store.file.GetPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("credentials file stat = %v, want ErrNotExist", err)
	}
}

func TestChangeFileModeReturnsTheErrorOfAnUnreadableFile(t *testing.T) {
	dir := t.TempDir()
	writeCredentials(t, dir, "{corrupt")
	store := newStubStore(dir, unavailableKeychain{})

	if err := store.ChangeFileMode(t.Context(), func() { store.UsePlaintextFile() }); err == nil {
		t.Error("ChangeFileMode of a corrupt file returned no error")
	}
}

func TestDeleteFromALockedFileFailsOnlyWithoutAKeychain(t *testing.T) {
	dir := t.TempDir()
	writeEncryptedFileWithoutKeychain(t, dir)
	store := newStubStore(dir, &stubBackend{})
	store.UsePassphraseFile(&Passphrase{})

	if removed, err := store.deleteFromFile(t.Context(), entryName, false); removed || !errors.Is(err, ErrPassphraseNeeded) {
		t.Errorf("without a keychain: %v, %v, want false, ErrPassphraseNeeded", removed, err)
	}
	if removed, err := store.deleteFromFile(t.Context(), entryName, true); removed || err != nil {
		t.Errorf("with a keychain: %v, %v, want false, nil", removed, err)
	}
}

func TestDeleteFromACorruptFileFailsWithAReachableKeychain(t *testing.T) {
	dir := t.TempDir()
	writeCredentials(t, dir, "{not-json")
	store := newStubStore(dir, &stubBackend{})
	store.UsePlaintextFile()

	if removed, err := store.deleteFromFile(t.Context(), entryName, true); removed || err == nil {
		t.Errorf("deleteFromFile = %v, %v, want false and an error", removed, err)
	}
}

func TestAStoreWithoutAFolderTreatsTheKeychainAsReachable(t *testing.T) {
	store := newStubStore("", unavailableKeychain{})

	if isUp, err := store.isKeychainReachable(t.Context()); err != nil || !isUp {
		t.Errorf("isKeychainReachable = %v, %v, want true, nil", isUp, err)
	}
}
