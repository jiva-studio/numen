package listheads_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/boundarytest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
)

func TestExecute_ListsTheHeadsOfAVaultThatAComputerRevokedWithTheCatalogBoundaryMade(t *testing.T) {
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	first := synctest.NewFirstComputer(t, server, clock, "Test", words)
	first.Connect(t, "Test")
	remote := first.Link(t, "Test").RemoteVaultID
	second := synctest.NewSecondComputer(t, server, clock, "Copy", words, first)
	second.ConnectExisting(t, "Copy", remote)
	second.WriteNote("Copy", "Soup.md", "leek")
	if err := second.Sync(t.Context(), "Copy"); err != nil {
		t.Fatal(err)
	}
	boundarytest.RevokeWithBoundaries(t, words, first, []identity.LogPosition{boundarytest.GetCatalogBoundary(t, second)}, second)

	heads, err := second.PreviewDeps().Heads.Execute(t.Context(), remote)

	if err != nil || len(heads) != 1 || heads[0].Path != "Soup.md" {
		t.Errorf("heads = %+v, error = %v, want the head of Soup.md", heads, err)
	}
}
