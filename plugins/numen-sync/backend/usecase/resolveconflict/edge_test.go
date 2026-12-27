package resolveconflict_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/resolveconflict"
)

func (s *setup) assertKept(t *testing.T, path, local string, replaced int) {
	t.Helper()
	if got, _ := s.vault.get(path); got != local || replaced != 0 {
		t.Errorf("note = %q after %d replacements, want the local %q untouched", got, replaced, local)
	}
	if got, ok := s.vault.get(listCopy); ok {
		t.Errorf("copy = %q, want none", got)
	}
	if len(s.vault.staged) != 0 {
		t.Errorf("%d staged files are left, want none", len(s.vault.staged))
	}
}

func TestResolve_KeepsTheConflictWhenTheStatOfTheLocalFileChangesWithTheSameBytes(t *testing.T) {
	for name, change := range map[string]func(stat *domain.FileStat){
		"hash":     func(stat *domain.FileStat) { stat.Hash = "edited elsewhere" },
		"size":     func(stat *domain.FileStat) { stat.Size++ },
		"mod time": func(stat *domain.FileStat) { stat.ModTime = stat.ModTime.Add(time.Second) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newSetup()
			s.vault.put(list, "eggs")
			s.vault.change = func(read *host.ByteRange) { change(&read.Stat) }
			var replaced int

			_, err := s.res.Execute(t.Context(), s.input(list, "bread", &replaced))

			if !errors.Is(err, resolveconflict.ErrFileChanged) {
				t.Errorf("error = %v, want %v", err, resolveconflict.ErrFileChanged)
			}
			s.assertKept(t, list, "eggs", replaced)
			if len(s.vault.places) != 0 {
				t.Errorf("the copy was placed %d times, want never", len(s.vault.places))
			}
		})
	}
}

func TestResolve_KeepsTheConflictWhenTheLocalFileReadsEmpty(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "e")
	s.vault.change = func(read *host.ByteRange) { read.Content = []byte{} }
	var replaced int

	_, err := s.res.Execute(t.Context(), s.input(list, "bread", &replaced))

	if !errors.Is(err, resolveconflict.ErrFileChanged) {
		t.Errorf("error = %v, want %v", err, resolveconflict.ErrFileChanged)
	}
	s.assertKept(t, list, "e", replaced)
	if len(s.vault.places) != 0 {
		t.Errorf("the copy was placed %d times, want never", len(s.vault.places))
	}
}

func TestResolve_KeepsAnEmptyNoteInAnEmptyCopyAfterOneRead(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "")

	outcome, err := s.res.Execute(t.Context(), s.input(list, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if got, ok := s.vault.get(listCopy); !ok || got != "" || outcome.Copy != listCopy {
		t.Errorf("copy = %q (there: %v) at %q, want an empty copy at %q", got, ok, outcome.Copy, listCopy)
	}
	if !slices.Equal(s.vault.lengths, []int64{1}) {
		t.Errorf("reads asked for %v bytes, want one read of 1", s.vault.lengths)
	}
}

func TestResolve_KeepsTheConflictWhenAnEmptyNoteIsRemovedBeforeTheCopy(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "")
	var replaced int
	in := s.input(list, "bread", &replaced)
	s.vault.remove(list)

	if _, err := s.res.Execute(t.Context(), in); err == nil {
		t.Fatal("error = nil, want the error of the read")
	}
	if got, ok := s.vault.get(listCopy); ok || replaced != 0 {
		t.Errorf("copy = %q (there: %v) after %d replacements, want no copy and no head", got, ok, replaced)
	}
}

func TestResolve_ReadsTheLastRangeOfALargeFileForWhatIsLeft(t *testing.T) {
	s := newSetup()
	local := strings.Repeat("x", host.MaxReadBytes+10)
	s.vault.put(pdf, local)

	if _, err := s.res.Execute(t.Context(), s.input(pdf, "edited there", new(int))); err != nil {
		t.Fatal(err)
	}
	if want := []int64{host.MaxReadBytes, 10}; !slices.Equal(s.vault.lengths, want) {
		t.Errorf("reads asked for %v bytes, want %v", s.vault.lengths, want)
	}
	if got, _ := s.vault.get("Papers/Report (conflict 2026-11-23).pdf"); got != local {
		t.Errorf("copy holds %d bytes, want the %d local bytes", len(got), len(local))
	}
}

