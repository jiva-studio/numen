package datafile_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/datafile"
)

func TestFile_KeepsTheWaitingDeletionsAcrossARestart(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	before := datafile.New(cache.GetDataDir)
	if err := before.GetDeletions("https://account.example").MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	after := datafile.New(cache.GetDataDir)

	isPending, err := after.GetDeletions("https://account.example/").IsDeletionPending(t.Context(), "acct-1")
	if err != nil || !isPending {
		t.Errorf("IsDeletionPending = %v, %v; want the deletion still waiting", isPending, err)
	}
	if other, err := after.GetDeletions("https://other.example").IsDeletionPending(t.Context(), "acct-1"); err != nil || other {
		t.Errorf("IsDeletionPending at another server = %v, %v; want false", other, err)
	}
}

func TestFile_ForgetsADeletionOnceItIsCleared(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	deletions := datafile.New(cache.GetDataDir).GetDeletions("https://account.example")
	if err := deletions.MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if err := deletions.ClearDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if isPending, err := datafile.New(cache.GetDataDir).GetDeletions("https://account.example").IsDeletionPending(t.Context(), "acct-1"); err != nil || isPending {
		t.Errorf("IsDeletionPending = %v, %v; want false", isPending, err)
	}
}

func skipWithoutPermissions(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("file permissions do not hold here")
	}
}

func TestFile_KeepsItsDataInAFileOnlyThisUserReads(t *testing.T) {
	skipWithoutPermissions(t)
	dir := filepath.Join(t.TempDir(), "account")
	t.Setenv(cache.EnvDataDir, dir)

	if err := datafile.New(cache.GetDataDir).GetDeletions("https://account.example").MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	folder, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Stat(filepath.Join(dir, "account.json"))
	if err != nil {
		t.Fatal(err)
	}
	if folder.Mode().Perm() != 0o700 || file.Mode().Perm() != 0o600 {
		t.Errorf("folder %v and file %v, want 0700 and 0600", folder.Mode().Perm(), file.Mode().Perm())
	}
}

func TestFile_KeepsTheDataInMemoryWhereTheHostGrantsNoFolder(t *testing.T) {
	t.Setenv(cache.EnvDataDir, "")
	t.Chdir(t.TempDir())
	file := datafile.New(cache.GetDataDir)
	deletions := file.GetDeletions("https://account.example")

	if err := deletions.MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if isPending, err := deletions.IsDeletionPending(t.Context(), "acct-1"); err != nil || !isPending {
		t.Errorf("IsDeletionPending = %v, %v; want the deletion waiting", isPending, err)
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Errorf("the working folder holds %v, %v; want nothing written", entries, err)
	}
}

func TestFile_ReportsADataFileItCannotRead(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)
	path := filepath.Join(dir, "account.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := datafile.New(cache.GetDataDir)
	deletions := file.GetDeletions("https://account.example")

	_, readErr := file.GetChoices("https://account.example").IsChosen(t.Context(), "acct-1")
	_, pendingErr := deletions.IsDeletionPending(t.Context(), "acct-1")
	markErr := deletions.MarkDeletion(t.Context(), "acct-1")

	if readErr == nil || pendingErr == nil || markErr == nil {
		t.Errorf("IsChosen = %v, IsDeletionPending = %v, MarkDeletion = %v; want each to fail", readErr, pendingErr, markErr)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "{not json" {
		t.Errorf("the data file holds %q, %v; want it left as it was", content, err)
	}
}

func TestFile_KeepsTheCauseWhenTheDataFileIsAFolder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)
	if err := os.Mkdir(filepath.Join(dir, "account.json"), 0o700); err != nil {
		t.Fatal(err)
	}

	_, err := datafile.New(cache.GetDataDir).GetDeletions("https://account.example").IsDeletionPending(t.Context(), "acct-1")

	if _, isPathError := errors.AsType[*fs.PathError](err); !isPathError {
		t.Errorf("IsDeletionPending = %v, want the error of the file system", err)
	}
}

func TestFile_KeepsTheDeletionsOfTwoAddressesThatAreNotAddressesApart(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	file := datafile.New(cache.GetDataDir)

	if err := file.GetDeletions("account one").MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if isPending, err := file.GetDeletions("account two").IsDeletionPending(t.Context(), "acct-1"); err != nil || isPending {
		t.Errorf("IsDeletionPending at the other address = %v, %v; want false", isPending, err)
	}
}

func TestFile_ClearsOneDeletionAndKeepsTheOthersOfTheServer(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	deletions := datafile.New(cache.GetDataDir).GetDeletions("https://account.example")
	for _, account := range []string{"acct-1", "acct-2", "acct-3"} {
		if err := deletions.MarkDeletion(t.Context(), account); err != nil {
			t.Fatal(err)
		}
	}

	if err := deletions.ClearDeletion(t.Context(), "acct-2"); err != nil {
		t.Fatal(err)
	}
	if err := deletions.ClearDeletion(t.Context(), "acct-3"); err != nil {
		t.Fatal(err)
	}

	for account, want := range map[string]bool{"acct-1": true, "acct-2": false, "acct-3": false} {
		if isPending, err := deletions.IsDeletionPending(t.Context(), account); err != nil || isPending != want {
			t.Errorf("IsDeletionPending(%s) = %v, %v; want %v", account, isPending, err, want)
		}
	}
}

