package keychain

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/keychain/credfile"
	domainkeyfile "github.com/jiva-studio/numen/libs/core/kernel/domain/keyfile"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func newKeyFile(dir string) (*KeyFile, *Store) {
	store := NewStore(dir, waitOnTimer)
	return NewKeyFile(store, &Passphrase{}), store
}

func TestPassphraseWaitsForTheWindow(t *testing.T) {
	var passphrase Passphrase

	if _, err := passphrase.GetPassphrase(t.Context()); !errors.Is(err, ErrPassphraseNeeded) {
		t.Fatalf("before Set: %v", err)
	}
	passphrase.Set(passphraseOne)

	got, err := passphrase.GetPassphrase(t.Context())
	if err != nil || got != passphraseOne {
		t.Fatalf("after Set: %q, %v", got, err)
	}
}

func TestKeyFileAsksForAChoiceWhereThereIsNoKeychain(t *testing.T) {
	useNoKeychain(t)
	file, _ := newKeyFile(t.TempDir())

	state, err := file.GetState(t.Context())

	if err != nil || !state.IsInUse || state.Mode != domainkeyfile.Unset {
		t.Fatalf("state %+v, err %v", state, err)
	}
}

func TestKeyFileKeepsKeysEncryptedAfterAPassphraseChoice(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	file, store := newKeyFile(dir)

	if err := file.UsePassphrase(t.Context(), passphraseOne); err != nil {
		t.Fatal(err)
	}
	if err := store.SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(credentialsPath(dir))
	if err != nil || !credfile.IsEncryptedFile(raw) {
		t.Fatalf("file encrypted %v, err %v", credfile.IsEncryptedFile(raw), err)
	}
	state, stateErr := file.GetState(t.Context())
	if stateErr != nil {
		t.Fatal(stateErr)
	}
	if state.Mode != domainkeyfile.Passphrase || state.IsLocked {
		t.Fatalf("state %+v", state)
	}
}

func TestKeyFileIsLockedAtTheNextStartUntilTheRightPassphraseIsGiven(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	first, store := newKeyFile(dir)
	if err := first.UsePassphrase(t.Context(), passphraseOne); err != nil {
		t.Fatal(err)
	}
	if err := store.SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}
	second, secondStore := newKeyFile(dir)
	secondStore.UsePassphraseFile(second.passphrase)

	locked, lockedErr := second.GetState(t.Context())
	_, readErr := secondStore.GetKey(t.Context(), entryName)
	wrong := second.Unlock(t.Context(), passphraseTwo)
	right := second.Unlock(t.Context(), passphraseOne)
	unlocked, unlockedErr := second.GetState(t.Context())
	got, getErr := secondStore.GetKey(t.Context(), entryName)

	if lockedErr != nil || unlockedErr != nil {
		t.Fatalf("locked state %v, unlocked state %v", lockedErr, unlockedErr)
	}
	if !locked.IsLocked || !errors.Is(readErr, ErrPassphraseNeeded) {
		t.Fatalf("locked %+v, read error %v", locked, readErr)
	}
	if !errors.Is(wrong, domainkeyfile.ErrWrongPassphrase) || right != nil || unlocked.IsLocked {
		t.Fatalf("wrong %v, right %v, unlocked %+v", wrong, right, unlocked)
	}
	if getErr != nil || got != seedValue {
		t.Fatalf("key %q, err %v", got, getErr)
	}
}

func TestKeyFileRefusesAPassphraseThatDoesNotOpenTheFile(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	first, store := newKeyFile(dir)
	if err := first.UsePassphrase(t.Context(), passphraseOne); err != nil {
		t.Fatal(err)
	}
	if err := store.SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}
	second, _ := newKeyFile(dir)

	err := second.UsePassphrase(t.Context(), passphraseTwo)

	if !errors.Is(err, domainkeyfile.ErrWrongPassphrase) {
		t.Fatalf("err %v", err)
	}
}

func TestKeyFileKeepsKeysAsTextAfterAPlaintextChoice(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	file, store := newKeyFile(dir)
	if err := file.UsePlaintext(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := store.SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}

	raw, rawErr := os.ReadFile(credentialsPath(dir))
	if rawErr != nil {
		t.Fatal(rawErr)
	}
	state, stateErr := file.GetState(t.Context())
	if stateErr != nil {
		t.Fatal(stateErr)
	}
	if credfile.IsEncryptedFile(raw) || state.Mode != domainkeyfile.Plaintext {
		t.Fatalf("encrypted %v, state %+v", credfile.IsEncryptedFile(raw), state)
	}
}

