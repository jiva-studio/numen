package localchanges

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type detectFakeFiles struct {
	stats     map[string]domain.FileStat
	statErr   map[string]error
	statCalls []string
}

func newDetectFakeFiles() *detectFakeFiles {
	return &detectFakeFiles{
		stats:   map[string]domain.FileStat{},
		statErr: map[string]error{},
	}
}

func (f *detectFakeFiles) StatFile(_ context.Context, filePath string) (domain.FileStat, error) {
	f.statCalls = append(f.statCalls, filePath)
	if err, isSet := f.statErr[filePath]; isSet {
		return domain.FileStat{}, err
	}
	if stat, isFound := f.stats[filePath]; isFound {
		return stat, nil
	}
	return domain.FileStat{}, host.ErrNotExist
}

func (f *detectFakeFiles) Read(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, host.ErrNotExist
}

func (f *detectFakeFiles) Write(_ context.Context, _ string, _ []byte, _ domain.FileStat) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}

func (f *detectFakeFiles) Create(_ context.Context, _ string, _ []byte) error { return nil }

func (f *detectFakeFiles) ListFileChanges(_ context.Context, _ host.FileChangeQuery) (host.FileChangePage, error) {
	return host.FileChangePage{}, nil
}

type detectFakeAbsent struct {
	files     []host.AbsentFile
	listErr   error
	listCalls int
}

func (f *detectFakeAbsent) PutAbsentFiles(_ context.Context, _ []host.AbsentFile) error { return nil }

func (f *detectFakeAbsent) ListAbsentFiles(_ context.Context) ([]host.AbsentFile, error) {
	f.listCalls++
	if f.listErr != nil {
		return nil, f.listErr
	}
	return slices.Clone(f.files), nil
}

func (f *detectFakeAbsent) FillFile(_ context.Context, _, _ string) error  { return nil }
func (f *detectFakeAbsent) EvictFile(_ context.Context, _, _ string) error { return nil }

func (f *detectFakeAbsent) CompleteAbsentFiles(context.Context, time.Time) error { return nil }

type detectFakeHost struct {
	files  *detectFakeFiles
	absent *detectFakeAbsent
}

func (f *detectFakeHost) GetVaults(_ context.Context) ([]domain.Vault, error) { return nil, nil }
func (f *detectFakeHost) GetFiles(_ domain.VaultID) ports.Files               { return f.files }
func (f *detectFakeHost) GetAbsent(_ domain.VaultID) ports.Absent             { return f.absent }
func (f *detectFakeHost) GetTransfers(_ domain.VaultID) ports.Transfers       { return nil }
func (f *detectFakeHost) Store(_ domain.VaultID) ports.Store                  { return nil }

type detectFakeState struct {
	sightings         map[string]note.FileSnapshot
	absences          map[string]int64
	readAbsencesErr   error
	writeAbsencesErr  error
	writeAbsencesHits int
}

func newDetectFakeState() *detectFakeState {
	return &detectFakeState{
		sightings: map[string]note.FileSnapshot{},
		absences:  map[string]int64{},
	}
}

func (f *detectFakeState) ReadAbsences(_ context.Context, _ domain.VaultID) (map[string]int64, error) {
	if f.readAbsencesErr != nil {
		return nil, f.readAbsencesErr
	}
	return maps.Clone(f.absences), nil
}

func (f *detectFakeState) WriteAbsences(_ context.Context, _ domain.VaultID, absent map[string]int64) error {
	f.writeAbsencesHits++
	if f.writeAbsencesErr != nil {
		return f.writeAbsencesErr
	}
	f.absences = maps.Clone(absent)
	return nil
}

type detectFakeClock struct {
	now time.Time
}

func (f *detectFakeClock) Now() time.Time                                { return f.now }
func (f *detectFakeClock) Wait(_ context.Context, _ time.Duration) error { return nil }

type detectFixture struct {
	files  *detectFakeFiles
	absent *detectFakeAbsent
	state  *detectFakeState
	clock  *detectFakeClock
	delay  time.Duration
	uc     *DetectMoves
}

