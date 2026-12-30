package choicefile_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/choicefile"
)

const (
	server = "https://sync.example.org"
	other  = "https://other.example.org"
)

func expectChosen(t *testing.T, choices *choicefile.Choices, account string, want bool) {
	t.Helper()
	isChosen, err := choices.IsChosen(t.Context(), account)
	if err != nil {
		t.Fatal(err)
	}
	if isChosen != want {
		t.Errorf("IsChosen(%q) = %v, want %v", account, isChosen, want)
	}
}

func TestChoices_KeepTheChoiceOfEachAccountAtEachServerAcrossARestart(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	if err := choicefile.New(cache.GetDataDir).GetChoices(server).Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	again := choicefile.New(cache.GetDataDir)

	expectChosen(t, again.GetChoices(server), "acct-1", true)
	expectChosen(t, again.GetChoices(server), "acct-2", false)
	expectChosen(t, again.GetChoices(other), "acct-1", false)
}

func TestChoices_ClearForgetsOnlyTheAccountAtTheServer(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	choices := choicefile.New(cache.GetDataDir)
	for _, one := range []struct{ server, account string }{{server, "acct-1"}, {server, "acct-2"}, {other, "acct-1"}} {
		if err := choices.GetChoices(one.server).Choose(t.Context(), one.account); err != nil {
			t.Fatal(err)
		}
	}

	if err := choices.GetChoices(server).ForgetDeleted(t.Context(), "acct-1", []byte("device-1")); err != nil {
		t.Fatal(err)
	}

	expectChosen(t, choices.GetChoices(server), "acct-1", false)
	expectChosen(t, choices.GetChoices(server), "acct-2", true)
	expectChosen(t, choices.GetChoices(other), "acct-1", true)
}

func TestChoices_LastWhileThePluginRunsWhereTheHostGrantsNoFolder(t *testing.T) {
	t.Setenv(cache.EnvDataDir, "")
	choices := choicefile.New(cache.GetDataDir)

	if err := choices.GetChoices(server).Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	expectChosen(t, choices.GetChoices(server), "acct-1", true)
	expectChosen(t, choicefile.New(cache.GetDataDir).GetChoices(server), "acct-1", false)
}

