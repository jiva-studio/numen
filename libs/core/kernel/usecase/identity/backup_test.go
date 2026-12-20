package identity_test

import (
	"context"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/pluginport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// fakeUserCheck stands for the check of the system: it passes, or fails with the error it holds.
type fakeUserCheck struct {
	mu      sync.Mutex
	fails   error
	count   int
	reasons []string
}

func (c *fakeUserCheck) CheckUser(_ context.Context, reason string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.count++
	c.reasons = append(c.reasons, reason)
	return c.fails
}

func (c *fakeUserCheck) getCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.count
}

func (c *fakeUserCheck) getReasons() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.reasons)
}

// fakeBackupSource answers the backup state it holds for every identity.
type fakeBackupSource struct{ isBackedUp bool }

func (s fakeBackupSource) IsBackedUp(context.Context, identitylib.State) (bool, error) {
	return s.isBackedUp, nil
}

type backupKit struct {
	deps        identity.Deps
	keys        *fakeKeyStore
	check       *fakeUserCheck
	saver       *fakeKitSaver
	get         *identity.GetIdentity
	getOrCreate *identity.GetOrCreateIdentity
	generate    *identity.GenerateRecoveryWords
	create      *identity.CreateIdentity
	getWords    *identity.GetRecoveryWords
	confirm     *identity.ConfirmRecoveryWords
	saveKit     *identity.SaveRecoveryKit
	start       *identity.StartRestore
}

func newBackupKit() backupKit {
	keys, check, saver := newFakeKeyStore(), &fakeUserCheck{}, &fakeKitSaver{}
	deps := identity.NewDeps(keys, fakeNames{name: "Laptop"}, testsupport.NewClockAt(getNow()), testsupport.GetMachineEntropy()).
		WithChains(&fakeChainStore{}).WithUserCheck(check)
	return backupKit{
		deps: deps, keys: keys, check: check, saver: saver,
		get:         identity.NewGetIdentity(deps),
		getOrCreate: identity.NewGetOrCreateIdentity(deps),
		generate:    identity.NewGenerateRecoveryWords(deps),
		create:      identity.NewCreateIdentity(deps),
		getWords:    identity.NewGetRecoveryWords(deps),
		confirm:     identity.NewConfirmRecoveryWords(deps),
		saveKit:     identity.NewSaveRecoveryKit(deps, saver),
		start:       identity.NewStartRestore(deps),
	}
}

func (k backupKit) readKeptWords(t *testing.T) []string {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(k.keys.snapshot()[keyName])
	if err != nil {
		t.Fatal(err)
	}
	record, err := identitylib.ParseRecord(raw)
	if err != nil {
		t.Fatal(err)
	}
	if record.Words == nil {
		return nil
	}
	return record.Words.List()
}

func getAnswers(words []string, positions ...int) []identitydomain.WordAnswer {
	answers := make([]identitydomain.WordAnswer, len(positions))
	for i, position := range positions {
		answers[i] = identitydomain.WordAnswer{Position: position, Word: words[position-1]}
	}
	return answers
}

func TestGetOrCreateIdentity_CreatesAnIdentityThatIsNotBackedUp(t *testing.T) {
	t.Parallel()
	k := newBackupKit()

	created, err := k.getOrCreate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	found, err := k.get.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if found.AccountFingerprint != created.AccountFingerprint {
		t.Errorf("the identity read = %s, want the created %s", found.AccountFingerprint, created.AccountFingerprint)
	}
	if found.IsBackedUp {
		t.Error("an identity created without the words shown reads as backed up")
	}
	if len(k.readKeptWords(t)) != identitylib.WordCount {
		t.Error("the record keeps no recovery words")
	}
}

func TestGetOrCreateIdentity_ReturnsTheIdentityThatExistsWithoutAWrite(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	first, err := k.getOrCreate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	writes := k.keys.setCalled

	second, err := k.getOrCreate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if second.AccountFingerprint != first.AccountFingerprint {
		t.Errorf("the second call answers %s, want %s", second.AccountFingerprint, first.AccountFingerprint)
	}
	if k.keys.setCalled != writes {
		t.Errorf("the second call wrote the key store %d times", k.keys.setCalled-writes)
	}
}

