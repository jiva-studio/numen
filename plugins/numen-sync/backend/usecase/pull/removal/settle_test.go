package removal_test

import (
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

func TestSettle_AsksTheGuardAboutEveryNoteThatWaits(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.Guard.Verdict = transfer.Pause
	records := []transfer.FileRecord{
		{FileID: pulltest.MakeFileID(1), Path: "Plan.md", BaseHash: "h1", HeadRev: []byte{1}, Version: 1},
		{FileID: pulltest.MakeFileID(2), Path: "Draft.md", BaseHash: "h2", HeadRev: []byte{2}, Version: 1},
	}
	w.SetRecords(records...)
	want := transfer.GuardInput{Vault: pulltest.Vault, Direction: transfer.DirectionApply, Tracked: 2}
	for i, record := range records {
		w.Files.Stats[record.Path] = domain.FileStat{Path: record.Path, Hash: record.BaseHash}
		removal := w.MakeRemoval(uint64(i)+9, record.FileID, 2)
		if err := w.Removals.Apply(t.Context(), removal, record, true); err != nil {
			t.Fatal(err)
		}
		want.Candidates = append(want.Candidates, transfer.Removal{FileID: record.FileID, Path: record.Path, BaseHash: record.BaseHash, RevID: removal.ID})
	}

	if _, err := w.Removals.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := w.Guard.Inputs; len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("guard inputs = %+v, want one of %+v", got, want)
	}
}

func TestSettle_RetiresARemovedNoteAtTheVersionOfItsRemoval(t *testing.T) {
	n := makeRemovedNote(t, "plan")

	n.settle(t)

	if _, isKnown := n.world.Records.Get(n.record.FileID); isKnown {
		t.Error("the record of the removed note is still kept")
	}
	if got := n.world.Link.GetFloor(n.record.FileID); got != 2 {
		t.Errorf("floor = %d, want 2, so an older revision does not bring the note back", got)
	}
}

func TestSettle_RemovesAFileListedWithoutItsContentWithNoBaseline(t *testing.T) {
	w := pulltest.NewWorld(t)
	record := transfer.FileRecord{FileID: pulltest.MakeFileID(1), Path: "Books/Guide.pdf", BaseHash: "h1", HeadRev: []byte{1}, Version: 1}
	w.SetRecords(record)
	w.Files.StatErr[record.Path] = host.ErrFileAbsent
	w.Absent.Listed = []host.AbsentFile{{Path: record.Path, Hash: record.BaseHash}}
	if err := w.Removals.Apply(t.Context(), w.MakeRemoval(9, record.FileID, 2), record, true); err != nil {
		t.Fatal(err)
	}

	if _, err := w.Removals.Settle(t.Context()); err != nil {
		t.Fatal(err)
	}

	if removals := w.Transfers.Removals; len(removals) != 1 || removals[0].Path != record.Path || removals[0].Baseline != nil {
		t.Errorf("removals = %+v, want %s without a baseline, as the vault has no content of it", removals, record.Path)
	}
}
