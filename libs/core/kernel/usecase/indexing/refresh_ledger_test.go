package indexing_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestOnlyAnIndexedNoteOfThatPathIsTakenForCurrent(t *testing.T) {
	t.Parallel()
	old := getMemBase().Add(-time.Hour)
	other := domain.FileStat{Path: "Other.md", Kind: domain.KindNote, Size: 7, ModTime: old}
	asBook := domain.FileStat{Path: "Note.md", Kind: domain.KindFile, Size: 7, ModTime: old}
	asNote := domain.FileStat{Path: "Note.md", Kind: domain.KindNote, Size: 7, ModTime: old}
	for name, tc := range map[string]struct {
		item  []domain.FileStat
		saved int
	}{
		"a note of another path": {item: []domain.FileStat{other}, saved: 1},
		"a book at the path":     {item: []domain.FileStat{asBook}, saved: 1},
		"the note after another": {item: []domain.FileStat{other, asNote}, saved: 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newMemWorld()
			w.addNote("Note.md", "entropy", old)
			w.item["Note.md"] = tc.item

			execute(t, w.refresh(), "Note.md")

			if got := len(w.savedPaths()); got != tc.saved {
				t.Errorf("saved %d notes, want %d", got, tc.saved)
			}
		})
	}
}

func TestANoteIsRecentWhileItIsYoungerThanTheGranularity(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		age   time.Duration
		saved int
	}{
		"1.5 seconds":         {age: 1500 * time.Millisecond, saved: 1},
		"just under the step": {age: indexing.TimestampGranularity - time.Nanosecond, saved: 1},
		"exactly the step":    {age: indexing.TimestampGranularity, saved: 0},
		"2.5 seconds":         {age: 2500 * time.Millisecond, saved: 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newMemWorld()
			w.addNote("Note.md", "entropy", getMemBase())
			w.index("Note.md")
			w.setNow(getMemBase().Add(tc.age))

			execute(t, w.refresh(), "Note.md")

			if got := len(w.savedPaths()); got != tc.saved {
				t.Errorf("saved %d notes, want %d", got, tc.saved)
			}
		})
	}
}

func TestLedger_RetainsRecentNoteWithinWindow(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.addNote("Note.md", "entropy", getMemBase().Add(-time.Second))
	refresh := w.refresh()

	execute(t, refresh, "Note.md")
	if n := refresh.Ledger.Len(); n != 1 {
		t.Fatalf("the ledger holds %d notes after a recent save", n)
	}
	res := execute(t, refresh, "Note.md")

	if fmt.Sprint(res.Indexed) != "[Note.md]" || len(w.savedPaths()) != 1 {
		t.Errorf("indexed %v after %d saves", res.Indexed, len(w.savedPaths()))
	}
	if n := refresh.Ledger.Len(); n != 1 {
		t.Errorf("the ledger holds %d notes, want the one still in the window", n)
	}
}

func TestTheLedgerReleasesANoteOnceItsFileHasLeftTheWindow(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.addNote("Note.md", "entropy", getMemBase().Add(-time.Second))
	refresh := w.refresh()
	execute(t, refresh, "Note.md")

	calls := 0
	w.clock = func() time.Time {
		calls++
		if calls == 1 {
			return getMemBase()
		}
		return getMemBase().Add(3 * time.Second)
	}
	execute(t, refresh, "Note.md")

	if n := refresh.Ledger.Len(); n != 0 {
		t.Errorf("the ledger holds %d notes of a file that left the window", n)
	}
}

func TestANoteTheIndexChangedBelowTheLedgerIsSavedAgain(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	f := w.addNote("Note.md", "entropy", getMemBase().Add(-time.Second))
	refresh := w.refresh()
	execute(t, refresh, "Note.md")

	f.fp.ModTime = getMemBase().Add(-500 * time.Millisecond)
	w.index("Note.md")
	execute(t, refresh, "Note.md")

	if got := len(w.savedPaths()); got != 2 {
		t.Errorf("saved %d times, want 2", got)
	}
}

func TestANoteThatCannotBeReadAgainIsNotTakenForCurrent(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	f := w.addNote("Empty.md", "", getMemBase().Add(-time.Second))
	refresh := w.refresh()
	execute(t, refresh, "Empty.md")

	f.readErr = fs.ErrPermission
	res := execute(t, refresh, "Empty.md")

	if fmt.Sprint(res.Unreadable) != "[Empty.md]" || len(res.Indexed) != 0 {
		t.Errorf("unreadable %v, indexed %v", res.Unreadable, res.Indexed)
	}
}

func TestLedger_EvictsOutOfWindowEntryOnSave(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.addNote("A.md", "entropy", getMemBase())
	w.addNote("B.md", "entropy", getMemBase().Add(indexing.TimestampGranularity))
	w.setNow(getMemBase().Add(time.Second))
	refresh := w.refresh()
	execute(t, refresh, "A.md")

	w.setNow(getMemBase().Add(indexing.TimestampGranularity))
	execute(t, refresh, "B.md")

	if n := refresh.Ledger.Len(); n != 1 {
		t.Errorf("the ledger holds %d notes, want B only", n)
	}
}

func TestLedger_EvictsOutOfWindowEntryOnLookup(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.addNote("A.md", "entropy", getMemBase())
	w.addNote("C.md", "entropy", getMemBase().Add(-time.Hour))
	w.index("C.md")
	w.setNow(getMemBase().Add(time.Second))
	refresh := w.refresh()
	execute(t, refresh, "A.md")

	w.setNow(getMemBase().Add(3 * time.Second))
	execute(t, refresh, "C.md")

	if n := refresh.Ledger.Len(); n != 0 {
		t.Errorf("the ledger holds %d notes of files that left the window", n)
	}
}