func newDetectFixture() *detectFixture {
	now := time.Date(2026, time.March, 15, 10, 0, 0, 0, time.UTC)
	df := &detectFixture{
		files:  newDetectFakeFiles(),
		absent: &detectFakeAbsent{},
		state:  newDetectFakeState(),
		clock:  &detectFakeClock{now: now},
		delay:  30 * time.Second,
	}
	df.uc = NewDetectMoves(DetectDeps{
		Host:  &detectFakeHost{files: df.files, absent: df.absent},
		State: df.state,
		Clock: df.clock,
		Delay: func() time.Duration { return df.delay },
	})
	return df
}

func makeDetectRecord(id byte, filePath, content string) transfer.FileRecord {
	return transfer.FileRecord{
		FileID:   bytes.Repeat([]byte{id}, 16),
		Path:     filePath,
		BaseHash: note.Hash([]byte(content)),
		Size:     int64(len(content)),
		Kind:     note.GetKind(filePath),
	}
}

func makeSettledSnapshot(now time.Time, content string) note.FileSnapshot {
	return note.FileSnapshot{
		Hash:       note.Hash([]byte(content)),
		Size:       int64(len(content)),
		ModifiedAt: now.Add(-settleTime).UnixNano(),
	}
}

func TestDetectMovesExecuteErrors(t *testing.T) {
	t.Run("returns ReadAbsences error", func(t *testing.T) {
		df := newDetectFixture()
		wantErr := errors.New("read absences failed")
		df.state.readAbsencesErr = wantErr

		_, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1"}, df.state.sightings)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns ListAbsentFiles error when a record is missing from sightings", func(t *testing.T) {
		df := newDetectFixture()
		wantErr := errors.New("list absent failed")
		df.absent.listErr = wantErr
		rec := makeDetectRecord(1, "docs/a.md", "alpha")

		_, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{rec}}, df.state.sightings)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns StatFile error during keepGone", func(t *testing.T) {
		df := newDetectFixture()
		rec := makeDetectRecord(1, "docs/old.md", "alpha")
		df.state.sightings["docs/new.md"] = makeSettledSnapshot(df.clock.now, "alpha")
		wantErr := errors.New("stat failed")
		df.files.statErr["docs/old.md"] = wantErr

		_, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{rec}}, df.state.sightings)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns StatFile error during findRemovals", func(t *testing.T) {
		df := newDetectFixture()
		rec := makeDetectRecord(1, "docs/gone.md", "alpha")
		df.state.absences["docs/gone.md"] = df.clock.now.Add(-df.delay).UnixNano()
		wantErr := errors.New("stat io error")
		df.files.statErr["docs/gone.md"] = wantErr

		_, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{rec}}, df.state.sightings)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("returns WriteAbsences error when absence map changes", func(t *testing.T) {
		df := newDetectFixture()
		rec := makeDetectRecord(1, "docs/gone.md", "alpha")
		wantErr := errors.New("write absences failed")
		df.state.writeAbsencesErr = wantErr

		_, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{rec}}, df.state.sightings)
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})
}

func TestDetectMovesNoMissingSkipsAbsentListingAndAbsenceWrite(t *testing.T) {
	df := newDetectFixture()
	rec := makeDetectRecord(1, "notes/a.md", "alpha")
	df.state.sightings["notes/a.md"] = makeSettledSnapshot(df.clock.now, "alpha")

	scan, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{rec}}, df.state.sightings)
	if err != nil {
		t.Fatalf("Execute() err = %v, want nil", err)
	}
	if len(scan.Moves) != 0 || len(scan.Removals) != 0 {
		t.Errorf("scan = %+v, want empty moves and removals", scan)
	}
	if df.absent.listCalls != 0 {
		t.Errorf("ListAbsentFiles calls = %d, want 0 when no records are gone", df.absent.listCalls)
	}
	if df.state.writeAbsencesHits != 0 {
		t.Errorf("WriteAbsences calls = %d, want 0 when absences unchanged", df.state.writeAbsencesHits)
	}
}

