package removal_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

// removedNote is a world that holds a synced note another computer removed: the world, the record of the note and the
// signed removal.
type removedNote struct {
	world   *pulltest.World
	record  transfer.FileRecord
	removal *note.StoredRevision
}

func makeRemovedNote(t *testing.T, localText string) removedNote {
	t.Helper()
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 4, pulltest.MakeFileID(1), 1, "Plan.md", []byte("plan"))
	record := pulltest.MakeRecord(rev, meta, "Plan.md", 1)
	w.SetRecords(record)
	w.Files.Stats["Plan.md"] = domain.FileStat{Path: "Plan.md", Size: int64(len(localText)), Hash: note.Hash([]byte(localText))}
	return removedNote{world: w, record: record, removal: w.MakeRemoval(9, record.FileID, 2)}
}

func (n removedNote) settle(t *testing.T) bool {
	t.Helper()
	if err := n.world.Removals.Apply(t.Context(), n.removal, n.record, true); err != nil {
		t.Fatalf("Apply() = %v", err)
	}
	isSettled, err := n.world.Removals.Settle(t.Context())
	if err != nil {
		t.Fatalf("Settle() = %v", err)
	}
	return isSettled
}

func (n removedNote) wantKept(t *testing.T, baseHash string) {
	t.Helper()
	got, isKnown := n.world.Records.Get(n.record.FileID)
	if !isKnown || !bytes.Equal(got.HeadRev, n.removal.ID) || got.Version != 2 || got.BaseHash != baseHash {
		t.Errorf("record = %+v (known=%v), want version 2 over the removal with the base %q, so the next push sends the note again", got, isKnown, baseHash)
	}
	if n.world.Link.GetFloor(n.record.FileID) != 0 {
		t.Error("the note that stays is retired")
	}
	if _, isWaiting := n.world.Removals.GetFloor(); isWaiting {
		t.Error("the removal of the note that stays still waits")
	}
}

func TestApply_KeepsANoteEditedHereAndRemovedThere(t *testing.T) {
	n := makeRemovedNote(t, "plan with my edit")

	n.settle(t)

	if removals := n.world.Transfers.Removals; len(removals) != 0 {
		t.Errorf("removals = %+v, want the edited note not removed", removals)
	}
	n.wantKept(t, n.record.BaseHash)
}

func TestSettle_KeepsANoteEditedAfterItsRemovalWasRead(t *testing.T) {
	n := makeRemovedNote(t, "plan")
	stat := n.world.Files.Stats["Plan.md"]
	n.world.Transfers.RemoveErr = host.ErrStale

	n.settle(t)

	if removals := n.world.Transfers.Removals; len(removals) != 1 || removals[0].Baseline == nil || *removals[0].Baseline != stat {
		t.Errorf("removals = %+v, want one over the stat the pull read, which the host refuses after an edit", removals)
	}
	n.wantKept(t, n.record.BaseHash)
}

func TestSettle_KeepsTheNotesThePersonAnsweredToKeep(t *testing.T) {
	n := makeRemovedNote(t, "plan")
	n.world.Guard.Verdict = transfer.Keep

	if isSettled := n.settle(t); !isSettled {
		t.Error("the answer settled no removal")
	}

	if removals := n.world.Transfers.Removals; len(removals) != 0 {
		t.Errorf("removals = %+v, want none after the answer to keep", removals)
	}
	n.wantKept(t, "")
}

func TestApply_KeepsTheFolderAtThePathOfANoteRemovedThere(t *testing.T) {
	n := makeRemovedNote(t, "plan")
	n.world.Files.StatErr["Plan.md"] = host.ErrIsFolder

	n.settle(t)

	if removals := n.world.Transfers.Removals; len(removals) != 0 {
		t.Errorf("removals = %+v, want the folder not removed", removals)
	}
	if record, isKnown := n.world.Records.Get(n.record.FileID); isKnown {
		t.Errorf("record = %+v, want none for the removed note", record)
	}
	if floor := n.world.Link.GetFloor(n.record.FileID); floor != 2 {
		t.Errorf("retired version = %d, want 2 of the removal", floor)
	}
}
