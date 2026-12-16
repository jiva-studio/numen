package keychain

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zalando/go-keyring"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/keychain/credfile"
	domainkeyfile "github.com/jiva-studio/numen/libs/core/kernel/domain/keyfile"
)

const (
	seedValue     = "c2VlZC1mb3ItdGVzdHMtb25seS0zMmJ5dGVzLXNlZWQ="
	passphraseOne = "correct horse battery staple"
	passphraseTwo = "another passphrase entirely"
)

type fakeSource struct {
	passphrase string
	calls      atomic.Int32
}

func (f *fakeSource) GetPassphrase(context.Context) (string, error) {
	f.calls.Add(1)
	return f.passphrase, nil
}

func newPassphraseStore(dir string, source credfile.PassphraseSource) *Store {
	store := newTestStore(dir)
	store.UsePassphraseFile(source)
	return store
}

func TestSetKeyFailsBeforeAFileModeIsChosen(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	store := NewStore(dir, waitOnTimer)

	err := store.SetKey(t.Context(), entryName, seedValue)

	if !errors.Is(err, credfile.ErrFileBackendNotConfirmed) {
		t.Fatalf("SetKey = %v, want ErrFileBackendNotConfirmed", err)
	}
	if _, statErr := os.Stat(credentialsPath(dir)); !os.IsNotExist(statErr) {
		t.Errorf("the credentials file exists after a refused write: %v", statErr)
	}
}

func TestAPassphraseFileIsReadByANewStore(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	if err := newPassphraseStore(dir, &fakeSource{passphrase: passphraseOne}).SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}

	got, err := newPassphraseStore(dir, &fakeSource{passphrase: passphraseOne}).GetKey(t.Context(), entryName)

	if err != nil || got != seedValue {
		t.Errorf("GetKey = %q, %v, want the seed", got, err)
	}
}

func TestTheEncryptedFileContainsNeitherTheSeedNorTheEntryName(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	if err := newPassphraseStore(dir, &fakeSource{passphrase: passphraseOne}).SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(credentialsPath(dir))
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(raw), seedValue) || strings.Contains(string(raw), entryName) {
		t.Errorf("the encrypted file holds plaintext: %q", raw)
	}
	if !credfile.IsEncryptedFile(raw) {
		t.Error("the file is not in the encrypted format")
	}
}

func TestAWrongPassphraseDoesNotOpenTheFile(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	if err := newPassphraseStore(dir, &fakeSource{passphrase: passphraseOne}).SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}

	got, err := newPassphraseStore(dir, &fakeSource{passphrase: passphraseTwo}).GetKey(t.Context(), entryName)

	if !errors.Is(err, credfile.ErrWrongPassphrase) || got != "" {
		t.Errorf("GetKey = %q, %v, want ErrWrongPassphrase", got, err)
	}
}

func TestThePassphraseIsAskedOnceForManyOperations(t *testing.T) {
	useNoKeychain(t)
	source := &fakeSource{passphrase: passphraseOne}
	store := newPassphraseStore(t.TempDir(), source)

	for _, name := range []string{entryName, otherEntry} {
		if err := store.SetKey(t.Context(), name, seedValue); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.GetKey(t.Context(), entryName); err != nil {
		t.Fatal(err)
	}

	if got := source.calls.Load(); got != 1 {
		t.Errorf("the passphrase was asked %d times, want 1", got)
	}
}

func TestAnEncryptedFileIsNotReadBeforeAPassphraseIsChosen(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	if err := newPassphraseStore(dir, &fakeSource{passphrase: passphraseOne}).SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}

	_, err := NewStore(dir, waitOnTimer).GetKey(t.Context(), entryName)

	if !errors.Is(err, credfile.ErrFileBackendNotConfirmed) {
		t.Errorf("GetKey = %v, want ErrFileBackendNotConfirmed", err)
	}
}

func TestTheStateReportsTheModeOfAFileInUse(t *testing.T) {
	useNoKeychain(t)
	for name, test := range map[string]struct {
		prepare  func(*Store)
		wantMode domainkeyfile.Mode
	}{
		"no choice yet":  {func(*Store) {}, domainkeyfile.Unset},
		"plaintext file": {func(s *Store) { s.UsePlaintextFile() }, domainkeyfile.Plaintext},
		"passphrase":     {func(s *Store) { s.UsePassphraseFile(&fakeSource{passphrase: passphraseOne}) }, domainkeyfile.Passphrase},
	} {
		t.Run(name, func(t *testing.T) {
			store := NewStore(t.TempDir(), waitOnTimer)
			test.prepare(store)

			state, err := store.GetFileState(t.Context())

			if err != nil || !state.IsInUse || state.Mode != test.wantMode {
				t.Errorf("state = %+v, %v, want in use, mode %q", state, err, test.wantMode)
			}
		})
	}
}

