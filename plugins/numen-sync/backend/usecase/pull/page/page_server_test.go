package page_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/ownstacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/storetest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/commit"
)

type vaultPages struct {
	session *stacktest.Session
	uploads groups.Uploads
	vault   transfer.Vault
}

func newVaultPages(t *testing.T) *vaultPages {
	t.Helper()
	session := stacktest.StartSession(t, stacktest.DefaultPlan)
	host := storetest.NewHost("Test")
	return &vaultPages{session: session, uploads: session.NewUploads(host, session.NewState(host)), vault: session.CreateVault(t)}
}

func (p *vaultPages) read(t *testing.T, since uint64, limit uint32) note.RevisionPage {
	t.Helper()
	current, err := p.uploads.Revisions.GetPage(t.Context(), p.vault.ID, since, limit)
	if err != nil {
		t.Fatal(err)
	}
	return current
}

func (p *vaultPages) remove(t *testing.T, record transfer.FileRecord) {
	t.Helper()
	in := transfer.RemoveInput{Vault: p.vault, Records: []transfer.FileRecord{record}}
	outcomes, err := commit.NewCommitRemovals(p.uploads.NewCommitDeps()).Execute(t.Context(), in)
	if err != nil || len(outcomes) != 1 || outcomes[0].Status != transfer.Committed {
		t.Fatalf("remove %s = %+v, %v, want committed", record.Path, outcomes, err)
	}
}

func TestGetPage_ResetsAListingWhenTheServerForgetsARemovalBetweenTwoPages(t *testing.T) {
	own := ownstacktest.Get(t)
	p := newVaultPages(t)
	shopping := p.session.CommitNote(t, p.vault, "Shopping list.md", "milk")
	plan := p.session.CommitNote(t, p.vault, "Plan.md", "tea")
	first := p.read(t, 0, 1)
	if !first.HasMore || len(first.Changes) != 1 || !bytes.Equal(first.Changes[0].GetFileID(), shopping.FileID) {
		t.Fatalf("first page = %+v, want the shopping list and more to come", first)
	}
	p.remove(t, shopping.Record)
	own.ForgetRemovals(t)

	second := p.read(t, first.NextSeq, 1)
	listing := p.read(t, 0, 0)

	if !second.IsReset || second.HeadSeq <= first.HeadSeq {
		t.Errorf("second page = %+v, want a reset with a head above %d", second, first.HeadSeq)
	}
	if listing.HasMore || len(listing.Changes) != 1 || !bytes.Equal(listing.Changes[0].GetFileID(), plan.FileID) {
		t.Errorf("listing = %+v, want only the plan", listing)
	}
	if listing.HeadSeq != second.HeadSeq || listing.HeadSeq <= listing.Changes[0].Seq {
		t.Errorf("head of the listing = %d, want the head %d of the forgotten removal", listing.HeadSeq, second.HeadSeq)
	}
}

func TestGetPage_NamesTheRestoreEpochOnThePageAfterARestore(t *testing.T) {
	own := ownstacktest.Get(t)
	p := newVaultPages(t)
	p.session.CommitNote(t, p.vault, "Shopping list.md", "milk")
	plan := p.session.CommitNote(t, p.vault, "Plan.md", "tea")

	first := p.read(t, 0, 1)
	id := own.CreateRestoreEpoch(t)
	second := p.read(t, first.NextSeq, 1)

	if !first.HasMore || len(first.RestoreEpochID) != 0 {
		t.Errorf("first page = %+v, want more to come and no restore epoch", first)
	}
	if !bytes.Equal(second.RestoreEpochID, id) {
		t.Errorf("epoch of the second page = %x, want %x", second.RestoreEpochID, id)
	}
	if len(second.Changes) != 1 || !bytes.Equal(second.Changes[0].GetFileID(), plan.FileID) {
		t.Errorf("second page = %+v, want the plan", second)
	}
}

func TestGetPage_ReturnsALowerHeadAndNoEpochAfterAnUnannouncedRollBack(t *testing.T) {
	own := ownstacktest.Get(t)
	p := newVaultPages(t)
	p.session.CommitNote(t, p.vault, "Shopping list.md", "milk")
	firstPage := p.read(t, 0, 0)
	snapshot := own.CreateSnapshot(t)
	p.session.CommitNote(t, p.vault, "Plan.md", "tea")
	p.session.CommitNote(t, p.vault, "Recipes.md", "soup")
	before := p.read(t, firstPage.NextSeq, 0)
	own.RollBack(t, snapshot)
	food := p.session.CommitNote(t, p.vault, "Food.md", "eggs")

	after := p.read(t, firstPage.NextSeq, 0)

	if after.HeadSeq >= before.HeadSeq || after.HeadSeq <= firstPage.HeadSeq {
		t.Errorf("head after the roll back = %d, want it below %d and above %d", after.HeadSeq, before.HeadSeq, firstPage.HeadSeq)
	}
	if after.IsReset || len(after.RestoreEpochID) != 0 {
		t.Errorf("page after the roll back = %+v, want no reset and no restore epoch", after)
	}
	if len(after.Changes) != 1 || !bytes.Equal(after.Changes[0].GetFileID(), food.FileID) {
		t.Errorf("changes after the roll back = %+v, want only the food", after.Changes)
	}
}
