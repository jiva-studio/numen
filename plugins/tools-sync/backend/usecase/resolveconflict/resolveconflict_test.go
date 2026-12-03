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
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/resolveconflict"
)

const (
	vaultID   domain.VaultID = "Copy"
	list      string         = "Shopping list.md"
	listCopy  string         = "Shopping list (conflict 2026-11-23).md"
	listCopy2 string         = "Shopping list (conflict 2026-11-23 2).md"
	pdf       string         = "Papers/Report.pdf"
)

type setup struct {
	root *hosttest.Vault
	host ports.Host
	res  *resolveconflict.ResolveConflict
}

func newSetup(t *testing.T) *setup {
	t.Helper()
	root := hosttest.New(string(vaultID))
	h := synctest.Host{Root: root}
	return &setup{
		root: root, host: h,
		res: resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: h}),
	}
}

func (s *setup) input(t *testing.T, path, headText string, replaced *int) ports.ConflictInput {
	t.Helper()
	stat, err := s.host.GetFiles(vaultID).StatFile(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	return ports.ConflictInput{
		Vault: vaultID, Path: path, Local: ports.FileSide{Hash: stat.Hash, Stat: stat},
		Head: ports.HeadSide{
			Hash: note.Hash([]byte(headText)), Size: int64(len(headText)),
			Replace: func(ctx context.Context, baseline domain.FileStat) error {
				*replaced++
				_, err := s.host.GetFiles(vaultID).Write(ctx, path, []byte(headText), baseline)
				return err
			},
		},
		Day: synctest.GetStart(),
	}
}

func (s *setup) text(path string) (string, bool) { return s.root.ReadContent(path) }

func TestResolve_WritesTheHeadOverTheNoteAndKeepsTheLocalTextInACopy(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	var replaced int

	outcome, err := s.res.Execute(t.Context(), s.input(t, list, "bread", &replaced))

	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.text(list); got != "bread" {
		t.Errorf("note = %q, want the head bread", got)
	}
	if got, ok := s.text(listCopy); !ok || got != "eggs" {
		t.Errorf("copy = %q (there: %v), want the local text eggs", got, ok)
	}
	if outcome.Copy != listCopy || !slices.Contains(outcome.Applied, list) || !slices.Contains(outcome.Applied, listCopy) {
		t.Errorf("outcome = %+v, want the copy and the paths of both files written", outcome)
	}
}

func TestResolve_KeepsTheLocalTextInAnotherCopyWhenTheNoteHasTheNameOfTheCopy(t *testing.T) {
	s := newSetup(t)
	named := strings.Repeat("a", 230) + " (conflict 2026-11-23).md"
	s.root.WriteFile(named, "eggs")
	var replaced int

	outcome, err := s.res.Execute(t.Context(), s.input(t, named, "bread", &replaced))

	if err != nil {
		t.Fatal(err)
	}
	if outcome.Copy == named {
		t.Fatalf("copy = the note itself %q, want another file", outcome.Copy)
	}
	if got, _ := s.text(outcome.Copy); got != "eggs" {
		t.Errorf("copy = %q, want the local text eggs", got)
	}
	if got, _ := s.text(named); got != "bread" {
		t.Errorf("note = %q, want the head bread", got)
	}
}

func TestResolve_WritesTheCopyBeforeTheHeadReplacesTheNote(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	in := s.input(t, list, "bread", new(int))
	replace := in.Head.Replace
	var copyBefore string
	in.Head.Replace = func(ctx context.Context, baseline domain.FileStat) error {
		copyBefore, _ = s.text(listCopy)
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
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	in := s.input(t, list, "bread", new(int))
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
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	s.root.RefuseWriting(listCopy, host.ErrStale)
	var replaced int

	_, err := s.res.Execute(t.Context(), s.input(t, list, "bread", &replaced))

	if err == nil {
		t.Fatal("Resolve = nil, want the error of the copy")
	}
	if got, _ := s.text(list); got != "eggs" || replaced != 0 {
		t.Errorf("note = %q after %d replacements, want the local text kept and the head not written", got, replaced)
	}
}

func TestResolve_NumbersTheCopyWhenTheNameIsTakenByOtherText(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	s.root.WriteFile(listCopy, "milk")

	outcome, err := s.res.Execute(t.Context(), s.input(t, list, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.text(listCopy); got != "milk" {
		t.Errorf("first copy = %q, want milk untouched", got)
	}
	if got, _ := s.text(listCopy2); got != "eggs" || outcome.Copy != listCopy2 {
		t.Errorf("second copy = %q at %q, want eggs at %q", got, outcome.Copy, listCopy2)
	}
}

func TestResolve_ReusesACopyOfTheSameTextAfterACrash(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	s.root.WriteFile(listCopy, "eggs")

	outcome, err := s.res.Execute(t.Context(), s.input(t, list, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.text(listCopy2); ok {
		t.Error("a second copy of the same text was made")
	}
	if got, _ := s.text(list); got != "bread" || outcome.Copy != listCopy {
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
			s := newSetup(t)
			s.root.WriteFile(file.path, "edited here \x89\x00\xff")

			outcome, err := s.res.Execute(t.Context(), s.input(t, file.path, "edited there", new(int)))

			if err != nil {
				t.Fatal(err)
			}
			if got, _ := s.text(file.path); got != "edited there" {
				t.Errorf("file = %q, want the head", got)
			}
			if got, ok := s.text(file.copy); !ok || got != "edited here \x89\x00\xff" {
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
			s := newSetup(t)
			s.root.WriteFile(file.path, "first local")
			if _, err := s.res.Execute(t.Context(), s.input(t, file.path, "first head", new(int))); err != nil {
				t.Fatal(err)
			}
			s.root.WriteFile(file.path, "second local")

			outcome, err := s.res.Execute(t.Context(), s.input(t, file.path, "second head", new(int)))

			if err != nil {
				t.Fatal(err)
			}
			if got, _ := s.text(file.copy); got != "first local" {
				t.Errorf("first copy = %q, want first local untouched", got)
			}
			if got, _ := s.text(file.copy2); got != "second local" || outcome.Copy != file.copy2 {
				t.Errorf("second copy = %q at %q, want second local at %q", got, outcome.Copy, file.copy2)
			}
		})
	}
}

func TestResolve_ReusesTheCopyOfAFileWithTheSameBytes(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(pdf, "edited here")
	s.root.WriteFile("Papers/Report (conflict 2026-11-23).pdf", "edited here")

	outcome, err := s.res.Execute(t.Context(), s.input(t, pdf, "edited there", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.text("Papers/Report (conflict 2026-11-23 2).pdf"); ok {
		t.Error("a second copy of the same bytes was made")
	}
	if got, _ := s.text(pdf); got != "edited there" || outcome.Copy != "Papers/Report (conflict 2026-11-23).pdf" {
		t.Errorf("file = %q with the copy %q, want the head and the copy that exists", got, outcome.Copy)
	}
}

func TestResolve_ReplacesAFileWithTheBaselineOfTheLocalStat(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(pdf, "edited here")
	in := s.input(t, pdf, "edited there", new(int))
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
	s := newSetup(t)
	s.root.WriteFile(pdf, "edited here")
	in := s.input(t, pdf, "edited there", new(int))
	refused := errors.New("the host refuses the file")
	in.Head.Replace = func(context.Context, domain.FileStat) error { return refused }

	_, err := s.res.Execute(t.Context(), in)

	if !errors.Is(err, refused) {
		t.Errorf("error = %v, want the error of the head", err)
	}
	if got, _ := s.text(pdf); got != "edited here" {
		t.Errorf("file = %q, want the local bytes", got)
	}
}

func TestResolve_NamesTheCopyOfANoteInAFolderInItsFolder(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile("Daily/Monday.md", "tea")

	outcome, err := s.res.Execute(t.Context(), s.input(t, "Daily/Monday.md", "rice", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if want := "Daily/Monday (conflict 2026-11-23).md"; outcome.Copy != want {
		t.Errorf("copy = %q, want %q", outcome.Copy, want)
	}
}

func TestResolve_UsesTheDayOfTheInput(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	in := s.input(t, list, "bread", new(int))
	in.Day = time.Date(2027, time.January, 5, 8, 0, 0, 0, time.UTC)

	outcome, err := s.res.Execute(t.Context(), in)

	if err != nil {
		t.Fatal(err)
	}
	if want := "Shopping list (conflict 2027-01-05).md"; outcome.Copy != want {
		t.Errorf("copy = %q, want %q", outcome.Copy, want)
	}
}