func TestGetOrCreateIdentity_MakesOneIdentityForCallsAtTheSameTime(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	const calls = 8
	fingerprints := make([]string, calls)
	var wait sync.WaitGroup
	for i := range calls {
		wait.Go(func() {
			found, err := k.getOrCreate.Execute(t.Context())
			if err != nil {
				t.Error(err)
				return
			}
			fingerprints[i] = found.AccountFingerprint
		})
	}
	wait.Wait()
	if fingerprints[0] == "" || len(slices.Compact(fingerprints)) != 1 {
		t.Errorf("calls at the same time answered the accounts %v, want one", fingerprints)
	}
}

func TestGetOrCreateIdentity_KeepsNothingWhenTheKeyStoreFails(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	k.keys.failSets(errBroken)

	if _, err := k.getOrCreate.Execute(t.Context()); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Fatalf("error = %v, want ErrKeyStore", err)
	}
	k.keys.failSets(nil)
	if _, err := k.get.Execute(t.Context()); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Errorf("after the failure: error = %v, want ErrNoIdentity", err)
	}
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Errorf("the next call: %v", err)
	}
}

func TestGetOrCreateIdentity_ReturnsTheRestoredIdentityWhileItsJoinIsPending(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}

	found, err := k.getOrCreate.Execute(t.Context())

	if err != nil || found.AccountFingerprint != accountOfWords(t, getLegalWords()) {
		t.Errorf("identity = %+v, error = %v, want the restored identity and nothing created", found, err)
	}
}

func TestGetOrCreateIdentity_UsesTheWordsOfTheCreateDialog(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	words, err := k.generate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	automatic, err := k.getOrCreate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	created, err := k.create.Execute(t.Context(), words)
	if err != nil {
		t.Fatalf("create with the words of the dialog after the automatic identity: %v", err)
	}
	if created.AccountFingerprint != automatic.AccountFingerprint {
		t.Errorf("the dialog made %s, want the automatic %s", created.AccountFingerprint, automatic.AccountFingerprint)
	}
	if got := k.readKeptWords(t); !slices.Equal(got, words) {
		t.Error("the automatic identity keeps other words than the dialog shows")
	}
}

func TestCreateIdentity_RefusesOtherWordsOverAnAutomaticIdentity(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	words, err := k.generate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.create.Execute(t.Context(), words); !errors.Is(err, identitydomain.ErrIdentityExists) {
		t.Errorf("error = %v, want ErrIdentityExists", err)
	}
}

func TestCreateIdentity_KeepsTheWordsUntilTheCheck(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	words, err := k.generate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := k.create.Execute(t.Context(), words); err != nil {
		t.Fatal(err)
	}
	found, err := k.get.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if found.IsBackedUp {
		t.Error("a created identity reads as backed up before the check")
	}
	if !slices.Equal(k.readKeptWords(t), words) {
		t.Error("the record keeps other words than the created ones")
	}
}

func TestGetRecoveryWords_ReturnsTheStoredWordsAfterTheUserCheck(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	words, err := k.getWords.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(words, k.readKeptWords(t)) {
		t.Error("the words returned are not the kept words")
	}
	if k.check.getCount() != 1 {
		t.Errorf("the system check ran %d times, want 1", k.check.getCount())
	}
}

func TestGetRecoveryWords_ReturnsNoWordWhenTheUserCheckFails(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	k.check.fails = identitydomain.ErrUserCheckFailed

	words, err := k.getWords.Execute(t.Context())
	if !errors.Is(err, identitydomain.ErrUserCheckFailed) {
		t.Errorf("error = %v, want ErrUserCheckFailed", err)
	}
	if len(words) != 0 {
		t.Error("words were returned without the system check")
	}
}

