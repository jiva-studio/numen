package datafile_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/datafile"
)

func TestFile_KeepsTheWaitingDeletionsAndTheSightingsAcrossARestart(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	before := datafile.New(cache.GetDataDir)
	if err := before.GetDeletions("https://account.example").MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	if err := before.WriteEntrySightings(t.Context(), map[string]int64{"entry": 42}); err != nil {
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
	if seen, err := after.ReadEntrySightings(t.Context()); err != nil || !maps.Equal(seen, map[string]int64{"entry": 42}) {
		t.Errorf("ReadEntrySightings = %v, %v; want the sighting kept", seen, err)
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

	if err := datafile.New(cache.GetDataDir).WriteEntrySightings(t.Context(), map[string]int64{"entry": 42}); err != nil {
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
	if err := file.WriteEntrySightings(t.Context(), map[string]int64{"entry": 42}); err != nil {
		t.Fatal(err)
	}

	if isPending, err := deletions.IsDeletionPending(t.Context(), "acct-1"); err != nil || !isPending {
		t.Errorf("IsDeletionPending = %v, %v; want the deletion waiting", isPending, err)
	}
	if seen, err := file.ReadEntrySightings(t.Context()); err != nil || !maps.Equal(seen, map[string]int64{"entry": 42}) {
		t.Errorf("ReadEntrySightings = %v, %v; want the sighting", seen, err)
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

	_, readErr := file.ReadEntrySightings(t.Context())
	_, pendingErr := deletions.IsDeletionPending(t.Context(), "acct-1")
	markErr := deletions.MarkDeletion(t.Context(), "acct-1")

	if readErr == nil || pendingErr == nil || markErr == nil {
		t.Errorf("ReadEntrySightings = %v, IsDeletionPending = %v, MarkDeletion = %v; want each to fail", readErr, pendingErr, markErr)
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

	_, err := datafile.New(cache.GetDataDir).ReadEntrySightings(t.Context())

	if _, isPathError := errors.AsType[*fs.PathError](err); !isPathError {
		t.Errorf("ReadEntrySightings = %v, want the error of the file system", err)
	}
}

func TestFile_MarksADeletionInADataFileWithOnlySightings(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	if err := datafile.New(cache.GetDataDir).WriteEntrySightings(t.Context(), map[string]int64{"entry": 42}); err != nil {
		t.Fatal(err)
	}
	deletions := datafile.New(cache.GetDataDir).GetDeletions("https://account.example")

	if err := deletions.MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	if isPending, err := deletions.IsDeletionPending(t.Context(), "acct-1"); err != nil || !isPending {
		t.Errorf("IsDeletionPending = %v, %v; want the deletion waiting", isPending, err)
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

	err := datafile.New(cache.GetDataDir).WriteEntrySightings(t.Context(), map[string]int64{"entry": 42})

	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("WriteEntrySightings = %v, want the error of the file system", err)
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
