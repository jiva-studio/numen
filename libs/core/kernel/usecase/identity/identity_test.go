package identity_test

import (
	"bytes"
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func getNow() time.Time { return time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC) }

const keyName = "identity"

func getLegalWords() []string {
	return strings.Fields("legal winner thank year wave sausage worth useful legal winner thank yellow")
}

var fingerprint = regexp.MustCompile(`^([0-9A-F]{4} ){7}[0-9A-F]{4}$`)

func TestCreateIdentity_AcceptsTheSameWordsAgainAfterAFailedWrite(t *testing.T) {
	t.Parallel()
	keys := newFakeKeyStore()
	deps := identity.NewDeps(keys, fakeNames{name: "Laptop"}, testsupport.NewClockAt(getNow()), testsupport.GetMachineEntropy()).WithChains(&fakeChainStore{})
	generate, create := identity.NewGenerateRecoveryWords(deps), identity.NewCreateIdentity(deps)
	words, err := generate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	keys.setFails = errors.New("key store is locked")
	if _, err := create.Execute(t.Context(), words); err == nil {
		t.Fatal("create with a failing key store: error = nil")
	}
	keys.setFails = nil

	if _, err := create.Execute(t.Context(), words); err != nil {
		t.Fatalf("create of the same words after the failure: %v", err)
	}
	if _, err := create.Execute(t.Context(), words); err == nil {
		t.Error("create of the same words after success: error = nil, want a refusal")
	}
}

type kit struct {
	keys     *fakeKeyStore
	chains   *fakeChainStore
	get      *identity.GetIdentity
	generate *identity.GenerateRecoveryWords
	create   *identity.SeededCreate
	delete   *identity.DeleteIdentity
	confirm  *identity.ConfirmRecoveryWords

	saveKit *identity.SaveRecoveryKit
	saver   *fakeKitSaver
}

func newKit(name string) kit {
	keys, chains := newFakeKeyStore(), &fakeChainStore{}
	saver := &fakeKitSaver{}
	deps := identity.NewDeps(keys, fakeNames{name: name}, testsupport.NewClockAt(getNow()), testsupport.GetMachineEntropy()).WithChains(chains)
	return kit{
		keys:     keys,
		chains:   chains,
		get:      identity.NewGetIdentity(deps),
		generate: identity.NewGenerateRecoveryWords(deps),
		create:   identity.NewSeededCreate(deps),
		delete:   identity.NewDeleteIdentity(deps),
		confirm:  identity.NewConfirmRecoveryWords(deps),
		saveKit:  identity.NewSaveRecoveryKit(deps, saver),
		saver:    saver,
	}
}

func TestGetIdentity_NoRecord(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	if _, err := k.get.Execute(t.Context()); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Fatalf("error = %v, want ErrNoIdentity", err)
	}
}

