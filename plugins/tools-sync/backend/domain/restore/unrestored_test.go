package restore_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
)

func TestGetOverdueFiles_ReturnsTheFilesThatWaitedAnHour(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	files := []restore.UnrestoredFile{
		{FileID: id(1), Path: "Books/Guide.pdf", HeadRev: id(2), RecordedAt: now.Add(-time.Hour).Unix()},
		{FileID: id(3), Path: "Books/Receipt.pdf", HeadRev: id(4), RecordedAt: now.Add(-time.Hour + time.Second).Unix()},
	}

	got := restore.GetOverdueFiles(files, now)

	if len(got) != 1 || got[0].Path != "Books/Guide.pdf" {
		t.Errorf("overdue = %+v, want only Books/Guide.pdf", got)
	}
}

func TestGetUnrestoredText_CountsTheFiles(t *testing.T) {
	t.Parallel()
	if got, want := restore.GetUnrestoredText(1), "1 file could not be restored: it was not downloaded on this device and the sync server lost it"; got != want {
		t.Errorf("text of one file = %q, want %q", got, want)
	}
	if got, want := restore.GetUnrestoredText(3), "3 files could not be restored: they were not downloaded on this device and the sync server lost them"; got != want {
		t.Errorf("text of three files = %q, want %q", got, want)
	}
}

func TestGetUnrestoredDetail_NamesThePathsInOrderWithinTheLimit(t *testing.T) {
	t.Parallel()
	files := []restore.UnrestoredFile{{Path: "Книги/Б.pdf"}, {Path: "Книги/А.pdf"}}

	if got, want := restore.GetUnrestoredDetail(files, 100), "Книги/А.pdf, Книги/Б.pdf"; got != want {
		t.Errorf("detail = %q, want %q", got, want)
	}
	if got, want := restore.GetUnrestoredDetail(files, 4), "Кн"; got != want {
		t.Errorf("detail cut to 4 bytes = %q, want %q", got, want)
	}
	if got, want := restore.GetUnrestoredDetail(files, 3), "К"; got != want {
		t.Errorf("detail cut to 3 bytes = %q, want %q without a broken letter", got, want)
	}
}

func TestFindWaitingFile_ReturnsTheFileWhoseRecordHoldsTheHeadOfTheRecovery(t *testing.T) {
	t.Parallel()
	files := []restore.UnrestoredFile{
		{FileID: id(1), Path: "Books/Guide.pdf", HeadRev: id(2), RecordedAt: 1, ServerRev: id(5), ServerVersion: 4},
		{FileID: id(3), Path: "Books/Receipt.pdf", HeadRev: id(4), RecordedAt: 1, ServerRev: nil, ServerVersion: 0},
	}

	got, isFound := restore.FindWaitingFile(files, id(1), id(2))
	if !isFound || got.Path != "Books/Guide.pdf" || got.ServerVersion != 4 {
		t.Errorf("waiting file = %+v (found: %v), want Books/Guide.pdf", got, isFound)
	}
	if got, isFound := restore.FindWaitingFile(files, id(1), id(6)); isFound {
		t.Errorf("waiting file = %+v, want none for a record whose head moved", got)
	}
	if got, isFound := restore.FindWaitingFile(files, id(7), id(2)); isFound {
		t.Errorf("waiting file = %+v, want none for another file", got)
	}
}
