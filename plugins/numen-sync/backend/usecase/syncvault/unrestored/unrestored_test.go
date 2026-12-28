package unrestored

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

const vaultID = domain.VaultID("vault-1")

type fixture struct {
	use    *ReportUnrestoredFiles
	lost   *syncvaulttest.UnrestoredStore
	state  *syncvaulttest.State
	health *syncvaulttest.Health
	clock  *syncvaulttest.Clock
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		lost: &syncvaulttest.UnrestoredStore{}, state: &syncvaulttest.State{}, health: syncvaulttest.NewHealth(),
		clock: &syncvaulttest.Clock{Time: time.Date(2026, time.January, 15, 10, 30, 0, 0, time.UTC)},
	}
	f.use = NewReportUnrestoredFiles(Deps{Unrestored: f.lost, Records: f.state, Health: f.health, Clock: f.clock})
	return f
}

func (f *fixture) addLost(path string, fileID, headRev []byte, at time.Time) {
	f.lost.Files = append(f.lost.Files, restore.UnrestoredFile{FileID: fileID, Path: path, HeadRev: headRev, RecordedAt: at.Unix()})
	f.state.Records = append(f.state.Records, transfer.FileRecord{FileID: fileID, Path: path, BaseHash: "hash", HeadRev: headRev, Version: 1})
}

func getLostKey() string { return healthkey.Create(restore.UnrestoredKey, string(vaultID)) }

func (f *fixture) getLostWarning() (health.Item, bool) {
	item, isThere := f.health.Reported[getLostKey()]
	return item, isThere
}
func TestReportUnrestoredFiles_WarnsOfTheFilesRecordedAnHourAgoOrEarlier(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	now := f.clock.Time
	f.addLost("Books/Receipt.pdf", []byte("receipt"), []byte("rev-1"), now.Add(-time.Hour))
	f.addLost("Books/Guide.pdf", []byte("guide"), []byte("rev-2"), now.Add(-2*time.Hour))
	f.addLost("Books/Manual.pdf", []byte("manual"), []byte("rev-3"), now.Add(-time.Hour+time.Second))

	if err := f.use.Execute(t.Context(), vaultID); err != nil {
		t.Fatal(err)
	}

	want := health.Item{
		Key: getLostKey(), Severity: health.Warning,
		Text:   "2 files could not be restored: they were not downloaded on this device and the sync server lost them",
		Detail: "Books/Guide.pdf, Books/Receipt.pdf", Action: nil,
	}
	if got, _ := f.getLostWarning(); !reflect.DeepEqual(got, want) {
		t.Errorf("warning = %+v, want %+v", got, want)
	}
	if f.lost.Writes != 0 {
		t.Errorf("writes of the unrestored files = %d, want none", f.lost.Writes)
	}
}

func TestReportUnrestoredFiles_ClearsTheWarningWhileNoFileWaitedAnHour(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.addLost("Books/Guide.pdf", []byte("guide"), []byte("rev-1"), f.clock.Time.Add(-time.Hour+time.Second))

	if err := f.use.Execute(t.Context(), vaultID); err != nil {
		t.Fatal(err)
	}

	if item, isThere := f.getLostWarning(); isThere {
		t.Errorf("warning = %+v, want none", item)
	}
	if !slices.Contains(f.health.Cleared, getLostKey()) {
		t.Errorf("cleared = %v, want the warning of the lost files cleared", f.health.Cleared)
	}
}

func TestReportUnrestoredFiles_DropsTheFilesWhoseRecordHasANewHeadOrNoRecord(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	long := f.clock.Time.Add(-2 * time.Hour)
	f.addLost("Books/Guide.pdf", []byte("guide"), []byte("rev-1"), long)
	f.addLost("Books/Receipt.pdf", []byte("receipt"), []byte("rev-2"), long)
	f.addLost("Books/Manual.pdf", []byte("manual"), []byte("rev-3"), long)
	f.state.Records[0].HeadRev = []byte("rev-9")
	f.state.Records = f.state.Records[:2]

	if err := f.use.Execute(t.Context(), vaultID); err != nil {
		t.Fatal(err)
	}

	if len(f.lost.Files) != 1 || f.lost.Files[0].Path != "Books/Receipt.pdf" {
		t.Errorf("unrestored files = %+v, want only Books/Receipt.pdf", f.lost.Files)
	}
	if got, _ := f.getLostWarning(); got.Text != "1 file could not be restored: it was not downloaded on this device and the sync server lost it" || got.Detail != "Books/Receipt.pdf" {
		t.Errorf("warning = %+v, want one file named Books/Receipt.pdf", got)
	}
}

func TestReportUnrestoredFiles_ClearsTheWarningWhenNoFileIsRecorded(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.state.ReadRecsErr = errors.New("records read with no file recorded")

	if err := f.use.Execute(t.Context(), vaultID); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(f.health.Cleared, getLostKey()) {
		t.Errorf("cleared = %v, want the warning of the lost files cleared", f.health.Cleared)
	}
}

func TestReportUnrestoredFiles_ReturnsTheErrorsOfTheStoreAndTheRecords(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("store unreadable")
	f := newFixture(t)
	f.lost.ReadErr = wantErr
	if err := f.use.Execute(t.Context(), vaultID); !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v", err, wantErr)
	}

	g := newFixture(t)
	g.addLost("Books/Guide.pdf", []byte("guide"), []byte("rev-1"), g.clock.Time)
	g.state.ReadRecsErr = wantErr
	if err := g.use.Execute(t.Context(), vaultID); !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v", err, wantErr)
	}
}
