package syncvault

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

type fakeUnrestored struct {
	files   []restore.UnrestoredFile
	readErr error
	writes  int
}

func (u *fakeUnrestored) ReadUnrestoredFiles(context.Context, domain.VaultID) ([]restore.UnrestoredFile, error) {
	return slices.Clone(u.files), u.readErr
}

func (u *fakeUnrestored) WriteUnrestoredFiles(_ context.Context, _ domain.VaultID, files []restore.UnrestoredFile) error {
	u.writes++
	u.files = slices.Clone(files)
	return nil
}

func (f *passFixture) addLost(path string, fileID, headRev []byte, at time.Time) {
	f.lost.files = append(f.lost.files, restore.UnrestoredFile{FileID: fileID, Path: path, HeadRev: headRev, RecordedAt: at.Unix()})
	f.state.records = append(f.state.records, transfer.FileRecord{FileID: fileID, Path: path, BaseHash: "hash", HeadRev: headRev, Version: 1})
}

func (f *passFixture) getLostWarning() (health.Item, bool) {
	item, isThere := f.health.reported[getKey(restore.UnrestoredKey, f.p.id)]
	return item, isThere
}

func TestReportUnrestoredFiles_WarnsOfTheFilesRecordedAnHourAgoOrEarlier(t *testing.T) {
	t.Parallel()
	f := newPassFixture(t)
	now := f.clock.now
	f.addLost("Books/Receipt.pdf", []byte("receipt"), []byte("rev-1"), now.Add(-time.Hour))
	f.addLost("Books/Guide.pdf", []byte("guide"), []byte("rev-2"), now.Add(-2*time.Hour))
	f.addLost("Books/Manual.pdf", []byte("manual"), []byte("rev-3"), now.Add(-time.Hour+time.Second))

	if err := f.p.reportUnrestoredFiles(t.Context()); err != nil {
		t.Fatal(err)
	}

	want := health.Item{
		Key: getKey(restore.UnrestoredKey, f.p.id), Severity: health.Warning,
		Text:   "2 files could not be restored: they were not downloaded on this device and the sync server lost them",
		Detail: "Books/Guide.pdf, Books/Receipt.pdf", Action: nil,
	}
	if got, _ := f.getLostWarning(); got != want {
		t.Errorf("warning = %+v, want %+v", got, want)
	}
	if f.lost.writes != 0 {
		t.Errorf("writes of the unrestored files = %d, want none", f.lost.writes)
	}
}

func TestReportUnrestoredFiles_ClearsTheWarningWhileNoFileWaitedAnHour(t *testing.T) {
	t.Parallel()
	f := newPassFixture(t)
	f.addLost("Books/Guide.pdf", []byte("guide"), []byte("rev-1"), f.clock.now.Add(-time.Hour+time.Second))

	if err := f.p.reportUnrestoredFiles(t.Context()); err != nil {
		t.Fatal(err)
	}

	if item, isThere := f.getLostWarning(); isThere {
		t.Errorf("warning = %+v, want none", item)
	}
	if !slices.Contains(f.health.cleared, getKey(restore.UnrestoredKey, f.p.id)) {
		t.Errorf("cleared = %v, want the warning of the lost files cleared", f.health.cleared)
	}
}

func TestReportUnrestoredFiles_DropsTheFilesWhoseRecordHasANewHeadOrNoRecord(t *testing.T) {
	t.Parallel()
	f := newPassFixture(t)
	long := f.clock.now.Add(-2 * time.Hour)
	f.addLost("Books/Guide.pdf", []byte("guide"), []byte("rev-1"), long)
	f.addLost("Books/Receipt.pdf", []byte("receipt"), []byte("rev-2"), long)
	f.addLost("Books/Manual.pdf", []byte("manual"), []byte("rev-3"), long)
	f.state.records[0].HeadRev = []byte("rev-9")
	f.state.records = f.state.records[:2]

	if err := f.p.reportUnrestoredFiles(t.Context()); err != nil {
		t.Fatal(err)
	}

	if len(f.lost.files) != 1 || f.lost.files[0].Path != "Books/Receipt.pdf" {
		t.Errorf("unrestored files = %+v, want only Books/Receipt.pdf", f.lost.files)
	}
	if got, _ := f.getLostWarning(); got.Text != "1 file could not be restored: it was not downloaded on this device and the sync server lost it" || got.Detail != "Books/Receipt.pdf" {
		t.Errorf("warning = %+v, want one file named Books/Receipt.pdf", got)
	}
}

func TestReportUnrestoredFiles_ClearsTheWarningWhenNoFileIsRecorded(t *testing.T) {
	t.Parallel()
	f := newPassFixture(t)
	f.state.readRecsErr = errors.New("records read with no file recorded")

	if err := f.p.reportUnrestoredFiles(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(f.health.cleared, getKey(restore.UnrestoredKey, f.p.id)) {
		t.Errorf("cleared = %v, want the warning of the lost files cleared", f.health.cleared)
	}
}

func TestReportUnrestoredFiles_ReturnsTheErrorsOfTheStoreAndTheRecords(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("store unreadable")
	f := newPassFixture(t)
	f.lost.readErr = wantErr
	if err := f.p.reportUnrestoredFiles(t.Context()); !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v", err, wantErr)
	}

	g := newPassFixture(t)
	g.addLost("Books/Guide.pdf", []byte("guide"), []byte("rev-1"), g.clock.now)
	g.state.readRecsErr = wantErr
	if err := g.p.reportUnrestoredFiles(t.Context()); !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v", err, wantErr)
	}
}