func TestDetectMovesSplitFiltersNonSyncableAndUnsettled(t *testing.T) {
	df := newDetectFixture()
	now := df.clock.now
	rec := makeDetectRecord(1, "notes/present.md", "same")
	df.state.sightings = map[string]note.FileSnapshot{
		"notes/present.md": makeSettledSnapshot(now, "same"),
		".git/config":      makeSettledSnapshot(now, "git"),
		"notes/draft.part": makeSettledSnapshot(now, "part"),
		"notes/.DS_Store":  makeSettledSnapshot(now, "ds"),
		"notes/~$doc.docx": makeSettledSnapshot(now, "tmp"),
		"notes/young.md": {
			Hash:       note.Hash([]byte("young")),
			Size:       5,
			ModifiedAt: now.Add(-(settleTime - time.Second)).UnixNano(),
		},
		"notes/future-unseen.md": {
			Hash:       note.Hash([]byte("fut1")),
			Size:       4,
			ModifiedAt: now.Add(time.Hour).UnixNano(),
			SeenAt:     0,
		},
		"notes/future-young.md": {
			Hash:       note.Hash([]byte("fut2")),
			Size:       4,
			ModifiedAt: now.Add(time.Hour).UnixNano(),
			SeenAt:     now.Add(-(settleTime - time.Second)).UnixNano(),
		},
		"notes/future-settled.md": {
			Hash:       note.Hash([]byte("fut3")),
			Size:       4,
			ModifiedAt: now.Add(time.Hour).UnixNano(),
			SeenAt:     now.Add(-settleTime).UnixNano(),
		},
		"notes/settled.md": makeSettledSnapshot(now, "settled"),
	}

	gone, fresh := df.uc.split(df.state.sightings, []transfer.FileRecord{rec})
	if len(gone) != 0 {
		t.Errorf("gone = %+v, want empty", gone)
	}
	if len(fresh) != 2 {
		t.Fatalf("fresh keys = %v, want 2 settled syncable entries", slices.Collect(maps.Keys(fresh)))
	}
	if _, isFound := fresh["notes/settled.md"]; !isFound {
		t.Errorf("fresh missing notes/settled.md")
	}
	if _, isFound := fresh["notes/future-settled.md"]; !isFound {
		t.Errorf("fresh missing notes/future-settled.md")
	}
}

