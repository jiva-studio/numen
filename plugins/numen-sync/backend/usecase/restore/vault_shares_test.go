package restore

import (
	"bytes"
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type stubShares []share.Root

func (s stubShares) Execute(context.Context, domain.VaultID) ([]share.Root, error) { return s, nil }

func newFixtureOfOneNote(t *testing.T) *restoreFixture {
	t.Helper()
	f := newRestoreFixture(t)
	f.addLocalFile("Food/Soup.md", []byte("carrots"), 7)
	f.state.records = []transfer.FileRecord{{FileID: makeTestID(0x01), Path: "Food/Soup.md", BaseHash: "h", HeadRev: makeTestID(0x91), Version: 2}}
	return f
}

func TestRecoverVault_SendsWithTheSharesOfTheVault(t *testing.T) {
	t.Parallel()
	f := newFixtureOfOneNote(t)
	deps := f.deps()
	deps.Shares = stubShares{{ID: makeTestID(0x51), Folder: "Food"}}

	if err := NewRecoverVault(deps).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	if len(f.commit.inputs) != 1 {
		t.Fatalf("%d commits, want one", len(f.commit.inputs))
	}
	if got := f.commit.inputs[0].Shares; len(got) != 1 || !bytes.Equal(got[0].ID, makeTestID(0x51)) {
		t.Errorf("shares of the commit = %+v, want the share of Food", got)
	}
}

func TestRecoverVault_KeepsAChangeOfTheLinkMadeWhileItRuns(t *testing.T) {
	t.Parallel()
	f := newFixtureOfOneNote(t)
	f.epochs.id = []byte("epoch-0001")
	f.revisions.pages = []note.RevisionPage{{RestoreEpochID: f.epochs.id}}
	f.commit.fn = func(ports.CommitInput) ([]ports.CommitOutcome, error) {
		return nil, f.state.UpdateLink(t.Context(), "v1", func(link *vaultlink.Link) error {
			link.CatalogName = "Renamed"
			return nil
		})
	}

	if err := NewRecoverVault(f.deps()).Execute(t.Context(), "v1"); err != nil {
		t.Fatal(err)
	}

	if link := f.state.link; link.CatalogName != "Renamed" || !bytes.Equal(link.RestoreEpochID, f.epochs.id) {
		t.Errorf("link = name %q, epoch %q, want the name Renamed and the epoch of the recovery", link.CatalogName, link.RestoreEpochID)
	}
}