func TestGetIdentity_ReportsARecordWhoseDeviceIsNotInItsChain(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	raw, err := base64.RawURLEncoding.DecodeString(k.keys.keys[keyName])
	if err != nil {
		t.Fatal(err)
	}
	record, err := identitylib.ParseRecord(raw)
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := identitylib.NewDeviceKey(bytes.NewReader(bytes.Repeat([]byte{9}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	record.Device = stranger
	k.keys.keys[keyName] = base64.RawURLEncoding.EncodeToString(record.Bytes())
	if _, err := k.get.Execute(t.Context()); !errors.Is(err, identitylib.ErrMalformed) {
		t.Errorf("error = %v, want ErrMalformed", err)
	}
}

func TestGetIdentity_ReportsAKeyStoreFailure(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	k.keys.getFails = errBroken
	_, err := k.get.Execute(t.Context())
	if !errors.Is(err, errBroken) || errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Errorf("error = %v, want the key store failure and not ErrNoIdentity", err)
	}
}

func TestGenerateRecoveryWords_ReturnsTwelveParsableWordsAndStoresNothing(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	first, err := k.generate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	second, err := k.generate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 12 {
		t.Fatalf("got %d words, want 12", len(first))
	}
	if _, err := identitylib.ParseRecoveryWords(first); err != nil {
		t.Errorf("the words do not parse: %v", err)
	}
	if slices.Equal(first, second) {
		t.Error("two calls gave the same words")
	}
	if got := k.keys.snapshot(); len(got) != 0 || k.keys.setCalled != 0 {
		t.Errorf("the key store holds %v after generating words", got)
	}
}

func TestCreateIdentity_KeepsOneRecordThatGetIdentityReads(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	created, err := k.create.Execute(t.Context(), getLegalWords())
	if err != nil {
		t.Fatal(err)
	}
	stored := k.keys.snapshot()
	if len(stored) != 1 || k.keys.setCalled != 1 {
		t.Fatalf("key store = %v after %d writes, want one entry written once", stored, k.keys.setCalled)
	}
	raw, err := base64.RawURLEncoding.DecodeString(stored[keyName])
	if err != nil {
		t.Fatalf("the record is not base64url without padding: %v", err)
	}
	record, err := identitylib.ParseRecord(raw)
	if err != nil {
		t.Fatalf("ParseRecord() = %v", err)
	}
	if !fingerprint.MatchString(created.AccountFingerprint) || !fingerprint.MatchString(created.DeviceFingerprint) {
		t.Errorf("fingerprints = %q, %q", created.AccountFingerprint, created.DeviceFingerprint)
	}
	if created.AccountFingerprint == created.DeviceFingerprint {
		t.Error("account and device fingerprint are equal")
	}
	if created.DeviceFingerprint != record.Device.Public().Fingerprint().String() {
		t.Error("the device fingerprint is not the one of the device key of the record")
	}
	if created.DeviceName != "Laptop" || !created.DeviceAddedAt.Equal(getNow()) {
		t.Errorf("device = %q added %v", created.DeviceName, created.DeviceAddedAt)
	}
	got, err := k.get.Execute(t.Context())
	if err != nil || got != created {
		t.Errorf("GetIdentity() = %+v, %v; want %+v", got, err, created)
	}
}

func TestCreateIdentity_KeepsNoWordNoEntropyNoRecoverySecretAfterTheBackup(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	if err := k.confirm.Execute(t.Context(), getAnswers(getLegalWords(), 1, 4, 12)); err != nil {
		t.Fatal(err)
	}
	entropy := bytes.Repeat([]byte{0x7f}, 16)
	secret, err := hkdf.Key(sha256.New, entropy, nil, "numen/v1/recovery", 32)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range k.keys.snapshot() {
		raw, err := base64.RawURLEncoding.DecodeString(value)
		if err != nil {
			t.Fatal(err)
		}
		for _, word := range getLegalWords() {
			if strings.Contains(value, word) || bytes.Contains(raw, []byte(word)) {
				t.Errorf("%s holds the word %q", name, word)
			}
		}
		if bytes.Contains(raw, entropy) || bytes.Contains(raw, secret) {
			t.Errorf("%s holds the entropy or the recovery secret", name)
		}
	}
}

func TestCreateIdentity_RefusesWordsThatAreNotValidAndKeepsNothing(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	abandon := strings.Fields(strings.Repeat("abandon ", 12))
	unknown := slices.Clone(getLegalWords())
	unknown[3] = "numen"
	for name, words := range map[string][]string{"checksum": abandon, "count": getLegalWords()[:11], "unknown word": unknown} {
		_, err := k.create.Execute(t.Context(), words)
		if !errors.Is(err, identitydomain.ErrInvalidWords) {
			t.Fatalf("%s: error = %v, want ErrInvalidWords", name, err)
		}
		if strings.Contains(err.Error(), "numen") {
			t.Errorf("%s: the error echoes a word: %v", name, err)
		}
	}
	if !errors.Is(func() error { _, err := k.create.Execute(t.Context(), abandon); return err }(), identitylib.ErrChecksum) {
		t.Error("ErrInvalidWords does not wrap the error of the library")
	}
	if got := k.keys.snapshot(); len(got) != 0 {
		t.Errorf("the key store holds %v", got)
	}
}

func TestCreateIdentity_NeverOverwritesARecord(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	before := k.keys.snapshot()[keyName]
	other := strings.Fields("letter advice cage absurd amount doctor acoustic avoid letter advice cage above")
	if _, err := k.create.Execute(t.Context(), other); !errors.Is(err, identitydomain.ErrIdentityExists) {
		t.Fatalf("error = %v, want ErrIdentityExists", err)
	}
	if k.keys.snapshot()[keyName] != before || k.keys.setCalled != 1 {
		t.Error("the record changed")
	}
}

func TestCreateIdentity_ReportsAKeyStoreThatRefusesAndKeepsNothing(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	k.keys.setFails = errBroken
	_, err := k.create.Execute(t.Context(), getLegalWords())
	if !errors.Is(err, identitydomain.ErrKeyStore) || !errors.Is(err, errBroken) {
		t.Fatalf("error = %v, want ErrKeyStore wrapping the failure", err)
	}
	if got := k.keys.snapshot(); len(got) != 0 {
		t.Errorf("the key store holds %v", got)
	}
	k.keys.getFails = errBroken
	if _, err := k.create.Execute(t.Context(), getLegalWords()); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Errorf("a refused read: error = %v, want ErrKeyStore", err)
	}
}

func TestCreateIdentity_TruncatesALongDeviceNameAtACharacter(t *testing.T) {
	t.Parallel()
	k := newKit(strings.Repeat("€", 30))
	created, err := k.create.Execute(t.Context(), getLegalWords())
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Repeat("€", 21); created.DeviceName != want {
		t.Errorf("DeviceName = %q, want 21 characters (63 bytes)", created.DeviceName)
	}
}

func TestCreateIdentity_SameWordsOnAnotherDeviceGiveTheSameAccount(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	first, err := k.create.Execute(t.Context(), getLegalWords())
	if err != nil {
		t.Fatal(err)
	}
	if err := k.delete.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	second, err := k.create.Execute(t.Context(), getLegalWords())
	if err != nil {
		t.Fatal(err)
	}
	if first.AccountFingerprint != second.AccountFingerprint {
		t.Errorf("account fingerprints differ: %s and %s", first.AccountFingerprint, second.AccountFingerprint)
	}
	if first.DeviceFingerprint == second.DeviceFingerprint {
		t.Error("the new identity has the device key of the old one")
	}
	other := newKit("Phone")
	third, err := other.create.Execute(t.Context(), getLegalWords())
	if err != nil {
		t.Fatal(err)
	}
	if third.AccountFingerprint != first.AccountFingerprint {
		t.Error("another installation with the same words has another account")
	}
}

func TestDeleteIdentity_RemovesTheRecordAndAMissingRecordIsNotAnError(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	if err := k.delete.Execute(t.Context()); err != nil {
		t.Errorf("delete without a record = %v, want nil", err)
	}
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	if err := k.delete.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := k.keys.snapshot(); len(got) != 0 {
		t.Errorf("the key store holds %v", got)
	}
	if _, err := k.get.Execute(t.Context()); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Errorf("GetIdentity() error = %v, want ErrNoIdentity", err)
	}
}