func TestDetectMovesFreshAndListedMatching(t *testing.T) {
	t.Run("matches multiple moves sorted by destination path and skips moved records from removals", func(t *testing.T) {
		df := newDetectFixture()
		rec1 := makeDetectRecord(1, "old/first.md", "body-one")
		rec2 := makeDetectRecord(2, "old/second.md", "body-two")
		df.state.sightings["z/first.md"] = makeSettledSnapshot(df.clock.now, "body-one")
		df.state.sightings["a/second.md"] = makeSettledSnapshot(df.clock.now, "body-two")

		scan, err := df.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID: "v1",
			Records: []transfer.FileRecord{rec1, rec2},
		}, df.state.sightings)
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(scan.Moves) != 2 {
			t.Fatalf("moves = %+v, want 2", scan.Moves)
		}
		if scan.Moves[0].To != "a/second.md" || scan.Moves[0].Record.Path != "old/second.md" {
			t.Errorf("moves[0] = %+v, want old/second.md -> a/second.md", scan.Moves[0])
		}
		if scan.Moves[1].To != "z/first.md" || scan.Moves[1].Record.Path != "old/first.md" {
			t.Errorf("moves[1] = %+v, want old/first.md -> z/first.md", scan.Moves[1])
		}
		if len(scan.Removals) != 0 {
			t.Errorf("removals = %+v, want empty", scan.Removals)
		}
		if len(df.state.absences) != 0 {
			t.Errorf("absences = %v, want empty for moved records", df.state.absences)
		}
	})

	t.Run("blocks fresh move when an unclaimed absent file shares the same hash and size", func(t *testing.T) {
		df := newDetectFixture()
		rec := makeDetectRecord(1, "old/report.pdf", "pdf-bytes")
		df.state.sightings["new/report.pdf"] = makeSettledSnapshot(df.clock.now, "pdf-bytes")
		df.absent.files = []host.AbsentFile{
			{Path: "lazy/report.pdf", Hash: strings.ToUpper(rec.BaseHash), Size: rec.Size},
		}

		scan, err := df.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID: "v1",
			Records: []transfer.FileRecord{rec},
		}, df.state.sightings)
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(scan.Moves) != 0 {
			t.Errorf("moves = %+v, want empty when both fresh and absent candidates exist", scan.Moves)
		}
	})

	t.Run("does not match when hash matches but size differs", func(t *testing.T) {
		df := newDetectFixture()
		rec := makeDetectRecord(1, "old/a.md", "same")
		df.state.sightings["new/a.md"] = note.FileSnapshot{
			Hash:       rec.BaseHash,
			Size:       rec.Size + 1,
			ModifiedAt: df.clock.now.Add(-settleTime).UnixNano(),
		}

		scan, err := df.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID: "v1",
			Records: []transfer.FileRecord{rec},
		}, df.state.sightings)
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(scan.Moves) != 0 {
			t.Errorf("moves = %+v, want empty when size differs", scan.Moves)
		}
	})

	t.Run("matches renamed absent files with case-insensitive hash and deterministic sorted pairing", func(t *testing.T) {
		df := newDetectFixture()
		recB := makeDetectRecord(1, "old/b.pdf", "identical")
		recA := makeDetectRecord(2, "old/a.pdf", "identical")
		recKept := makeDetectRecord(3, "kept/c.pdf", "identical")
		df.absent.files = []host.AbsentFile{
			{Path: "kept/c.pdf", Hash: strings.ToUpper(recKept.BaseHash), Size: recKept.Size},
			{Path: ".git/ignored.pdf", Hash: strings.ToUpper(recA.BaseHash), Size: recA.Size},
			{Path: "new/y.pdf", Hash: strings.ToUpper(recA.BaseHash), Size: recA.Size},
			{Path: "new/x.pdf", Hash: strings.ToUpper(recA.BaseHash), Size: recA.Size},
		}

		scan, err := df.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID: "v1",
			Records: []transfer.FileRecord{recB, recA, recKept},
		}, df.state.sightings)
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(scan.Moves) != 2 {
			t.Fatalf("moves = %+v, want 2 paired absent moves", scan.Moves)
		}
		if scan.Moves[0].Record.Path != "old/a.pdf" || scan.Moves[0].To != "new/x.pdf" {
			t.Errorf("moves[0] = %+v, want old/a.pdf -> new/x.pdf", scan.Moves[0])
		}
		if scan.Moves[1].Record.Path != "old/b.pdf" || scan.Moves[1].To != "new/y.pdf" {
			t.Errorf("moves[1] = %+v, want old/b.pdf -> new/y.pdf", scan.Moves[1])
		}
	})

	t.Run("skips absent move when count of unclaimed absent targets does not equal gone count", func(t *testing.T) {
		df := newDetectFixture()
		rec := makeDetectRecord(1, "old/a.pdf", "dup")
		df.absent.files = []host.AbsentFile{
			{Path: "new/1.pdf", Hash: rec.BaseHash, Size: rec.Size},
			{Path: "new/2.pdf", Hash: rec.BaseHash, Size: rec.Size},
		}

		scan, err := df.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID: "v1",
			Records: []transfer.FileRecord{rec},
		}, df.state.sightings)
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(scan.Moves) != 0 {
			t.Errorf("moves = %+v, want empty when target count differs from gone count", scan.Moves)
		}
	})

	t.Run("drops candidate move when source file still exists or is absent on host", func(t *testing.T) {
		df := newDetectFixture()
		recExists := makeDetectRecord(1, "old/exists.md", "body1")
		recAbsent := makeDetectRecord(2, "old/absent.md", "body2")
		df.state.sightings["new/exists.md"] = makeSettledSnapshot(df.clock.now, "body1")
		df.state.sightings["new/absent.md"] = makeSettledSnapshot(df.clock.now, "body2")
		df.files.stats["old/exists.md"] = domain.FileStat{Path: "old/exists.md", Hash: recExists.BaseHash, Size: recExists.Size}
		df.files.statErr["old/absent.md"] = host.ErrFileAbsent

		scan, err := df.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID: "v1",
			Records: []transfer.FileRecord{recExists, recAbsent},
		}, df.state.sightings)
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(scan.Moves) != 0 {
			t.Errorf("moves = %+v, want empty when sources are still present or absent", scan.Moves)
		}
	})
}