func TestFile_WritesNothingForAChangeThatChangesNothing(t *testing.T) {
	skipWithoutPermissions(t)
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)
	deletions := datafile.New(cache.GetDataDir).GetDeletions("https://account.example")
	if err := deletions.MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})

	again := deletions.MarkDeletion(t.Context(), "acct-1")
	unknown := deletions.ClearDeletion(t.Context(), "acct-9")
	other := deletions.MarkDeletion(t.Context(), "acct-2")

	if again != nil || unknown != nil {
		t.Errorf("MarkDeletion again = %v, ClearDeletion of an unknown account = %v; want both done without a write", again, unknown)
	}
	if !errors.Is(other, fs.ErrPermission) {
		t.Errorf("MarkDeletion in a folder this user cannot write = %v, want the error of the file system", other)
	}
}

func TestFile_ReportsAFolderItCannotMake(t *testing.T) {
	skipWithoutPermissions(t)
	parent := t.TempDir()
	if err := os.Chmod(parent, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(parent, 0o700); err != nil {
			t.Error(err)
		}
	})
	t.Setenv(cache.EnvDataDir, filepath.Join(parent, "account"))

	err := datafile.New(cache.GetDataDir).GetDeletions("https://account.example").MarkDeletion(t.Context(), "acct-1")

	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("MarkDeletion = %v, want the error of the file system", err)
	}
}

func TestFile_KeepsTheChoiceOfEachServerAcrossARestart(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	if err := datafile.New(cache.GetDataDir).GetChoices("https://account.example").Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	after := datafile.New(cache.GetDataDir)

	if isChosen, err := after.GetChoices("https://account.example/").IsChosen(t.Context(), "acct-1"); err != nil || !isChosen {
		t.Errorf("IsChosen = %v, %v; want the choice kept", isChosen, err)
	}
	if isChosen, err := after.GetChoices("https://other.example").IsChosen(t.Context(), "acct-1"); err != nil || isChosen {
		t.Errorf("IsChosen at another server = %v, %v; want false", isChosen, err)
	}
	if isChosen, err := after.GetChoices("https://account.example").IsChosen(t.Context(), "acct-2"); err != nil || isChosen {
		t.Errorf("IsChosen of another account = %v, %v; want false", isChosen, err)
	}
}

func TestFile_AConfirmedDeletionForgetsTheChoiceOfOneAccountAtOneServer(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	file := datafile.New(cache.GetDataDir)
	server, other := file.GetChoices("https://account.example"), file.GetChoices("https://other.example")
	for _, one := range []struct {
		choices *datafile.Choices
		account string
	}{{server, "acct-1"}, {server, "acct-2"}, {other, "acct-1"}} {
		if err := one.choices.Choose(t.Context(), one.account); err != nil {
			t.Fatal(err)
		}
	}

	deletions := file.GetDeletions("https://account.example")
	if err := errors.Join(deletions.MarkDeletion(t.Context(), "acct-1"), deletions.ConfirmDeletion(t.Context(), "acct-1")); err != nil {
		t.Fatal(err)
	}
	isPending, pendingErr := deletions.IsDeletionPending(t.Context(), "acct-1")
	isConfirmed, confirmedErr := deletions.IsDeletionConfirmed(t.Context(), "acct-1")
	if pendingErr != nil || confirmedErr != nil || isPending || !isConfirmed {
		t.Errorf("pending %v, confirmed %v (%v, %v); want the deletion confirmed", isPending, isConfirmed, pendingErr, confirmedErr)
	}
	if err := deletions.ClearDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	if isConfirmed, err := deletions.IsDeletionConfirmed(t.Context(), "acct-1"); err != nil || isConfirmed {
		t.Errorf("after the end of the deletion: confirmed %v, %v; want none", isConfirmed, err)
	}

	after := datafile.New(cache.GetDataDir)
	for _, one := range []struct {
		address, account string
		want             bool
	}{{"https://account.example", "acct-1", false}, {"https://account.example", "acct-2", true}, {"https://other.example", "acct-1", true}} {
		if isChosen, err := after.GetChoices(one.address).IsChosen(t.Context(), one.account); err != nil || isChosen != one.want {
			t.Errorf("IsChosen of %s at %s = %v, %v; want %v", one.account, one.address, isChosen, err, one.want)
		}
	}
}

