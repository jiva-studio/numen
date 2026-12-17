package push

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func getFailedPaths(failures []vaultlink.UploadFailure) []string {
	paths := make([]string, len(failures))
	for i, failure := range failures {
		paths[i] = failure.Path
	}
	return paths
}

func TestHoldBack_KeepsTheFailuresOfFilesStillChanged(t *testing.T) {
	f := newFixture(t)
	failedAt := f.clock.Time.Unix()
	kept := []vaultlink.UploadFailure{
		{Path: "Video.mp4", Hash: "video v1", FailedAt: failedAt},
		{Path: "Old.mp4", Hash: "old v1", FailedAt: failedAt},
	}
	changes := []transfer.Change{{Path: "Video.mp4", Hash: "video v1"}, {Path: "Copy.mp4", Hash: "video v1"}}

	sent := f.p.holdBack(kept, changes, f.clock.Time)

	if got := getFailedPaths(f.p.failures); !slices.Equal(got, []string{"Video.mp4"}) {
		t.Errorf("failures = %v, want [Video.mp4]: Old.mp4 changed no more", got)
	}
	if got := getPaths(sent); !slices.Equal(got, []string{"Copy.mp4"}) {
		t.Errorf("changes to send = %v, want [Copy.mp4]: the same bytes under another name are not held back", got)
	}
}

func TestRecordFailures_KeepsTheFailureOfAFileTheServerDidNotAnswer(t *testing.T) {
	f := newFixture(t)
	f.p.failures = []vaultlink.UploadFailure{{Path: "Video.mp4", Hash: "video v1"}, {Path: "Song.mp3", Hash: "song v1"}}
	changes := []transfer.Change{{Path: "Video.mp4", Hash: "video v2"}, {Path: "Song.mp3", Hash: "song v2"}, {Path: "Talk.mp4", Hash: "talk v1"}}
	outcomes := []ports.CommitOutcome{
		{Path: "Video.mp4", Status: transfer.PathTaken},
		{Path: "Talk.mp4", Status: transfer.StorageRejected, Failure: errors.New("the storage is full")},
		{Path: "Song.mp3", Status: transfer.Committed},
	}

	f.p.recordFailures(changes, outcomes, f.clock)

	want := []vaultlink.UploadFailure{
		{Path: "Video.mp4", Hash: "video v1"},
		{Path: "Talk.mp4", Hash: "talk v1", Reason: "the storage is full", FailedAt: f.clock.Time.Unix()},
	}
	if !slices.Equal(f.p.failures, want) {
		t.Errorf("failures = %+v, want %+v", f.p.failures, want)
	}
}

func TestRecordFailures_RecordsNoFailureForAFileOutsideTheBatch(t *testing.T) {
	f := newFixture(t)
	outcomes := []ports.CommitOutcome{{Path: "Elsewhere.mp4", Status: transfer.StorageRejected, Failure: errors.New("the storage is full")}}

	f.p.recordFailures([]transfer.Change{{Path: "Video.mp4", Hash: "video v1"}}, outcomes, f.clock)

	if len(f.p.failures) != 0 {
		t.Errorf("failures = %+v, want none", f.p.failures)
	}
}

func TestMarkStaleEpoch_KeepsTheStaleKeyOfAnEarlierBatch(t *testing.T) {
	f := newFixture(t)

	f.p.markStaleEpoch([]ports.CommitOutcome{{Status: transfer.StaleEpoch}})
	f.p.markStaleEpoch([]ports.CommitOutcome{{Status: transfer.Committed}})

	if !f.p.isStaleEpoch {
		t.Error("isStaleEpoch = false after a later batch, want true")
	}
}

func TestApply_MarksThePassAccepted(t *testing.T) {
	f := newFixture(t)

	f.p.apply(nil, []ports.CommitOutcome{{Status: transfer.Committed, Record: transfer.FileRecord{FileID: []byte{1}, Path: "Plan.md"}}})

	if !f.p.isAccepted {
		t.Error("isAccepted = false, want true")
	}
}

func TestHasMismatch_ReportsParentMismatchAndPathTaken(t *testing.T) {
	if !hasMismatch([]ports.CommitOutcome{{Status: transfer.ParentMismatch}}) {
		t.Error("hasMismatch(ParentMismatch) = false, want true")
	}
	if !hasMismatch([]ports.CommitOutcome{{Status: transfer.PathTaken}}) {
		t.Error("hasMismatch(PathTaken) = false, want true")
	}
	if hasMismatch([]ports.CommitOutcome{{Status: transfer.Committed}}) {
		t.Error("hasMismatch(Committed) = true, want false")
	}
}