func TestTheLedgerForgetsANoteThatIsSavedOutsideTheWindow(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	f := w.addNote("Note.md", "entropy", getMemBase().Add(-time.Second))
	refresh := w.refresh()
	execute(t, refresh, "Note.md")

	f.fp.ModTime = getMemBase().Add(-time.Hour)
	f.fp.Size++
	execute(t, refresh, "Note.md")

	if n := refresh.Ledger.Len(); n != 0 {
		t.Errorf("the ledger holds %d notes of a file that left the window", n)
	}
}

func TestEveryRecentNoteIsRecordedWhateverTheOthersAre(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	paths := []string{"Recent.md"}
	w.addNote("Recent.md", "entropy", getMemBase().Add(-500*time.Millisecond))
	for i := range 8 {
		path := fmt.Sprintf("Old%d.md", i)
		w.addNote(path, "entropy", getMemBase().Add(-time.Hour))
		paths = append(paths, path)
	}
	refresh := w.refresh()
	refresh.Force = true

	for run := range 8 {
		refresh.Ledger = indexing.NewLedger()
		execute(t, refresh, paths...)
		if n := refresh.Ledger.Len(); n != 1 {
			t.Fatalf("run %d: the ledger holds %d notes, want the recent one", run, n)
		}
	}
}

func TestARefreshWithoutALedgerSavesARecentNoteEveryTime(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	f := w.addNote("Note.md", "entropy", getMemBase().Add(-time.Second))
	refresh := w.refresh()
	refresh.Ledger = nil

	execute(t, refresh, "Note.md")
	execute(t, refresh, "Note.md")
	f.fp.ModTime = getMemBase().Add(-time.Hour)
	f.fp.Size++
	execute(t, refresh, "Note.md")

	if got := len(w.savedPaths()); got != 3 {
		t.Errorf("saved %d times, want 3", got)
	}
	if n := refresh.Ledger.Len(); n != 0 {
		t.Errorf("a missing ledger holds %d notes", n)
	}
}

func TestARefreshWithoutALedgerConsumesASettledNoteForCurrent(t *testing.T) {
	t.Parallel()
	w := newMemWorld()
	w.addNote("Note.md", "entropy", getMemBase().Add(-time.Hour))
	w.index("Note.md")
	refresh := w.refresh()
	refresh.Ledger = nil

	res := execute(t, refresh, "Note.md")

	if fmt.Sprint(res.Indexed) != "[Note.md]" || len(w.savedPaths()) != 0 {
		t.Errorf("indexed %v after %d saves", res.Indexed, len(w.savedPaths()))
	}
}

func TestARecentNoteMissingFromTheLedgerIsSaved(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{"Note.md": settledNote})
	db := openIndex(t)
	if _, err := scanner(vaultreader.Readers{}, db).Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	stat, err := os.Stat(filepath.Join(v.Path, "Note.md"))
	if err != nil {
		t.Fatal(err)
	}
	saves := &savesCounted{NoteRepository: db.Notes().Repository()}
	// The clock is set to the modification time, so the note is recent however long the scan took.
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: db.Vaults().Repository(), Notes: saves,
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.NewClockAt(stat.ModTime()),
		Ledger: indexing.NewLedger(),
	})

	refreshOne(t, refresh, v, "Note.md")

	if n := saves.saved.Load(); n != 1 {
		t.Errorf("%d notes were saved", n)
	}
}

func TestRefresh_LongSaveRunKeepsOnlyRecentLedgerWindow(t *testing.T) {
	t.Parallel()
	v := vaulttest.NewVault(t, map[string]string{"Note.md": settledNote})
	db := openIndex(t)
	if _, err := scanner(vaultreader.Readers{}, db).Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	var tick atomic.Int64
	start := testsupport.GetEpoch()
	ticking := tickingClock{start: start, tick: &tick}
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(),
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: ticking,
		Ledger: indexing.NewLedger(),
	})

	const perWindow = 4
	step := indexing.TimestampGranularity / perWindow
	for i := range 10 * perWindow {
		tick.Store(int64(step) * int64(i))
		rewrite(t, v, "Note.md", fmt.Sprintf("---\ntitle: Note\n---\n\n# Note\n\nversion %03d\n", i))
		pos := ticking.Now()
		if err := os.Chtimes(filepath.Join(v.Path, "Note.md"), pos, pos); err != nil {
			t.Fatal(err)
		}
		refreshOne(t, refresh, v, "Note.md")
		if n := refresh.Ledger.Len(); n > 1 {
			t.Fatalf("the ledger holds %d entries after save %d", n, i)
		}
	}
	tick.Add(int64(2 * indexing.TimestampGranularity))
	other := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(),
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: ticking,
		Ledger: indexing.NewLedger(),
	})

	other.Ledger = refresh.Ledger
	refreshOne(t, other, v, "Note.md")
	if n := refresh.Ledger.Len(); n != 0 {
		t.Errorf("the ledger holds %d entries once the window has passed", n)
	}
}

// tickingClock reports start moved forward by the nanoseconds in tick.
type tickingClock struct {
	start time.Time
	tick  *atomic.Int64
}

func (c tickingClock) Now() time.Time { return c.start.Add(time.Duration(c.tick.Load())) }