func TestDetectMovesRemovalDelayAndAbsenceLifecycle(t *testing.T) {
	t.Run("records first absence timestamp, waits for delay boundary, and prunes restored paths", func(t *testing.T) {
		df := newDetectFixture()
		rec := makeDetectRecord(1, "docs/a.md", "alpha")
		df.state.absences["docs/restored.md"] = df.clock.now.Add(-time.Minute).UnixNano()

		// First scan records docs/a.md absence and drops docs/restored.md.
		scan1, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{rec}}, df.state.sightings)
		if err != nil {
			t.Fatalf("first Execute() err = %v", err)
		}
		if len(scan1.Removals) != 0 {
			t.Errorf("first scan removals = %+v, want empty", scan1.Removals)
		}
		if len(df.files.statCalls) != 0 {
			t.Errorf("StatFile calls before delay = %v, want none", df.files.statCalls)
		}
		if _, isOldKept := df.state.absences["docs/restored.md"]; isOldKept {
			t.Errorf("restored path still in absences")
		}
		firstSeen := df.state.absences["docs/a.md"]
		if firstSeen != df.clock.now.UnixNano() {
			t.Fatalf("firstSeen = %d, want %d", firstSeen, df.clock.now.UnixNano())
		}

		// Just before delay: still no removal and absences map unchanged (no WriteAbsences).
		writesBefore := df.state.writeAbsencesHits
		df.clock.now = df.clock.now.Add(df.delay - time.Nanosecond)
		scan2, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{rec}}, df.state.sightings)
		if err != nil {
			t.Fatalf("before-delay Execute() err = %v", err)
		}
		if len(scan2.Removals) != 0 {
			t.Errorf("before-delay removals = %+v, want empty", scan2.Removals)
		}
		if df.state.writeAbsencesHits != writesBefore {
			t.Errorf("WriteAbsences called when absences did not change")
		}

		// At exact delay boundary: StatFile returns ErrNotExist -> reported as removal.
		df.clock.now = df.clock.now.Add(time.Nanosecond)
		scan3, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{rec}}, df.state.sightings)
		if err != nil {
			t.Fatalf("at-delay Execute() err = %v", err)
		}
		if len(scan3.Removals) != 1 || scan3.Removals[0].Path != "docs/a.md" {
			t.Errorf("at-delay removals = %+v, want [docs/a.md]", scan3.Removals)
		}
	})

	t.Run("does not report removal when host reports file present or absent after delay", func(t *testing.T) {
		df := newDetectFixture()
		recPresent := makeDetectRecord(1, "docs/present.md", "p")
		recAbsent := makeDetectRecord(2, "docs/absent.md", "a")
		past := df.clock.now.Add(-df.delay).UnixNano()
		df.state.absences["docs/present.md"] = past
		df.state.absences["docs/absent.md"] = past
		df.files.stats["docs/present.md"] = domain.FileStat{Path: "docs/present.md", Hash: recPresent.BaseHash}
		df.files.statErr["docs/absent.md"] = host.ErrFileAbsent

		scan, err := df.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID: "v1",
			Records: []transfer.FileRecord{recPresent, recAbsent},
		}, df.state.sightings)
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(scan.Removals) != 0 {
			t.Errorf("removals = %+v, want empty for present and absent files", scan.Removals)
		}
	})

	t.Run("lists delayed removals when IsSettlingListed is true and still filters non-gone files", func(t *testing.T) {
		df := newDetectFixture()
		spy := &settleSpy{}
		df.uc = NewDetectMoves(DetectDeps{
			Host:   &detectFakeHost{files: df.files, absent: df.absent},
			State:  df.state,
			Clock:  df.clock,
			Delay:  func() time.Duration { return df.delay },
			Settle: spy,
		})
		recGone := makeDetectRecord(1, "docs/gone.md", "gone")
		recPresent := makeDetectRecord(2, "docs/present.md", "present")
		recAbsent := makeDetectRecord(3, "docs/absent.md", "absent")
		df.files.stats["docs/present.md"] = domain.FileStat{Path: "docs/present.md", Hash: recPresent.BaseHash}
		df.files.statErr["docs/absent.md"] = host.ErrFileAbsent

		scan, err := df.uc.Execute(t.Context(), transfer.ScanInput{
			VaultID:  "v1",
			Records:  []transfer.FileRecord{recGone, recPresent, recAbsent},
			ScanMode: transfer.ScanMode{IsSettlingListed: true, IsUnreadableRefused: false},
		}, df.state.sightings)
		if err != nil {
			t.Fatalf("Execute() err = %v", err)
		}
		if len(scan.Removals) != 1 || scan.Removals[0].Path != "docs/gone.md" {
			t.Errorf("removals = %+v, want [docs/gone.md]", scan.Removals)
		}
		if df.state.absences["docs/gone.md"] != df.clock.now.UnixNano() {
			t.Errorf("absences[docs/gone.md] = %d, want %d", df.state.absences["docs/gone.md"], df.clock.now.UnixNano())
		}
		if len(spy.times) != 0 {
			t.Errorf("wakes = %v, want none when IsSettlingListed is true", spy.times)
		}
	})
}

