package write_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/healthkeytest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/write"
)

func TestDownload_CreatesAnAbsentNoteAndWritesAPresentOne(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	rev, meta := w.MakeRevision(t, 1, fileID, 1, "note.md", []byte("body"))

	if err := w.NewWriter().Download(t.Context(), rev, meta, transfer.LocalFile{Path: meta.Path}); err != nil {
		t.Fatalf("Download(create) err = %v", err)
	}
	if string(w.Files.Created["note.md"]) != "body" || len(w.Downloads.Forgot) != 1 {
		t.Errorf("created=%q forgot=%d", w.Files.Created["note.md"], len(w.Downloads.Forgot))
	}

	rev2, meta2 := w.MakeRevision(t, 2, fileID, 2, "note.md", []byte("body2"))
	if err := w.NewWriter().Download(t.Context(), rev2, meta2, transfer.LocalFile{Path: "note.md", Hash: meta.Hash, Stat: domain.FileStat{Path: "note.md"}}); err != nil {
		t.Fatalf("Download(write) err = %v", err)
	}
	if string(w.Files.Written["note.md"]) != "body2" {
		t.Errorf("written=%q, want body2", w.Files.Written["note.md"])
	}
	if rec, _ := w.Records.Get(fileID); !slices.Equal(rec.HeadRev, rev2.ID) || !slices.Equal(w.Progress.GetResult().Applied, []string{"note.md", "note.md"}) {
		t.Errorf("record = %+v applied = %v", rec, w.Progress.GetResult().Applied)
	}
}

func TestDownload_DefersADamagedFileAndReportsIt(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 6, pulltest.MakeFileID(1), 1, strings.Repeat("Beds/", 120)+"corrupt.bin", []byte("x"))
	meta.Kind = note.KindBinary
	w.Transfers.PlaceErr = transfer.ErrIntegrity

	if err := w.NewWriter().Download(t.Context(), rev, meta, transfer.LocalFile{Path: meta.Path}); err != nil {
		t.Fatalf("Download(ErrIntegrity) err = %v, want nil", err)
	}
	if len(w.Downloads.Discarded) != 1 {
		t.Errorf("discarded = %d, want 1", len(w.Downloads.Discarded))
	}
	item, ok := w.Health.Reported[write.KeyIntegrity]
	if !ok || !healthkeytest.IsValid(write.KeyIntegrity) {
		t.Errorf("health items = %+v, want one under a valid key %q", w.Health.Reported, write.KeyIntegrity)
	}
	if count := utf8.RuneCountInString(item.Detail); count != health.MaxDetailLength {
		t.Errorf("the detail has %d characters, want the long path cut to %d", count, health.MaxDetailLength)
	}
	if at, isHeld := pulltest.GetHold(w.Progress); !isHeld || at != 5 {
		t.Errorf("hold = (%d, %v), want (5, true)", at, isHeld)
	}
}

func TestDownload_ReportsAFileCreatedMeanwhileAsAConflict(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 9, pulltest.MakeFileID(2), 1, "race.md", []byte("x"))
	w.Files.CreateErr = host.ErrAlreadyExists

	if err := w.NewWriter().Download(t.Context(), rev, meta, transfer.LocalFile{Path: meta.Path}); err != nil {
		t.Fatalf("Download(ErrAlreadyExists) err = %v, want nil", err)
	}
	if !slices.Equal(w.Progress.GetResult().Conflicts, []string{"race.md"}) {
		t.Errorf("conflicts = %v, want [race.md]", w.Progress.GetResult().Conflicts)
	}
}

