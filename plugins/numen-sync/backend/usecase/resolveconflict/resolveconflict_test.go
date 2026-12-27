package resolveconflict_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/resolveconflict"
)

const (
	vaultID   domain.VaultID = "Copy"
	list      string         = "Shopping list.md"
	listCopy  string         = "Shopping list (conflict 2026-11-23).md"
	listCopy2 string         = "Shopping list (conflict 2026-11-23 2).md"
	pdf       string         = "Papers/Report.pdf"
)

type setup struct {
	vault *vaultStub
	res   *resolveconflict.ResolveConflict
}

func newSetup() *setup {
	vault := newVaultStub()
	return &setup{vault: vault, res: resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: vault})}
}

func (s *setup) input(path, headText string, replaced *int) ports.ConflictInput {
	content, _ := s.vault.get(path)
	stat := getStat(path, content)
	return ports.ConflictInput{
		Vault: vaultID, Path: path, Local: ports.FileSide{Hash: stat.Hash, Stat: stat},
		Head: ports.HeadSide{
			Hash: note.Hash([]byte(headText)), Size: int64(len(headText)),
			Replace: func(context.Context, domain.FileStat) error {
				*replaced++
				s.vault.put(path, headText)
				return nil
			},
		},
		Day: time.Date(2026, time.November, 23, 12, 0, 0, 0, time.UTC),
	}
}

func TestResolve_WritesTheHeadOverTheNoteAndKeepsTheLocalTextInACopy(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	var replaced int

	outcome, err := s.res.Execute(t.Context(), s.input(list, "bread", &replaced))

	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.vault.get(list); got != "bread" {
		t.Errorf("note = %q, want the head bread", got)
	}
	if got, ok := s.vault.get(listCopy); !ok || got != "eggs" {
		t.Errorf("copy = %q (there: %v), want the local text eggs", got, ok)
	}
	if outcome.Copy != listCopy || !slices.Contains(outcome.Applied, list) || !slices.Contains(outcome.Applied, listCopy) {
		t.Errorf("outcome = %+v, want the copy and the paths of both files written", outcome)
	}
}

func TestResolve_PlacesTheCopyWithTheHashOfTheLocalFileAndNoBaseline(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")

	if _, err := s.res.Execute(t.Context(), s.input(list, "bread", new(int))); err != nil {
		t.Fatal(err)
	}

	// Without a baseline the host writes over no file that came to the path after the use case looked at it.
	if want := []placement{{path: listCopy, hash: note.Hash([]byte("eggs")), baseline: nil}}; !slices.Equal(s.vault.places, want) {
		t.Errorf("placed %+v, want %+v", s.vault.places, want)
	}
}

func TestResolve_KeepsTheLocalTextInAnotherCopyWhenTheNoteHasTheNameOfTheCopy(t *testing.T) {
	s := newSetup()
	named := strings.Repeat("a", 230) + " (conflict 2026-11-23).md"
	s.vault.put(named, "eggs")
	var replaced int

	outcome, err := s.res.Execute(t.Context(), s.input(named, "bread", &replaced))

	if err != nil {
		t.Fatal(err)
	}
	if outcome.Copy == named {
		t.Fatalf("copy = the note itself %q, want another file", outcome.Copy)
	}
	if got, _ := s.vault.get(outcome.Copy); got != "eggs" {
		t.Errorf("copy = %q, want the local text eggs", got)
	}
	if got, _ := s.vault.get(named); got != "bread" {
		t.Errorf("note = %q, want the head bread", got)
	}
}

func TestResolve_WritesTheCopyBeforeTheHeadReplacesTheNote(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	in := s.input(list, "bread", new(int))
	replace := in.Head.Replace
	var copyBefore string
	in.Head.Replace = func(ctx context.Context, baseline domain.FileStat) error {
		copyBefore, _ = s.vault.get(listCopy)
		return replace(ctx, baseline)
	}

	if _, err := s.res.Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}

	if copyBefore != "eggs" {
		t.Errorf("copy when the head replaced the note = %q, want the local text already kept", copyBefore)
	}
}