func TestGetRecoveryWords_AsksNoUserCheckWithoutStoredWords(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getWords.Execute(t.Context()); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Errorf("without an identity: error = %v, want ErrNoIdentity", err)
	}
	if k.check.getCount() != 0 {
		t.Error("the system check ran with no words to show")
	}
}

func TestConfirmRecoveryWords_DeletesTheWordsAfterThreeRightWords(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	words := k.readKeptWords(t)
	answers := getAnswers(words, 3, 7, 11)
	answers[1].Word = "  " + strings.ToUpper(answers[1].Word) + " "

	if err := k.confirm.Execute(t.Context(), answers); err != nil {
		t.Fatal(err)
	}
	if k.readKeptWords(t) != nil {
		t.Error("the record keeps the words after the check")
	}
	found, err := k.get.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !found.IsBackedUp {
		t.Error("the identity is not backed up after the check")
	}
	if _, err := k.getWords.Execute(t.Context()); !errors.Is(err, identitydomain.ErrNoKeptWords) {
		t.Errorf("words after the backup: error = %v, want ErrNoKeptWords", err)
	}
}

func TestConfirmRecoveryWords_KeepsTheWordsAfterAWrongWord(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	words := k.readKeptWords(t)
	answers := getAnswers(words, 2, 5, 12)
	answers[1].Word = "zoo"
	if words[4] == "zoo" {
		answers[1].Word = "abandon"
	}

	err := k.confirm.Execute(t.Context(), answers)
	if !errors.Is(err, identitydomain.ErrWrongWord) {
		t.Fatalf("error = %v, want ErrWrongWord", err)
	}
	if !strings.Contains(err.Error(), "word 5") || strings.Contains(err.Error(), answers[1].Word) {
		t.Errorf("error = %q, want the position and no word", err)
	}
	if !slices.Equal(k.readKeptWords(t), words) {
		t.Error("a wrong word changed the kept words")
	}
}

func TestConfirmRecoveryWords_RefusesOtherThanThreeDifferentPositions(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	words := k.readKeptWords(t)
	all := getAnswers(words, 1, 2, 3)
	for name, answers := range map[string][]identitydomain.WordAnswer{
		"two words":     all[:2],
		"four words":    append(slices.Clone(all), identitydomain.WordAnswer{Position: 4, Word: words[3]}),
		"same position": {all[0], all[0], all[1]},
		"position 0":    {{Position: 0, Word: words[0]}, all[1], all[2]},
		"position 13":   {{Position: 13, Word: words[0]}, all[1], all[2]},
	} {
		if err := k.confirm.Execute(t.Context(), answers); !errors.Is(err, identitydomain.ErrInvalidWords) {
			t.Errorf("%s: error = %v, want ErrInvalidWords", name, err)
		}
	}
	if !slices.Equal(k.readKeptWords(t), words) {
		t.Error("a refused check changed the kept words")
	}
}

func TestConfirmRecoveryWords_KeepsTheWordsWhenTheWriteFails(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	words := k.readKeptWords(t)
	k.keys.failSets(errBroken)

	if err := k.confirm.Execute(t.Context(), getAnswers(words, 1, 6, 9)); !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Fatalf("error = %v, want ErrKeyStore", err)
	}
	k.keys.failSets(nil)
	if !slices.Equal(k.readKeptWords(t), words) {
		t.Error("a failed write lost the kept words")
	}
}

func TestSaveRecoveryKit_SavesAKitOfTheStoredWordsWithoutAProof(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	created, err := k.getOrCreate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	isSaved, err := k.saveKit.Execute(t.Context(), nil, nil)
	if err != nil || !isSaved {
		t.Fatalf("save = %v, %v; want true, nil", isSaved, err)
	}
	saved, ok := k.saver.getLast()
	if !ok || saved.AccountFingerprint != created.AccountFingerprint {
		t.Error("no kit of the account was saved")
	}
	if k.check.getCount() != 1 {
		t.Errorf("the system check ran %d times, want 1", k.check.getCount())
	}
	if len(k.readKeptWords(t)) != identitylib.WordCount {
		t.Error("a saved kit deleted the words before the check")
	}
}