func TestFile_ReportsAChoiceItCannotReadWithTheCause(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)
	if err := os.WriteFile(filepath.Join(dir, "account.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	isChosen, err := datafile.New(cache.GetDataDir).GetChoices("https://account.example").IsChosen(t.Context(), "acct-1")

	if _, isSyntax := errors.AsType[*json.SyntaxError](err); !isSyntax || isChosen {
		t.Errorf("IsChosen = %v, %v; want the syntax error of the data file", isChosen, err)
	}
}

func writeNullLists(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)
	if err := os.WriteFile(filepath.Join(dir, "account.json"), []byte(`{"chosen":null,"deletions":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFile_RecordsAChoiceInADataFileWhoseListsAreNull(t *testing.T) {
	writeNullLists(t)
	choices := datafile.New(cache.GetDataDir).GetChoices("https://account.example")

	if err := choices.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if isChosen, err := choices.IsChosen(t.Context(), "acct-1"); err != nil || !isChosen {
		t.Errorf("IsChosen = %v, %v; want the choice kept", isChosen, err)
	}
}

func TestFile_RecordsADeletionInADataFileWhoseListsAreNull(t *testing.T) {
	writeNullLists(t)
	deletions := datafile.New(cache.GetDataDir).GetDeletions("https://account.example")

	if err := deletions.MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if isPending, err := deletions.IsDeletionPending(t.Context(), "acct-1"); err != nil || !isPending {
		t.Errorf("IsDeletionPending = %v, %v; want the deletion waiting", isPending, err)
	}
}

func TestFile_AChoiceIsNewUntilADeviceSignsIn(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	device := []byte("device-1")
	expectNew := func(when string, want bool) {
		t.Helper()
		if isNew, err := datafile.New(cache.GetDataDir).GetChoices("https://account.example").IsNewChoice(t.Context(), "acct-1"); err != nil || isNew != want {
			t.Errorf("%s: IsNewChoice = %v, %v; want %v", when, isNew, err, want)
		}
	}
	choices := datafile.New(cache.GetDataDir).GetChoices("https://account.example")
	expectNew("before the choice", false)
	if err := choices.RecordSignIn(t.Context(), "acct-1", device); err != nil {
		t.Fatal(err)
	}
	expectNew("after a sign-in without a choice", false)
	if err := choices.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	expectNew("after the choice", true)
	if err := choices.RecordSignIn(t.Context(), "acct-1", device); err != nil {
		t.Fatal(err)
	}
	expectNew("after the sign-in", false)
	if err := choices.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	expectNew("after the same choice again", false)
}

func TestFile_AChoiceOfAnEarlierVersionIsNotNew(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)
	if err := os.WriteFile(filepath.Join(dir, "account.json"), []byte(`{"chosen":{"https://account.example":["acct-1"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	choices := datafile.New(cache.GetDataDir).GetChoices("https://account.example")

	isNew, err := choices.IsNewChoice(t.Context(), "acct-1")
	forgetErr := choices.ForgetDeleted(t.Context(), "acct-1", []byte("device-1"))
	isChosen, readErr := choices.IsChosen(t.Context(), "acct-1")

	if err != nil || forgetErr != nil || readErr != nil || isNew || isChosen {
		t.Errorf("IsNewChoice = %v, then chosen %v (%v, %v, %v); want a choice that opens no deleted account and is forgotten with it", isNew, isChosen, err, forgetErr, readErr)
	}
}

func TestFile_ForgetDeletedChangesNoChoiceWhileADeletionOfThisDeviceWaits(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	file := datafile.New(cache.GetDataDir)
	choices := file.GetChoices("https://account.example")
	if err := errors.Join(choices.Choose(t.Context(), "acct-1"), file.GetDeletions("https://account.example").MarkDeletion(t.Context(), "acct-1")); err != nil {
		t.Fatal(err)
	}

	err := choices.ForgetDeleted(t.Context(), "acct-1", []byte("device-1"))

	if isChosen, readErr := choices.IsChosen(t.Context(), "acct-1"); err != nil || readErr != nil || !isChosen {
		t.Errorf("chosen %v (%v, %v), want the choice left to the end of the deletion", isChosen, err, readErr)
	}
}

func TestFile_ForgetDeletedKeepsAChoiceOnlyForAnIdentityRestoredSince(t *testing.T) {
	for name, one := range map[string]struct {
		signedIn, forgottenBy string
		want                  bool
	}{
		"the device that signed in":               {signedIn: "device-1", forgottenBy: "device-1", want: false},
		"a device restored since":                 {signedIn: "device-1", forgottenBy: "device-2", want: true},
		"a new choice the server refused as well": {signedIn: "", forgottenBy: "device-1", want: false},
	} {
		t.Setenv(cache.EnvDataDir, t.TempDir())
		choices := datafile.New(cache.GetDataDir).GetChoices("https://account.example")
		if err := choices.Choose(t.Context(), "acct-1"); err != nil {
			t.Fatal(err)
		}
		if one.signedIn != "" {
			if err := choices.RecordSignIn(t.Context(), "acct-1", []byte(one.signedIn)); err != nil {
				t.Fatal(err)
			}
		}

		if err := choices.ForgetDeleted(t.Context(), "acct-1", []byte(one.forgottenBy)); err != nil {
			t.Fatal(err)
		}

		isChosen, err := choices.IsChosen(t.Context(), "acct-1")
		isNew, newErr := choices.IsNewChoice(t.Context(), "acct-1")
		if err != nil || newErr != nil || isChosen != one.want || isNew != one.want {
			t.Errorf("%s: chosen %v, new %v (%v, %v); want %v for both", name, isChosen, isNew, err, newErr, one.want)
		}
	}
}