func TestDetectMoves_FindsTheRemovalOfAHiddenFileOnceItIsOffTheList(t *testing.T) {
	df := newDetectFixture()
	record := makeDetectRecord(1, "Harvest.csv", "beans,40")
	// The host hides a listed file while the plugin that serves it is disabled.
	df.absent.files = []host.AbsentFile{{Path: record.Path, Hash: record.BaseHash, Size: record.Size}}
	in := transfer.ScanInput{VaultID: "v1", Records: []transfer.FileRecord{record}, ScanMode: transfer.ScanMode{IsSettlingListed: true}}

	hidden, err := df.uc.Execute(t.Context(), in, df.state.sightings)
	if err != nil {
		t.Fatal(err)
	}
	df.absent.files = nil
	removed, err := df.uc.Execute(t.Context(), in, df.state.sightings)
	if err != nil {
		t.Fatal(err)
	}

	if len(hidden.Removals) != 0 {
		t.Errorf("removals of a listed file = %+v, want none", hidden.Removals)
	}
	if len(removed.Removals) != 1 {
		t.Errorf("removals of a file off the list = %+v, want the file", removed.Removals)
	}
}

func TestDetectMoves_FindsNoMoveWithoutOneMissingAndOneNewFileOfTheSameContent(t *testing.T) {
	tests := map[string]struct {
		missing map[string]string
		added   map[string]string
	}{
		"two new files have the hash of the missing file": {
			missing: map[string]string{"Papers/Report.pdf": "pdf bytes"},
			added:   map[string]string{"Papers/Copy 1.pdf": "pdf bytes", "Papers/Copy 2.pdf": "pdf bytes"},
		},
		"two missing files have the hash of the new file": {
			missing: map[string]string{"Papers/A.pdf": "pdf bytes", "Papers/B.pdf": "pdf bytes"},
			added:   map[string]string{"Papers/C.pdf": "pdf bytes"},
		},
		"the new file has the size and another hash": {
			missing: map[string]string{"Papers/Report.pdf": "aaaa"},
			added:   map[string]string{"Papers/Other.pdf": "bbbb"},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			df := newDetectFixture()
			var records []transfer.FileRecord
			var id byte
			for path, content := range test.missing {
				id++
				records = append(records, makeDetectRecord(id, path, content))
			}
			for path, content := range test.added {
				df.state.sightings[path] = makeSettledSnapshot(df.clock.now, content)
			}

			found, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: records}, df.state.sightings)

			if err != nil || len(found.Moves) != 0 {
				t.Errorf("Execute() = (%+v, %v), want no move", found.Moves, err)
			}
		})
	}
}