func TestSaveRecoveryKit_SavesNothingWithoutAProofWhenTheUserCheckFails(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	k.check.fails = identitydomain.ErrUserCheckFailed

	if _, err := k.saveKit.Execute(t.Context(), nil, nil); !errors.Is(err, identitydomain.ErrUserCheckFailed) {
		t.Errorf("error = %v, want ErrUserCheckFailed", err)
	}
	if _, ok := k.saver.getLast(); ok {
		t.Error("a kit was saved without the system check")
	}
}

func TestSaveRecoveryKit_RefusesNoProofAfterTheBackup(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := k.confirm.Execute(t.Context(), getAnswers(k.readKeptWords(t), 1, 2, 3)); err != nil {
		t.Fatal(err)
	}

	if _, err := k.saveKit.Execute(t.Context(), nil, nil); !errors.Is(err, identitydomain.ErrNoKeptWords) {
		t.Errorf("error = %v, want ErrNoKeptWords", err)
	}
}

func TestGetIdentity_ReadsTheBackupFromItsSource(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	found, err := identity.NewGetIdentity(k.deps.WithBackupSource(fakeBackupSource{isBackedUp: true})).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !found.IsBackedUp {
		t.Error("the identity does not read the backup of its source")
	}
}

func TestAccountSetupGetOrCreateIdentity_ReturnsThePublicIdentityItCreates(t *testing.T) {
	t.Parallel()
	keys := newFakeKeyStore()
	account := identity.NewAccount(func() pluginport.KeyStore { return keys }, fakeNames{name: "Laptop"}, testsupport.NewClockAt(getNow()),
		testsupport.GetMachineEntropy(), nil, &fakeChainStore{})
	if _, err := account.GetPublicIdentity(t.Context()); !errors.Is(err, identitydomain.ErrNoIdentity) {
		t.Fatalf("before: error = %v, want ErrNoIdentity", err)
	}

	created, err := identity.NewAccountSetup(account).GetOrCreateIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	public, err := account.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if created.AccountFingerprint != public.AccountFingerprint || len(created.DeviceSignKey) != 32 {
		t.Errorf("created %s, read %s", created.AccountFingerprint, public.AccountFingerprint)
	}
}

func TestStartRestoreOverUnsaved_ReplacesAnIdentityThatIsNotBackedUp(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := k.start.Execute(t.Context(), getLegalWords(), "", true); !errors.Is(err, identitydomain.ErrIdentityExists) {
		t.Fatalf("a plain restore over the identity: error = %v, want ErrIdentityExists", err)
	}

	if err := identity.NewStartRestore(k.deps).ExecuteOverUnsaved(t.Context(), getLegalWords(), "", true); err != nil {
		t.Fatal(err)
	}
	if found, err := k.get.Execute(t.Context()); err != nil || found.AccountFingerprint != accountOfWords(t, getLegalWords()) {
		t.Errorf("identity = %+v, error = %v, want the restored identity in place of the unsaved one", found, err)
	}
	if _, ok := k.keys.getPendingRestore(); !ok {
		t.Error("no restore is pending")
	}
}

func TestStartRestoreOverUnsaved_KeepsTheIdentityForWordsThatAreNotValid(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	created, err := k.getOrCreate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	wrong := slices.Repeat([]string{"zoo"}, 12)

	if err := identity.NewStartRestore(k.deps).ExecuteOverUnsaved(t.Context(), wrong, "", true); !errors.Is(err, identitydomain.ErrInvalidWords) {
		t.Errorf("error = %v, want ErrInvalidWords", err)
	}
	if found, err := k.get.Execute(t.Context()); err != nil || found.AccountFingerprint != created.AccountFingerprint {
		t.Errorf("the identity is gone after words that are not valid: %v", err)
	}
}