func TestTheStateIsEmptyWhileTheKeychainIsReachable(t *testing.T) {
	keyring.MockInit()
	store := NewStore(t.TempDir(), waitOnTimer)

	state, err := store.GetFileState(t.Context())

	if err != nil || state != (domainkeyfile.State{}) {
		t.Errorf("state = %+v, %v, want the zero state", state, err)
	}
}

type failingSource struct{ err error }

func (f failingSource) GetPassphrase(context.Context) (string, error) {
	return "", f.err
}

func TestACanceledPassphrasePromptCreatesNoFileOnAFirstWrite(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	canceled := errors.New("the prompt was canceled")
	store := newPassphraseStore(dir, failingSource{err: canceled})

	err := store.SetKey(t.Context(), entryName, seedValue)

	if !errors.Is(err, canceled) {
		t.Fatalf("SetKey = %v, want the prompt error", err)
	}
	if _, statErr := os.Stat(credentialsPath(dir)); !os.IsNotExist(statErr) {
		t.Errorf("the credentials file exists after a failed first write: %v", statErr)
	}
}

func readCredentialsBytes(t *testing.T, dir string) []byte {
	t.Helper()
	raw, err := os.ReadFile(credentialsPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAPlaintextFileIsRefusedInPassphraseMode(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	if err := newTestStore(dir).SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}
	before := readCredentialsBytes(t, dir)
	store := newPassphraseStore(dir, &fakeSource{passphrase: passphraseOne})

	_, readErr := store.GetKey(t.Context(), entryName)
	writeErr := store.SetKey(t.Context(), otherEntry, valueOne)
	deleteErr := store.DeleteKey(t.Context(), entryName)

	for name, got := range map[string]error{"read": readErr, "write": writeErr, "delete": deleteErr} {
		if !errors.Is(got, credfile.ErrPlaintextCredentials) {
			t.Errorf("%s = %v, want ErrPlaintextCredentials", name, got)
		}
	}
	if after := readCredentialsBytes(t, dir); string(after) != string(before) {
		t.Errorf("the file changed after refused calls: %q, want %q", after, before)
	}
}

func TestAnEmptyPlaintextFileIsNoEntriesInPassphraseMode(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(credentialsPath(dir)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialsPath(dir), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := newPassphraseStore(dir, &fakeSource{passphrase: passphraseOne})

	if err := store.SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatalf("SetKey = %v, want the empty file taken", err)
	}
	if got, err := store.GetKey(t.Context(), entryName); err != nil || got != seedValue {
		t.Errorf("GetKey = %q, %v", got, err)
	}
}

func TestKeyFileEncryptsAPlaintextFileWhenThePassphraseIsChosenFirst(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	if err := newTestStore(dir).SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}
	file, store := newKeyFile(dir)

	if err := file.UsePassphrase(t.Context(), passphraseOne); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(credentialsPath(dir))
	if err != nil || !credfile.IsEncryptedFile(raw) || strings.Contains(string(raw), seedValue) {
		t.Fatalf("encrypted %v, error %v, want the old plaintext entries encrypted", credfile.IsEncryptedFile(raw), err)
	}
	if got, err := store.GetKey(t.Context(), entryName); err != nil || got != seedValue {
		t.Errorf("GetKey = %q, %v, want the old entry", got, err)
	}
}

func TestAFailedChangeToAPassphraseKeepsThePlaintextMode(t *testing.T) {
	useNoKeychain(t)
	dir := t.TempDir()
	store := newTestStore(dir)
	if err := store.SetKey(t.Context(), entryName, seedValue); err != nil {
		t.Fatal(err)
	}
	canceled := errors.New("the prompt was canceled")

	err := store.ChangeFileMode(t.Context(), func() { store.UsePassphraseFile(failingSource{err: canceled}) })

	if !errors.Is(err, canceled) {
		t.Fatalf("ChangeFileMode = %v, want the prompt error", err)
	}
	if state, stateErr := store.GetFileState(t.Context()); stateErr != nil || state.Mode != domainkeyfile.Plaintext {
		t.Errorf("mode = %q (%v) after the file was not written, want plaintext (%q) as the file is", state.Mode, stateErr, domainkeyfile.Plaintext)
	}
	if got, getErr := store.GetKey(t.Context(), entryName); getErr != nil || got != seedValue {
		t.Errorf("GetKey = %q, %v, want the seed of the plaintext file", got, getErr)
	}
}