func TestCreateIdentity_RefusesValidWordsThatGenerateRecoveryWordsDidNotMake(t *testing.T) {
	t.Parallel()
	keys, chains := newFakeKeyStore(), &fakeChainStore{}
	deps := identity.NewDeps(keys, fakeNames{name: "Laptop"}, testsupport.NewClockAt(getNow()), testsupport.GetMachineEntropy()).WithChains(chains)

	_, err := identity.NewCreateIdentity(deps).Execute(t.Context(), getLegalWords())

	if !errors.Is(err, identitydomain.ErrInvalidWords) || len(keys.keys) != 0 {
		t.Errorf("error = %v with %d entries kept, want ErrInvalidWords and nothing kept", err, len(keys.keys))
	}
}

func TestCreateIdentity_AcceptsTheWordsOfTheLastGenerateOnceInAnyLetterCase(t *testing.T) {
	t.Parallel()
	deps := identity.NewDeps(newFakeKeyStore(), fakeNames{name: "Laptop"}, testsupport.NewClockAt(getNow()), testsupport.GetMachineEntropy()).WithChains(&fakeChainStore{})
	generate, create := identity.NewGenerateRecoveryWords(deps), identity.NewCreateIdentity(deps)
	first, err := generate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	second, err := generate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := create.Execute(t.Context(), first); !errors.Is(err, identitydomain.ErrInvalidWords) {
		t.Fatalf("create of replaced words: error = %v, want ErrInvalidWords", err)
	}
	upper := make([]string, len(second))
	for i, word := range second {
		upper[i] = " " + strings.ToUpper(word)
	}
	if _, err := create.Execute(t.Context(), upper); err != nil {
		t.Fatalf("create of the held words: %v", err)
	}
}