func TestStartRestoreOverUnsaved_KeepsABackedUpIdentity(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	created, err := k.getOrCreate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := k.confirm.Execute(t.Context(), getAnswers(k.readKeptWords(t), 2, 4, 6)); err != nil {
		t.Fatal(err)
	}

	err = identity.NewStartRestore(k.deps).ExecuteOverUnsaved(t.Context(), getLegalWords(), "", true)
	if !errors.Is(err, identitydomain.ErrIdentityExists) {
		t.Errorf("error = %v, want ErrIdentityExists", err)
	}
	if found, err := k.get.Execute(t.Context()); err != nil || found.AccountFingerprint != created.AccountFingerprint {
		t.Errorf("the backed up identity is gone: %v", err)
	}
}

func TestStartRestoreOverUnsaved_KeepsTheIdentityWhenTheKeyStoreRefusesTheRestore(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	created, err := k.getOrCreate.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	k.keys.failSets(errBroken)

	err = identity.NewStartRestore(k.deps).ExecuteOverUnsaved(t.Context(), getLegalWords(), "", true)
	k.keys.failSets(nil)

	if !errors.Is(err, identitydomain.ErrKeyStore) {
		t.Errorf("error = %v, want ErrKeyStore", err)
	}
	if found, err := k.get.Execute(t.Context()); err != nil || found.AccountFingerprint != created.AccountFingerprint {
		t.Errorf("the identity is gone after a refused write of the restore: %v", err)
	}
}

func TestGetPublicIdentity_ReadsWhetherTheBackupIsMade(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	read := identity.NewGetPublicIdentity(k.deps)
	before, err := read.Execute(t.Context())
	if err != nil || before.IsBackedUp {
		t.Fatalf("before the check: %+v, %v, want no backup", before.IsBackedUp, err)
	}
	if err := k.confirm.Execute(t.Context(), getAnswers(k.readKeptWords(t), 1, 5, 9)); err != nil {
		t.Fatal(err)
	}

	after, err := read.Execute(t.Context())

	if err != nil || !after.IsBackedUp {
		t.Errorf("after the check: %+v, %v, want the backup", after.IsBackedUp, err)
	}
}

func TestStartRestoreAndGetOrCreateIdentity_FinishBothWhenTheyRunAtTheSameTime(t *testing.T) {
	t.Parallel()
	for range 50 {
		k := newBackupKit()
		var calls sync.WaitGroup
		begin := make(chan struct{})
		calls.Go(func() {
			<-begin
			if err := k.start.Execute(t.Context(), getLegalWords(), "", true); err != nil && !errors.Is(err, identitydomain.ErrIdentityExists) {
				t.Errorf("StartRestore() error = %v, want none or ErrIdentityExists", err)
			}
		})
		calls.Go(func() {
			<-begin
			if _, err := k.getOrCreate.Execute(t.Context()); err != nil && !errors.Is(err, identitydomain.ErrRestorePending) {
				t.Errorf("GetOrCreateIdentity() error = %v, want none or ErrRestorePending", err)
			}
		})
		finished := make(chan struct{})
		go func() {
			calls.Wait()
			close(finished)
		}()
		close(begin)
		select {
		case <-finished:
		case <-time.After(10 * time.Second):
			t.Fatal("a restore and the creation of the identity wait for each other")
		}
	}
}

// TestRecoveryWordsCheck_AsksWithReasonsThatCompleteTheSentenceOfTheSystem checks the reasons the system check shows:
// macOS shows a reason after the name of the app ("Numen is trying to …"), so each starts in lower case and has no
// final period.
func TestRecoveryWordsCheck_AsksWithReasonsThatCompleteTheSentenceOfTheSystem(t *testing.T) {
	t.Parallel()
	k := newBackupKit()
	if _, err := k.getOrCreate.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := k.getWords.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := k.saveKit.Execute(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}

	reasons := k.check.getReasons()
	if len(reasons) != 2 {
		t.Fatalf("the system check was asked %d times, want 2", len(reasons))
	}
	for _, reason := range reasons {
		first, _ := utf8.DecodeRuneInString(reason)
		if !unicode.IsLower(first) || strings.HasSuffix(reason, ".") {
			t.Errorf("reason %q does not complete the sentence \"Numen is trying to …\"", reason)
		}
	}
}