func TestResolve_ReplacesTheNoteWithTheBaselineOfTheLocalStat(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	in := s.input(list, "bread", new(int))
	var baseline domain.FileStat
	replace := in.Head.Replace
	in.Head.Replace = func(ctx context.Context, got domain.FileStat) error {
		baseline = got
		return replace(ctx, got)
	}

	if _, err := s.res.Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}

	if baseline != in.Local.Stat {
		t.Errorf("baseline = %+v, want the stat of the local note %+v", baseline, in.Local.Stat)
	}
}

func TestResolve_FailsWhenTheCopyCannotBeCreated(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	s.vault.placeErr = host.ErrStale
	var replaced int

	_, err := s.res.Execute(t.Context(), s.input(list, "bread", &replaced))

	if !errors.Is(err, host.ErrStale) {
		t.Errorf("error = %v, want %v", err, host.ErrStale)
	}
	s.assertKept(t, list, "eggs", replaced)
}

func TestResolve_NumbersTheCopyWhenTheNameIsTakenByOtherText(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	s.vault.put(listCopy, "milk")

	outcome, err := s.res.Execute(t.Context(), s.input(list, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.vault.get(listCopy); got != "milk" {
		t.Errorf("first copy = %q, want milk untouched", got)
	}
	if got, _ := s.vault.get(listCopy2); got != "eggs" || outcome.Copy != listCopy2 {
		t.Errorf("second copy = %q at %q, want eggs at %q", got, outcome.Copy, listCopy2)
	}
}

func TestResolve_ReusesACopyOfTheSameTextAfterACrash(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	s.vault.put(listCopy, "eggs")

	outcome, err := s.res.Execute(t.Context(), s.input(list, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.vault.get(listCopy2); ok {
		t.Error("a second copy of the same text was made")
	}
	if len(s.vault.places) != 0 {
		t.Errorf("placed %+v, want the copy that exists used as it is", s.vault.places)
	}
	if got, _ := s.vault.get(list); got != "bread" || outcome.Copy != listCopy {
		t.Errorf("note = %q with the copy %q, want the head and the copy that exists", got, outcome.Copy)
	}
}

func getOtherFiles() []struct{ path, copy, copy2 string } {
	return []struct{ path, copy, copy2 string }{
		{"Docs/todo.txt", "Docs/todo (conflict 2026-11-23).txt", "Docs/todo (conflict 2026-11-23 2).txt"},
		{"Data/table.json", "Data/table (conflict 2026-11-23).json", "Data/table (conflict 2026-11-23 2).json"},
		{pdf, "Papers/Report (conflict 2026-11-23).pdf", "Papers/Report (conflict 2026-11-23 2).pdf"},
		{"Images/logo.png", "Images/logo (conflict 2026-11-23).png", "Images/logo (conflict 2026-11-23 2).png"},
	}
}

func TestResolve_WritesTheHeadOverAFileThatIsNotANoteAndKeepsTheLocalBytesInACopy(t *testing.T) {
	for _, file := range getOtherFiles() {
		t.Run(file.path, func(t *testing.T) {
			s := newSetup()
			s.vault.put(file.path, "edited here \x89\x00\xff")

			outcome, err := s.res.Execute(t.Context(), s.input(file.path, "edited there", new(int)))

			if err != nil {
				t.Fatal(err)
			}
			if got, _ := s.vault.get(file.path); got != "edited there" {
				t.Errorf("file = %q, want the head", got)
			}
			if got, ok := s.vault.get(file.copy); !ok || got != "edited here \x89\x00\xff" {
				t.Errorf("copy = %q (there: %v), want the local bytes", got, ok)
			}
			if outcome.Copy != file.copy || !slices.Equal(outcome.Applied, []string{file.path, file.copy}) {
				t.Errorf("outcome = %+v, want the copy and the paths of both files written", outcome)
			}
		})
	}
}

func TestResolve_NumbersTheCopyOfAFileThatIsNotANoteOnASecondConflictTheSameDay(t *testing.T) {
	for _, file := range getOtherFiles() {
		t.Run(file.path, func(t *testing.T) {
			s := newSetup()
			s.vault.put(file.path, "first local")
			if _, err := s.res.Execute(t.Context(), s.input(file.path, "first head", new(int))); err != nil {
				t.Fatal(err)
			}
			s.vault.put(file.path, "second local")

			outcome, err := s.res.Execute(t.Context(), s.input(file.path, "second head", new(int)))

			if err != nil {
				t.Fatal(err)
			}
			if got, _ := s.vault.get(file.copy); got != "first local" {
				t.Errorf("first copy = %q, want first local untouched", got)
			}
			if got, _ := s.vault.get(file.copy2); got != "second local" || outcome.Copy != file.copy2 {
				t.Errorf("second copy = %q at %q, want second local at %q", got, outcome.Copy, file.copy2)
			}
		})
	}
}

func TestResolve_ReusesTheCopyOfAFileWithTheSameBytes(t *testing.T) {
	s := newSetup()
	s.vault.put(pdf, "edited here")
	s.vault.put("Papers/Report (conflict 2026-11-23).pdf", "edited here")

	outcome, err := s.res.Execute(t.Context(), s.input(pdf, "edited there", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.vault.get("Papers/Report (conflict 2026-11-23 2).pdf"); ok {
		t.Error("a second copy of the same bytes was made")
	}
	if len(s.vault.places) != 0 {
		t.Errorf("placed %+v, want the copy that exists used as it is", s.vault.places)
	}
	if got, _ := s.vault.get(pdf); got != "edited there" || outcome.Copy != "Papers/Report (conflict 2026-11-23).pdf" {
		t.Errorf("file = %q with the copy %q, want the head and the copy that exists", got, outcome.Copy)
	}
}

func TestResolve_ReplacesAFileWithTheBaselineOfTheLocalStat(t *testing.T) {
	s := newSetup()
	s.vault.put(pdf, "edited here")
	in := s.input(pdf, "edited there", new(int))
	var baseline domain.FileStat
	in.Head.Replace = func(_ context.Context, got domain.FileStat) error {
		baseline = got
		return nil
	}

	if _, err := s.res.Execute(t.Context(), in); err != nil {
		t.Fatal(err)
	}

	if baseline != in.Local.Stat {
		t.Errorf("baseline = %+v, want the stat of the local file %+v", baseline, in.Local.Stat)
	}
}

func TestResolve_ReturnsTheErrorOfTheHeadAndKeepsTheLocalFileOfAnotherKind(t *testing.T) {
	s := newSetup()
	s.vault.put(pdf, "edited here")
	in := s.input(pdf, "edited there", new(int))
	refused := errors.New("the host refuses the file")
	in.Head.Replace = func(context.Context, domain.FileStat) error { return refused }

	_, err := s.res.Execute(t.Context(), in)

	if !errors.Is(err, refused) {
		t.Errorf("error = %v, want the error of the head", err)
	}
	if got, _ := s.vault.get(pdf); got != "edited here" {
		t.Errorf("file = %q, want the local bytes", got)
	}
}

func TestResolve_NamesTheCopyOfANoteInAFolderInItsFolder(t *testing.T) {
	s := newSetup()
	s.vault.put("Daily/Monday.md", "tea")

	outcome, err := s.res.Execute(t.Context(), s.input("Daily/Monday.md", "rice", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if want := "Daily/Monday (conflict 2026-11-23).md"; outcome.Copy != want {
		t.Errorf("copy = %q, want %q", outcome.Copy, want)
	}
}

func TestResolve_UsesTheDayOfTheInput(t *testing.T) {
	s := newSetup()
	s.vault.put(list, "eggs")
	in := s.input(list, "bread", new(int))
	in.Day = time.Date(2027, time.January, 5, 8, 0, 0, 0, time.UTC)

	outcome, err := s.res.Execute(t.Context(), in)

	if err != nil {
		t.Fatal(err)
	}
	if want := "Shopping list (conflict 2027-01-05).md"; outcome.Copy != want {
		t.Errorf("copy = %q, want %q", outcome.Copy, want)
	}
}