func TestDetectMoves_ListsAFileReplacedByAFolderOfItsNameAsRemovedOnceTheDelayPassed(t *testing.T) {
	df := newDetectFixture()
	df.files.statErr["Projects"] = host.ErrIsFolder
	df.state.absences["Projects"] = df.clock.now.Add(-df.delay).UnixNano()
	records := []transfer.FileRecord{makeDetectRecord(1, "Projects", "project list")}

	found, err := df.uc.Execute(t.Context(), transfer.ScanInput{VaultID: "v1", Records: records}, df.state.sightings)

	if err != nil || len(found.Removals) != 1 || found.Removals[0].Path != "Projects" {
		t.Errorf("Execute() = (%+v, %v), want the file Projects removed", found.Removals, err)
	}
}

func TestDetectMoves_FindsNoRemovalWithAnUnsentCopy(t *testing.T) {
	const content = "pdf bytes"
	for name, one := range map[string]note.FileSnapshot{
		"a settled file": makeSettledSnapshot(newDetectFixture().clock.now, content),
		"a file written now": {
			Hash: note.Hash([]byte(content)), Size: int64(len(content)), ModifiedAt: newDetectFixture().clock.now.UnixNano(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			df := newDetectFixture()
			records := []transfer.FileRecord{makeDetectRecord(1, "Papers/A.pdf", content), makeDetectRecord(2, "Papers/B.pdf", content)}
			since := df.clock.now.Add(-df.delay).UnixNano()
			df.state.absences["Papers/A.pdf"], df.state.absences["Papers/B.pdf"] = since, since
			df.state.sightings["Archive/C.pdf"] = one
			in := transfer.ScanInput{VaultID: "v1", Records: records, Bases: transfer.GetBases(records)}

			before, err := df.uc.Execute(t.Context(), in, df.state.sightings)
			if err != nil {
				t.Fatal(err)
			}
			in.Records = append(in.Records, makeDetectRecord(3, "Archive/C.pdf", content))
			in.Bases = transfer.GetBases(in.Records)
			after, err := df.uc.Execute(t.Context(), in, df.state.sightings)
			if err != nil {
				t.Fatal(err)
			}

			if len(before.Moves) != 0 || len(before.Removals) != 0 {
				t.Errorf("before the file is sent: moves = %+v, removals = %+v, want neither", before.Moves, before.Removals)
			}
			if len(after.Removals) != 2 {
				t.Errorf("once the file is sent: removals = %+v, want both files", after.Removals)
			}
		})
	}
}

func TestDetectMoves_FindsNoRemovalWithAnUnsentCopyOverAnotherFile(t *testing.T) {
	df := newDetectFixture()
	records := []transfer.FileRecord{makeDetectRecord(1, "Papers/Draft.pdf", "the final text"), makeDetectRecord(2, "Papers/Report.pdf", "the first text")}
	df.state.absences["Papers/Draft.pdf"] = df.clock.now.Add(-df.delay).UnixNano()
	df.state.sightings["Papers/Report.pdf"] = makeSettledSnapshot(df.clock.now, "the final text")
	in := transfer.ScanInput{VaultID: "v1", Records: records, Bases: transfer.GetBases(records)}

	found, err := df.uc.Execute(t.Context(), in, df.state.sightings)

	if err != nil || len(found.Moves) != 0 || len(found.Removals) != 0 {
		t.Errorf("Execute() = (%+v, %v), want no move and no removal", found, err)
	}
}