func TestResolve_ReturnsTheErrorOfStagingTheCopy(t *testing.T) {
	failed := errors.New("the host refuses the store")
	for name, fail := range map[string]func(vault *vaultStub){
		"read":   func(vault *vaultStub) { vault.readErr = failed },
		"write":  func(vault *vaultStub) { vault.writeErr = failed },
		"append": func(vault *vaultStub) { vault.appendErr = failed },
	} {
		t.Run(name, func(t *testing.T) {
			s := newSetup()
			s.vault.put(list, "eggs")
			fail(s.vault)
			var replaced int

			_, err := s.res.Execute(t.Context(), s.input(list, "bread", &replaced))

			if !errors.Is(err, failed) {
				t.Errorf("error = %v, want %v", err, failed)
			}
			s.assertKept(t, list, "eggs", replaced)
		})
	}
}

func TestResolve_ReturnsTheErrorOfLookingForTheCopy(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	s.vault.statErrs[listCopy] = host.ErrStale
	var replaced int

	outcome, err := s.res.Execute(t.Context(), s.input(list, "bread", &replaced))

	if !errors.Is(err, host.ErrStale) || outcome.Copy != "" || outcome.Applied != nil {
		t.Errorf("Execute() = (%+v, %v), want no outcome and %v", outcome, err, host.ErrStale)
	}
	if got, _ := s.vault.get(list); got != "eggs" || replaced != 0 {
		t.Errorf("note = %q after %d replacements, want the local eggs untouched", got, replaced)
	}
}

func TestResolve_TriesAHundredCopyNamesAndThenFails(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	s.vault.missingErr = host.ErrNotANote
	var replaced int

	_, err := s.res.Execute(t.Context(), s.input(list, "bread", &replaced))

	if !errors.Is(err, resolveconflict.ErrNoFreeName) {
		t.Errorf("error = %v, want %v", err, resolveconflict.ErrNoFreeName)
	}
	s.assertKept(t, list, "eggs", replaced)
	if len(s.vault.stats) != 100 || s.vault.stats[99] != "Shopping list (conflict 2026-11-23 100).md" {
		t.Errorf("tried %d names ending with %q, want the copies 1 to 100", len(s.vault.stats), s.vault.stats[len(s.vault.stats)-1])
	}
}

func TestResolve_SkipsACopyNameTruncatedToAnEndThatDoesNotSync(t *testing.T) {
	s := newSetup()
	folder := strings.Repeat(strings.Repeat("d", 98)+"/", 9) + strings.Repeat("d", 82)
	filePath := folder + "/a.tmpz"
	s.vault.put(filePath, "eggs")

	outcome, err := s.res.Execute(t.Context(), s.input(filePath, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if want := folder + "/ (conflict 2026-11-23 2).t"; outcome.Copy != want {
		t.Errorf("copy = %q, want %q", strings.TrimPrefix(outcome.Copy, folder), strings.TrimPrefix(want, folder))
	}
	if got, _ := s.vault.get(outcome.Copy); got != "eggs" {
		t.Errorf("copy = %q, want the local eggs", got)
	}
}

func TestResolve_KeepsTheConflictWhenTheBytesChangeWithTheSameStat(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	s.vault.change = func(read *host.ByteRange) { read.Content = []byte("milk") }
	s.vault.placeErr = host.ErrHashMismatch
	var replaced int

	_, err := s.res.Execute(t.Context(), s.input(list, "bread", &replaced))

	if !errors.Is(err, resolveconflict.ErrFileChanged) {
		t.Errorf("error = %v, want %v", err, resolveconflict.ErrFileChanged)
	}
	s.assertKept(t, list, "eggs", replaced)
}