func TestChoices_HandlesDuplicateChooseAndLastClear(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)
	choices := choicefile.New(cache.GetDataDir)
	c := choices.GetChoices(server)

	path := filepath.Join(dir, "choices.json")
	if err := c.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	if err := c.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `["acct-1"]`) {
		t.Errorf("duplicate Choose wrote %s", string(raw))
	}

	if err := c.ForgetDeleted(t.Context(), "acct-1", []byte("device-1")); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"servers":{}`) {
		t.Errorf("clearing last account should delete server key, got %s", string(raw))
	}
	expectChosen(t, c, "acct-1", false)
}

func TestChoices_RecordTheRestoreOfADeviceOnceAtOneServer(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	restore := func(address, device string) {
		t.Helper()
		if err := choicefile.New(cache.GetDataDir).GetChoices(address).ChooseRestored(t.Context(), "acct-1", []byte(device)); err != nil {
			t.Fatal(err)
		}
	}
	choices := choicefile.New(cache.GetDataDir)

	restore(server, "device-1")
	restore(other, "device-1")
	expectChosen(t, choices.GetChoices(server), "acct-1", true)
	expectChosen(t, choices.GetChoices(other), "acct-1", false)

	if err := choices.GetChoices(server).ForgetDeleted(t.Context(), "acct-1", []byte("device-1")); err != nil {
		t.Fatal(err)
	}
	restore(server, "device-1")
	expectChosen(t, choices.GetChoices(server), "acct-1", false)

	restore(server, "device-2")
	expectChosen(t, choices.GetChoices(server), "acct-1", true)
}

func TestChoices_InvalidAddressAndCorruptOrNullJSON(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)

	// Invalid URL falls back to raw server string.
	rawServer := "://not-a-url"
	choices := choicefile.New(cache.GetDataDir)
	if err := choices.GetChoices(rawServer).Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	expectChosen(t, choices.GetChoices(rawServer), "acct-1", true)

	// Null servers field in JSON is initialized before writing.
	path := filepath.Join(dir, "choices.json")
	if err := os.WriteFile(path, []byte(`{"servers":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := choices.GetChoices(server).Choose(t.Context(), "acct-2"); err != nil {
		t.Fatalf("Choose over null servers: %v", err)
	}
	expectChosen(t, choices.GetChoices(server), "acct-2", true)

	// Malformed JSON returns an error on IsChosen and Choose.
	if err := os.WriteFile(path, []byte(`{bad`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := choices.GetChoices(server).IsChosen(t.Context(), "acct-2"); err == nil {
		t.Error("IsChosen on malformed JSON: expected error")
	}
	if err := choices.GetChoices(server).Choose(t.Context(), "acct-2"); err == nil {
		t.Error("Choose on malformed JSON: expected error")
	}

	// Read error when choices.json is a directory.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := choices.GetChoices(server).IsChosen(t.Context(), "acct-2"); err == nil {
		t.Error("IsChosen on directory: expected error")
	}
}

func TestChoices_WriteErrorWhenDataDirIsAFile(t *testing.T) {
	fileAsDir := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(fileAsDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(cache.EnvDataDir, filepath.Join(fileAsDir, "sub"))
	if err := choicefile.New(cache.GetDataDir).GetChoices(server).Choose(t.Context(), "acct-1"); err == nil {
		t.Error("expected write error when data dir parent is a file")
	}
}

func expectPending(t *testing.T, choices *choicefile.Choices, account string, want bool) {
	t.Helper()
	isPending, err := choices.IsDeletionPending(t.Context(), account)
	if err != nil {
		t.Fatal(err)
	}
	if isPending != want {
		t.Errorf("IsDeletionPending(%q) = %v, want %v", account, isPending, want)
	}
}

func TestChoices_KeepADeletionThatWaitsAcrossARestartApartFromTheChoice(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	choices := choicefile.New(cache.GetDataDir).GetChoices(server)
	if err := choices.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	if err := choices.MarkDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	again := choicefile.New(cache.GetDataDir)

	expectPending(t, again.GetChoices(server), "acct-1", true)
	expectPending(t, again.GetChoices(other), "acct-1", false)
	expectChosen(t, again.GetChoices(server), "acct-1", true)
	if err := again.GetChoices(server).ClearDeletion(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	expectPending(t, choicefile.New(cache.GetDataDir).GetChoices(server), "acct-1", false)
	expectChosen(t, choicefile.New(cache.GetDataDir).GetChoices(server), "acct-1", true)
}

func expectNewChoice(t *testing.T, choices *choicefile.Choices, want bool, when string) {
	t.Helper()
	if isNew, err := choices.IsNewChoice(t.Context(), "acct-1"); err != nil || isNew != want {
		t.Errorf("%s: IsNewChoice = %v, %v; want %v", when, isNew, err, want)
	}
}

func TestChoices_AChoiceIsNewUntilADeviceSignsIn(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	choices := choicefile.New(cache.GetDataDir).GetChoices(server)
	expectNewChoice(t, choices, false, "before the choice")
	if err := choices.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	expectNewChoice(t, choices, true, "after the choice")
	if err := choices.RecordSignIn(t.Context(), "acct-1", []byte("device-1")); err != nil {
		t.Fatal(err)
	}
	expectNewChoice(t, choicefile.New(cache.GetDataDir).GetChoices(server), false, "after the sign-in and a restart")
	if err := choices.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	expectNewChoice(t, choices, false, "after the same choice again")
}

func TestChoices_AChoiceOfAnEarlierVersionIsForgottenWithTheDeletedAccount(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)
	if err := os.WriteFile(filepath.Join(dir, "choices.json"), []byte(`{"servers":{"`+server+`":["acct-1"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	choices := choicefile.New(cache.GetDataDir).GetChoices(server)
	expectNewChoice(t, choices, false, "after an update")

	if err := choices.ForgetDeleted(t.Context(), "acct-1", []byte("device-1")); err != nil {
		t.Fatal(err)
	}

	expectChosen(t, choices, "acct-1", false)
}

func TestChoices_ARestoreRenewsAChoiceOfAnEarlierVersionOnceTheDeletedAccountIsForgotten(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(cache.EnvDataDir, dir)
	if err := os.WriteFile(filepath.Join(dir, "choices.json"), []byte(`{"servers":{"`+server+`":["acct-1"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	choices := choicefile.New(cache.GetDataDir).GetChoices(server)
	if err := choices.ChooseRestored(t.Context(), "acct-1", []byte("device-2")); err != nil {
		t.Fatal(err)
	}
	expectNewChoice(t, choices, false, "after the restore: the links of the old account are not forgotten yet")

	if err := choices.ForgetDeleted(t.Context(), "acct-1", []byte("device-2")); err != nil {
		t.Fatal(err)
	}

	expectChosen(t, choices, "acct-1", true)
	expectNewChoice(t, choices, true, "after the deleted account was forgotten")
}

func TestChoices_ForgetDeletedKeepsTheChoiceOfAnIdentityRestoredSinceOnce(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	choices := choicefile.New(cache.GetDataDir).GetChoices(server)
	if err := choices.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	if err := choices.RecordSignIn(t.Context(), "acct-1", []byte("device-1")); err != nil {
		t.Fatal(err)
	}

	if err := choices.ForgetDeleted(t.Context(), "acct-1", []byte("device-2")); err != nil {
		t.Fatal(err)
	}
	expectChosen(t, choices, "acct-1", true)
	expectNewChoice(t, choices, true, "after the account was deleted under a restored identity")

	if err := choices.ForgetDeleted(t.Context(), "acct-1", []byte("device-2")); err != nil {
		t.Fatal(err)
	}
	expectChosen(t, choices, "acct-1", false)
}
