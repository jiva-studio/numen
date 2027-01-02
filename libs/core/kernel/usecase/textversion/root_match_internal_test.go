package textversion

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestRootSearchSelectsNotesAndFilesBySize(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("note.md", domain.KindNote, []byte("short"), 1)
	shelf.Put("book.pdf", domain.KindFile, []byte("book"), 1)
	shelf.Put("other.pdf", domain.KindFile, []byte("other"), 1)
	for _, test := range []struct {
		roots []text.Record
		want  []string
	}{
		{[]text.Record{{Root: text.Root{Property: domain.TextSourceProperty{Key: "source"}}}}, []string{"note.md"}},
		{[]text.Record{{Root: text.Root{Size: 4}}}, []string{"book.pdf"}},
		{[]text.Record{{Root: text.Root{Size: 5}}}, []string{"note.md", "other.pdf"}},
	} {
		files, whole, err := walkRootFiles(t.Context(), shelf, test.roots)
		if err != nil || !whole || len(files) != len(test.want) {
			t.Fatalf("walk = %v, %v, %v, want %v", files, whole, err, test.want)
		}
		for i, file := range files {
			if file.Path != test.want[i] {
				t.Errorf("file %d = %s, want %s", i, file.Path, test.want[i])
			}
		}
	}
}

func TestPropertyRootsDistinguishAbsentAndDifferentValues(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	stat := domain.FileStat{Path: "note.md", Kind: domain.KindNote}
	shelf.Put(stat.Path, stat.Kind, []byte("---\nsource: book\ncount: 3\n---\n"), 1)
	match := readProperties(t.Context(), shelf, stat)
	for _, tc := range []struct {
		key, value string
		want       bool
	}{
		{"source", "book", true},
		{"source", "other", false},
		{"unknown", "book", false},
		{"count", "3", true},
	} {
		if got := match(domain.TextSourceProperty{Key: tc.key, Value: tc.value}); got != tc.want {
			t.Errorf("property %q = %q: match = %v, want %v", tc.key, tc.value, got, tc.want)
		}
	}
	shelf.Put(stat.Path, stat.Kind, []byte("---\nsource: [book\n---\n"), 1)
	match = readProperties(t.Context(), shelf, stat)
	if !match(domain.TextSourceProperty{Key: "source", Value: "book"}) || match(domain.TextSourceProperty{Key: "source", Value: "other"}) {
		t.Error("invalid frontmatter did not preserve only the matching value")
	}
	shelf.PutAbsent(stat.Path, stat.Kind, 10, 1)
	if !readProperties(t.Context(), shelf, stat)(domain.TextSourceProperty{Key: "source", Value: "book"}) {
		t.Error("an unreadable note excluded a possible root")
	}
}

func TestRootSearchLimitsPropertyReadsToNotes(t *testing.T) {
	shelf := libraryfake.NewLibrary()
	shelf.Put("note.md", domain.KindNote, []byte("---\nsource: book\n---\n"), 1)
	shelf.Put("book.pdf", domain.KindFile, []byte("book"), 1)
	property := text.Root{Property: domain.TextSourceProperty{Key: "source", Value: "book"}}
	for _, file := range []domain.FileStat{{Path: "book.pdf", Kind: domain.KindFile}, {Path: "note.md", Kind: domain.KindNote}} {
		match, err := (vaultRoots{}).readRoots(t.Context(), libraryfake.GetFirst(), shelf, file, []text.Record{{Root: property}})
		if err != nil {
			t.Fatal(err)
		}
		if got := match(property); got != (file.Kind == domain.KindNote) {
			t.Errorf("%s: property match = %v", file.Path, got)
		}
	}
	if len(shelf.Reads) != 1 || shelf.Reads["note.md"] != 1 {
		t.Errorf("property reads = %v", shelf.Reads)
	}
}

func TestRecordIdentityIncludesPathSizeAndTime(t *testing.T) {
	now := time.Unix(12, 0)
	record := text.Record{Version: domain.TextVersion{File: "a"}, FileSize: 4, FileTime: now}
	for _, file := range []domain.FileStat{
		{Path: "b", Size: 4, ModTime: now},
		{Path: "a", Size: 5, ModTime: now},
		{Path: "a", Size: 4, ModTime: now.Add(time.Second)},
	} {
		if isRecordOfFile(record, file) {
			t.Errorf("record matched changed file %v", file)
		}
	}
	if !isRecordOfFile(record, domain.FileStat{Path: "a", Size: 4, ModTime: now}) {
		t.Error("the original file did not match")
	}
}

func TestSkipReportsEachVaultAndRevisionOnce(t *testing.T) {
	files := NewReadFiles(nil, nil)
	file := domain.FileStat{Path: "a.md"}
	failure := errors.New("failed read")
	for _, vault := range []domain.VaultID{"v1", "v2"} {
		if got := files.skip(vault, file, failure); len(got) != 1 || !errors.Is(got[0], failure) {
			t.Errorf("first skip = %v", got)
		}
		if got := files.skip(vault, file, failure); len(got) != 0 {
			t.Errorf("repeated skip = %v", got)
		}
	}
	file.ModTime = time.Unix(1, 0)
	if got := files.skip("v1", file, failure); len(got) != 1 {
		t.Errorf("changed file skip = %v", got)
	}
}

type fileSchedule struct {
	machineport.Timer
	vaults  []domain.VaultID
	listErr error
	readErr error
	cancel  context.CancelFunc
}

func (s *fileSchedule) List() ([]domain.Vault, error) {
	return []domain.Vault{libraryfake.GetFirst(), libraryfake.GetSecond()}, s.listErr
}

func (s *fileSchedule) Execute(_ context.Context, v domain.Vault) (SkippedFiles, error) {
	s.vaults = append(s.vaults, v.ID)
	if s.cancel != nil {
		s.cancel()
	}
	return nil, s.readErr
}

func TestFileScheduleReportsErrorsAndStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	failure := errors.New("unavailable")
	schedule := &fileSchedule{listErr: failure}
	files := NewKeepFiles(schedule, schedule, schedule)
	var reports []error
	report := func(err error) { reports = append(reports, err) }
	files.ReadArrived(ctx, report)
	if len(schedule.vaults) != 0 || len(reports) != 1 || !errors.Is(reports[0], failure) {
		t.Fatalf("list failure: vaults = %v, reports = %v", schedule.vaults, reports)
	}
	schedule.listErr, schedule.readErr = nil, failure
	files.ReadArrived(ctx, report)
	if !slices.Equal(schedule.vaults, []domain.VaultID{libraryfake.GetFirst().ID, libraryfake.GetSecond().ID}) || len(reports) != 3 {
		t.Errorf("read failures: vaults = %v, reports = %v", schedule.vaults, reports)
	}
	schedule.vaults, schedule.cancel = nil, cancel
	files.ReadArrived(ctx, report)
	if len(schedule.vaults) != 1 || len(reports) != 3 {
		t.Errorf("canceled read: vaults = %v, reports = %v", schedule.vaults, reports)
	}
}

func TestFileScheduleCoalescesOnlyTextNotifications(t *testing.T) {
	files := NewKeepFiles(nil, nil, nil)
	files.Wake("v1", "other")
	if len(files.wake) != 0 {
		t.Error("unrelated file woke the reader")
	}
	files.Wake("v1", text.DataID)
	files.Wake("v2", text.DataID)
	if len(files.wake) != 1 {
		t.Errorf("pending reads = %d, want 1", len(files.wake))
	}
}
