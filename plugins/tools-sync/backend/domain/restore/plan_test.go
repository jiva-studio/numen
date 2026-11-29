package restore_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
)

func TestPlanRecovery_AdoptsAHeadWhoseContentIsTheLocalNoteInsteadOfSendingItAgain(t *testing.T) {
	t.Parallel()
	bread := note.Hash([]byte("bread"))
	records := []restore.SyncedFile{record(1, "a.md", bread, 8)}
	same := head(1, "a.md", 9)
	same.Hash = bread

	got := restore.PlanRecovery(records, heads(same), map[string]string{"a.md": bread})

	action := wantAction(t, got, restore.Adopt, 1)
	if !bytes.Equal(action.ParentRev, bytes.Repeat([]byte{9}, 32)) {
		t.Errorf("head to adopt = %x, want the head the server holds", action.ParentRev)
	}
}

func TestPlanRecovery_PullsAHeadAnotherComputerCommittedOnTopOfTheRecordedOne(t *testing.T) {
	t.Parallel()
	milk := note.Hash([]byte("milk"))
	records := []restore.SyncedFile{record(1, "a.md", milk, 7)}
	newer := head(1, "a.md", 9)
	newer.ParentRev = bytes.Repeat([]byte{7}, 32)
	newer.Hash = note.Hash([]byte("tea"))

	got := restore.PlanRecovery(records, heads(newer), map[string]string{"a.md": milk})

	wantAction(t, got, restore.Keep, 1)
}

func TestPlanRecovery_SendsAHeadOnTopOfTheRecordedOneWhenItsBodyIsMissing(t *testing.T) {
	t.Parallel()
	milk := note.Hash([]byte("milk"))
	records := []restore.SyncedFile{record(1, "a.md", milk, 7)}
	lost := head(1, "a.md", 9)
	lost.ParentRev, lost.IsBlobMissing = bytes.Repeat([]byte{7}, 32), true

	got := restore.PlanRecovery(records, heads(lost), map[string]string{"a.md": milk})

	wantAction(t, got, restore.Send, 1)
}

func TestPlanRecovery_SkipsHeadWithHigherVersionEvenWhenLocalNoteWasEdited(t *testing.T) {
	t.Parallel()
	milk := note.Hash([]byte("milk"))
	records := []restore.SyncedFile{record(1, "a.md", milk, 7)}
	records[0].Version = 3
	newer := head(1, "a.md", 9)
	newer.Version = 5
	newer.Hash = note.Hash([]byte("tea"))

	got := restore.PlanRecovery(records, heads(newer), map[string]string{"a.md": note.Hash([]byte("milk with eggs"))})

	action := wantAction(t, got, restore.Keep, 1)
	if action.ParentVersion != 0 {
		t.Errorf("parent version = %d, want 0 when skipping a newer head", action.ParentVersion)
	}
}

func TestPlanRecovery_SkipsHeadWithHigherVersionWhenNoteIsRemovedLocally(t *testing.T) {
	t.Parallel()
	records := []restore.SyncedFile{record(1, "a.md", note.Hash([]byte("milk")), 7)}
	records[0].Version = 3
	newer := head(1, "a.md", 9)
	newer.Version = 4

	got := restore.PlanRecovery(records, heads(newer), map[string]string{})

	wantAction(t, got, restore.Keep, 1)
}

func TestPlanRecovery_SendsTheLocalNoteOverAnOlderHeadFromTheVersionOfTheHead(t *testing.T) {
	t.Parallel()
	milk := note.Hash([]byte("milk"))
	records := []restore.SyncedFile{record(1, "a.md", milk, 7)}
	records[0].Version = 6
	older := head(1, "a.md", 5)
	older.Version = 4

	got := restore.PlanRecovery(records, heads(older), map[string]string{"a.md": milk})

	action := wantAction(t, got, restore.Send, 1)
	if action.ParentVersion != 4 {
		t.Errorf("parent version = %d, want 4 of the head the server holds, as the server takes only the head plus one", action.ParentVersion)
	}
}

func TestPlanRecovery_TombstonesAFileFromTheVersionOfTheHead(t *testing.T) {
	t.Parallel()
	records := []restore.SyncedFile{record(1, "a.md", note.Hash([]byte("milk")), 8)}
	records[0].Version = 6
	older := head(1, "a.md", 7)
	older.Version = 4

	got := restore.PlanRecovery(records, heads(older), map[string]string{})

	if action := wantAction(t, got, restore.Tombstone, 1); action.ParentVersion != 4 {
		t.Errorf("parent version = %d, want 4 of the head the server holds", action.ParentVersion)
	}
}

func TestPlanRecovery_RecreatesAFileFromNoVersionWhenTheServerHasNoHead(t *testing.T) {
	t.Parallel()
	milk := note.Hash([]byte("milk"))
	records := []restore.SyncedFile{record(1, "a.md", milk, 7)}
	records[0].Version = 6

	got := restore.PlanRecovery(records, heads(), map[string]string{"a.md": milk})

	if action := wantAction(t, got, restore.Recreate, 1); action.ParentVersion != 0 {
		t.Errorf("parent version = %d, want 0: the server takes version 1 for a file it holds no head of", action.ParentVersion)
	}
}