func TestDownload_KeepsTheOldRecordWhenTheHostDoesNotWriteTheNote(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		conflicts []string
	}{
		{name: "the note changed meanwhile", err: host.ErrStale, conflicts: []string{"List.md"}},
		{name: "the disk failed", err: errors.New("power loss"), conflicts: nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := pulltest.NewWorld(t)
			id, base := pulltest.MakeFileID(1), note.Hash([]byte("milk"))
			w.SetRecords(transfer.FileRecord{FileID: id, Path: "List.md", BaseHash: base, HeadRev: []byte{1}, Version: 1})
			stat := domain.FileStat{Path: "List.md", Size: 4, Hash: base}
			w.Files.Stats["List.md"] = stat
			w.Files.WriteErr, w.Conflicts.Err = tc.err, tc.err
			rev, meta := w.MakeRevision(t, 6, id, 2, "List.md", []byte("bread"))

			err := w.NewWriter().Download(t.Context(), rev, meta, transfer.LocalFile{Path: "List.md", Hash: base, Stat: stat})
			if isRefused := err != nil; isRefused != (tc.conflicts == nil) {
				t.Fatalf("Download() = %v", err)
			}

			if got, _ := w.Records.Get(id); got.BaseHash != base || got.Version != 1 {
				t.Errorf("record = %+v, want the old text as the base", got)
			}
			if got := w.Progress.GetResult().Conflicts; !slices.Equal(got, tc.conflicts) {
				t.Errorf("conflicts = %v, want %v", got, tc.conflicts)
			}
		})
	}
}

func TestDownload_RefusesTheFileOnlyWhileThePullRuns(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "a.md", []byte("x"))
	rawErr := errors.New("disk locked")
	w.Files.CreateErr = rawErr

	got := w.NewWriter().Download(t.Context(), rev, meta, transfer.LocalFile{Path: meta.Path})
	if refusal, ok := errors.AsType[*transfer.WriteError](got); !ok || refusal.GetPath() != "a.md" {
		t.Fatalf("Download(active ctx) = %T (%v), want *transfer.WriteError", got, got)
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	got = w.NewWriter().Download(canceled, rev, meta, transfer.LocalFile{Path: meta.Path})
	if refusal, ok := errors.AsType[*transfer.WriteError](got); ok || refusal != nil || !errors.Is(got, rawErr) {
		t.Fatalf("Download(canceled ctx) = %v, want the raw error", got)
	}
}

func TestResolve_RecordsTheCopyOfTheLocalEdit(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	rev, meta := w.MakeRevision(t, 2, fileID, 2, "c.md", []byte("remote"))
	w.SetRecords(transfer.FileRecord{FileID: fileID, Path: "c.md", BaseHash: note.Hash([]byte("base")), Version: 1})
	w.Conflicts.Outcome.Applied, w.Conflicts.Outcome.Copy = []string{"c.md"}, "c (conflict).md"

	if err := w.NewWriter().Resolve(t.Context(), rev, meta, transfer.LocalFile{Path: "c.md", Hash: note.Hash([]byte("local")), Stat: domain.FileStat{Path: "c.md"}}); err != nil {
		t.Fatal(err)
	}
	result := w.Progress.GetResult()
	if len(w.Conflicts.Inputs) != 1 || !slices.Equal(result.Resolved, []string{"c.md"}) || !slices.Equal(result.Applied, []string{"c.md"}) {
		t.Errorf("conflicts = %d resolved = %v applied = %v", len(w.Conflicts.Inputs), result.Resolved, result.Applied)
	}
	if w.State.WriteRecordsCalls != 1 || len(w.Downloads.Forgot) != 1 {
		t.Errorf("records written %d times, forgot %d", w.State.WriteRecordsCalls, len(w.Downloads.Forgot))
	}
	if records := w.Records.List(); len(records) != 1 || !slices.Equal(records[0].HeadRev, rev.ID) || records[0].BaseHash != meta.Hash {
		t.Errorf("records = %+v, want only c.md at the head, so the copy is sent as a new file", records)
	}
	if at, isHeld := pulltest.GetHold(w.Progress); isHeld {
		t.Errorf("hold = %d, want the position to move past the settled note", at)
	}
}

func TestResolve_DefersAConflictTheResolverDidNotSettle(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 4, pulltest.MakeFileID(1), 2, "c.md", []byte("remote"))
	w.Conflicts.Err = errors.New("conflict unresolved")

	if err := w.NewWriter().Resolve(t.Context(), rev, meta, transfer.LocalFile{Path: "c.md", Hash: note.Hash([]byte("local")), Stat: domain.FileStat{Path: "c.md"}}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.Progress.GetResult().Conflicts, []string{"c.md"}) || len(w.Downloads.Discarded) != 1 {
		t.Errorf("conflicts = %v discarded = %d", w.Progress.GetResult().Conflicts, len(w.Downloads.Discarded))
	}
}