func TestCreateIdentity_TwoCreatesAtOnceKeepOneIdentity(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	lock := identity.NewCreateGate()
	newDeps := func() identity.Deps {
		return identity.NewDeps(k.keys, fakeNames{name: "Laptop"}, testsupport.NewClockAt(getNow()), testsupport.GetMachineEntropy()).WithChains(k.chains).WithCreateLock(lock)
	}
	first := identity.NewSeededCreate(newDeps())
	second := identity.NewSeededCreate(newDeps())
	var arrived atomic.Int32
	both := make(chan struct{})
	k.keys.onGet = func() {
		if arrived.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-time.After(300 * time.Millisecond):
		}
	}
	creates := []*identity.SeededCreate{first, second}
	errs := make([]error, len(creates))
	var wg sync.WaitGroup
	for i, create := range creates {
		wg.Go(func() {
			_, errs[i] = create.Execute(t.Context(), getLegalWords())
		})
	}
	wg.Wait()
	created, exists := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			created++
		case errors.Is(err, identitydomain.ErrIdentityExists):
			exists++
		}
	}
	if created != 1 || exists != 1 || k.keys.setCalled != 1 {
		t.Errorf("created = %d, refused = %d, writes = %d, want 1, 1, 1", created, exists, k.keys.setCalled)
	}
}

func TestCreateIdentity_CanceledWhileWaitingForTheGateWritesNothing(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	gate := identity.NewCreateGate()
	newCreate := func() *identity.SeededCreate {
		deps := identity.NewDeps(k.keys, fakeNames{name: "Laptop"}, testsupport.NewClockAt(getNow()), testsupport.GetMachineEntropy()).WithChains(k.chains).WithCreateLock(gate)
		return identity.NewSeededCreate(deps)
	}
	holding := make(chan struct{})
	proceed := make(chan struct{})
	var once sync.Once
	k.keys.onGet = func() {
		once.Do(func() { close(holding) })
		<-proceed
	}
	firstDone := make(chan error, 1)
	go func() {
		_, err := newCreate().Execute(t.Context(), getLegalWords())
		firstDone <- err
	}()
	<-holding

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := newCreate().Execute(ctx, getLegalWords())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("second Execute() error = %v, want DeadlineExceeded", err)
	}
	if k.keys.setCalled != 0 {
		t.Errorf("writes before the first creation ends = %d, want 0", k.keys.setCalled)
	}

	close(proceed)
	if err := <-firstDone; err != nil {
		t.Errorf("first Execute() error = %v, want nil", err)
	}
	if k.keys.setCalled != 1 {
		t.Errorf("writes = %d, want 1", k.keys.setCalled)
	}
}

func TestCreateIdentity_ReplacesARecordThatDoesNotParseEvenWhenAChainFileIsThere(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatal(err)
	}
	k.keys.keys[keyName] = "not-a-record"
	if _, err := k.get.Execute(t.Context()); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Fatalf("get: error = %v, want ErrNoIdentity", err)
	}
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatalf("create over the broken record: %v", err)
	}
}

func TestGetIdentity_ReadsARecordThatDoesNotParseAsNoIdentityAndLetsCreateReplaceIt(t *testing.T) {
	t.Parallel()
	k := newKit("Laptop")
	k.keys.keys[keyName] = "not-a-record"
	if _, err := k.get.Execute(t.Context()); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Fatalf("error = %v, want ErrNoIdentity", err)
	}
	if _, err := k.create.Execute(t.Context(), getLegalWords()); err != nil {
		t.Fatalf("create over a record that does not parse: %v", err)
	}
	if _, err := k.get.Execute(t.Context()); err != nil {
		t.Errorf("get after create: %v", err)
	}
}