func TestKeyFileWritesTheKeysAgainWhenTheModeChanges(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	file, store := newKeyFile(dir)
	if err := file.UsePassphrase(t.Context(), passphraseOne); err != nil {
		t.Fatal(err)
	}
	if err := store.SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}

	if err := file.UsePlaintext(t.Context()); err != nil {
		t.Fatal(err)
	}

	raw, rawErr := os.ReadFile(credentialsPath(dir))
	if rawErr != nil {
		t.Fatal(rawErr)
	}
	got, err := store.GetKey(t.Context(), entryName)
	if credfile.IsEncryptedFile(raw) || err != nil || got != seedValue {
		t.Fatalf("encrypted %v, key %q, err %v", credfile.IsEncryptedFile(raw), got, err)
	}
	if err := file.UsePassphrase(t.Context(), passphraseTwo); err != nil {
		t.Fatal(err)
	}
	raw, rawErr = os.ReadFile(credentialsPath(dir))
	if rawErr != nil {
		t.Fatal(rawErr)
	}
	if !credfile.IsEncryptedFile(raw) {
		t.Fatal("the keys stayed as plaintext after the passphrase was chosen")
	}
}

func TestAPlaintextChoiceClearsThePassphrase(t *testing.T) {
	store := newStubStore(t.TempDir(), unavailableKeychain{})
	var passphrase Passphrase
	passphrase.Set(passphraseOne)

	if err := NewKeyFile(store, &passphrase).UsePlaintext(t.Context()); err != nil {
		t.Fatal(err)
	}

	if _, err := passphrase.GetPassphrase(t.Context()); !errors.Is(err, ErrPassphraseNeeded) {
		t.Errorf("GetPassphrase = %v, want ErrPassphraseNeeded", err)
	}
	if store.file.GetMode() != domainkeyfile.Plaintext {
		t.Errorf("mode = %v, want Plaintext", store.file.GetMode())
	}
}

func TestAChangedPassphraseReplacesTheOldOne(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	file, store := newKeyFile(dir)
	if err := file.UsePassphrase(t.Context(), passphraseOne); err != nil {
		t.Fatal(err)
	}
	if err := store.SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}
	if err := file.UsePassphrase(t.Context(), "pass-two"); err != nil {
		t.Fatal(err)
	}

	reopened, reopenedStore := newKeyFile(dir)
	reopenedStore.UsePassphraseFile(reopened.passphrase)

	if err := reopened.Unlock(t.Context(), passphraseOne); !errors.Is(err, domainkeyfile.ErrWrongPassphrase) {
		t.Errorf("Unlock with the old passphrase = %v, want ErrWrongPassphrase", err)
	}
	if _, err := reopened.passphrase.GetPassphrase(t.Context()); !errors.Is(err, ErrPassphraseNeeded) {
		t.Errorf("GetPassphrase after a wrong one = %v, want ErrPassphraseNeeded", err)
	}
	if err := reopened.Unlock(t.Context(), "pass-two"); err != nil {
		t.Errorf("Unlock with the new passphrase = %v", err)
	}
}

func TestUnlockReturnsTheErrorOfAFailedMove(t *testing.T) {
	dir := t.TempDir()
	writeEncryptedFileWithoutKeychain(t, dir)
	store := newStubStore(dir, &stubBackend{setFn: func(string, string) error { return errors.New("denied") }})
	file := NewKeyFile(store, &Passphrase{})
	store.UsePassphraseFile(file.passphrase)

	if err := file.Unlock(t.Context(), passphraseOne); !errors.Is(err, plugin.ErrNoKeyStore) {
		t.Errorf("Unlock = %v, want ErrNoKeyStore", err)
	}
}

func TestUnlockReturnsTheErrorOfACorruptFile(t *testing.T) {
	dir := t.TempDir()
	writeCredentials(t, dir, "NMCREDshort")
	store := newStubStore(dir, unavailableKeychain{})
	file := NewKeyFile(store, &Passphrase{})
	store.UsePassphraseFile(file.passphrase)

	if err := file.Unlock(t.Context(), passphraseOne); !errors.Is(err, credfile.ErrBadEncryptedFile) {
		t.Errorf("Unlock = %v, want ErrBadEncryptedFile", err)
	}
}

func TestTheKeyFileStateFailsWithACanceledContext(t *testing.T) {
	for _, isKeychainUp := range []bool{false, true} {
		store := newStubStore(t.TempDir(), unavailableKeychain{})
		store.isKeychainUp = isKeychainUp
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := NewKeyFile(store, &Passphrase{}).GetState(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("GetState with a reachable keychain %t = %v, want context.Canceled", isKeychainUp, err)
		}
	}
}
