package choicefile_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/choicefile"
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
	if err := choicefile.New().GetChoices(server).Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	again := choicefile.New()

	expectChosen(t, again.GetChoices(server), "acct-1", true)
	expectChosen(t, again.GetChoices(server), "acct-2", false)
	expectChosen(t, again.GetChoices(other), "acct-1", false)
}

func TestChoices_ClearForgetsOnlyTheAccountAtTheServer(t *testing.T) {
	t.Setenv(cache.EnvDataDir, t.TempDir())
	choices := choicefile.New()
	for _, one := range []struct{ server, account string }{{server, "acct-1"}, {server, "acct-2"}, {other, "acct-1"}} {
		if err := choices.GetChoices(one.server).Choose(t.Context(), one.account); err != nil {
			t.Fatal(err)
		}
	}

	if err := choices.GetChoices(server).Clear(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	expectChosen(t, choices.GetChoices(server), "acct-1", false)
	expectChosen(t, choices.GetChoices(server), "acct-2", true)
	expectChosen(t, choices.GetChoices(other), "acct-1", true)
}

func TestChoices_LastWhileThePluginRunsWhereTheHostGrantsNoFolder(t *testing.T) {
	t.Setenv(cache.EnvDataDir, "")
	choices := choicefile.New()

	if err := choices.GetChoices(server).Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}

	expectChosen(t, choices.GetChoices(server), "acct-1", true)
	expectChosen(t, choicefile.New().GetChoices(server), "acct-1", false)
}