func TestPlanRecovery_AdoptsTheVersionOfTheHead(t *testing.T) {
	t.Parallel()
	bread := note.Hash([]byte("bread"))
	records := []restore.SyncedFile{record(1, "a.md", bread, 8)}
	records[0].Version = 9
	same := head(1, "a.md", 9)
	same.Hash, same.Version = bread, 4

	got := restore.PlanRecovery(records, heads(same), map[string]string{"a.md": bread})

	if action := wantAction(t, got, restore.Adopt, 1); action.ParentVersion != 4 {
		t.Errorf("version to adopt = %d, want 4 of the head the server holds", action.ParentVersion)
	}
}

func TestPlanRecovery_RecreatesWhenRecordHasEmptyHeadRevAndServerHasNoHead(t *testing.T) {
	t.Parallel()
	milk := note.Hash([]byte("milk"))
	records := []restore.SyncedFile{{FileID: id(1), Path: "a.md", BaseHash: milk}}

	got := restore.PlanRecovery(records, heads(), map[string]string{"a.md": milk})

	wantAction(t, got, restore.Recreate, 1)
}

func TestPlanRecovery_SendsRatherThanAdoptsWhenHeadBlobIsMissing(t *testing.T) {
	t.Parallel()
	bread := note.Hash([]byte("bread"))
	records := []restore.SyncedFile{record(1, "a.md", bread, 8)}
	lost := head(1, "a.md", 9)
	lost.Hash, lost.IsBlobMissing = bread, true

	got := restore.PlanRecovery(records, heads(lost), map[string]string{"a.md": bread})

	wantAction(t, got, restore.Send, 1)
}

func TestPlanRecovery_KeepsWhenHeadParentMatchesRecordedRevEvenWithSameContent(t *testing.T) {
	t.Parallel()
	bread := note.Hash([]byte("bread"))
	records := []restore.SyncedFile{{FileID: id(1), Path: "a.md", BaseHash: bread, HeadRev: []byte{7}}}
	newer := head(1, "a.md", 9)
	newer.ParentRev, newer.Hash = []byte{7}, bread

	got := restore.PlanRecovery(records, heads(newer), map[string]string{"a.md": bread})

	wantAction(t, got, restore.Keep, 1)
}

func TestPlanRecovery_SendsWhenHeadParentDiffersFromRecordedRev(t *testing.T) {
	t.Parallel()
	milk := note.Hash([]byte("milk"))
	records := []restore.SyncedFile{record(1, "a.md", milk, 8)}
	records[0].Version = 4
	other := head(1, "a.md", 7)
	other.ParentRev = bytes.Repeat([]byte{6}, 32)
	other.Version = 4

	got := restore.PlanRecovery(records, heads(other), map[string]string{"a.md": milk})

	wantAction(t, got, restore.Send, 1)
}

func TestPlanRecovery_SendsWhenBothParentRevAndRecordedHeadRevAreEmpty(t *testing.T) {
	t.Parallel()
	milk := note.Hash([]byte("milk"))
	records := []restore.SyncedFile{{FileID: id(1), Path: "a.md", BaseHash: milk, Version: 4}}
	other := head(1, "a.md", 7)
	other.Version = 4

	got := restore.PlanRecovery(records, heads(other), map[string]string{"a.md": milk})

	wantAction(t, got, restore.Send, 1)
}

func TestPlanRecovery_TombstonesWhenRemovedLocallyAndServerHoldsRecordedRev(t *testing.T) {
	t.Parallel()
	records := []restore.SyncedFile{record(1, "a.md", note.Hash([]byte("milk")), 7)}

	got := restore.PlanRecovery(records, heads(head(1, "a.md", 7)), map[string]string{})

	wantAction(t, got, restore.Tombstone, 1)
}

func TestPlanRecovery_KeepsWithZeroParentVersionWhenDeletedAtRecordedRev(t *testing.T) {
	t.Parallel()
	records := []restore.SyncedFile{record(1, "a.md", note.Hash([]byte("milk")), 7)}
	records[0].Version = 4
	gone := head(1, "a.md", 7)
	gone.IsDeleted, gone.Version = true, 4

	got := restore.PlanRecovery(records, heads(gone), map[string]string{})

	action := wantAction(t, got, restore.Keep, 1)
	if action.ParentVersion != 0 {
		t.Errorf("parent version = %d, want 0", action.ParentVersion)
	}
}

func TestPlanRecovery_SendsRatherThanAdoptsDeletedHeadWithMatchingHash(t *testing.T) {
	t.Parallel()
	bread := note.Hash([]byte("bread"))
	records := []restore.SyncedFile{record(1, "a.md", bread, 8)}
	gone := head(1, "a.md", 7)
	gone.IsDeleted, gone.Hash = true, bread

	got := restore.PlanRecovery(records, heads(gone), map[string]string{"a.md": bread})

	wantAction(t, got, restore.Send, 1)
}

func TestPlanRecovery_SendsRatherThanAdoptsWhenBothHashesAreEmpty(t *testing.T) {
	t.Parallel()
	records := []restore.SyncedFile{record(1, "a.md", "", 8)}
	other := head(1, "a.md", 7)

	got := restore.PlanRecovery(records, heads(other), map[string]string{"a.md": ""})

	wantAction(t, got, restore.Send, 1)
}
