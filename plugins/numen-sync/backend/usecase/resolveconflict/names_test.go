package resolveconflict_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/resolveconflict"
)

func TestResolve_NumbersTheCopyWhenAFolderHasTheNameOfTheCopy(t *testing.T) {
	root := hosttest.CreateOnDisk(t, string(vaultID), map[string]string{list: "eggs", listCopy + "/Milk.md": "milk"})
	s := &setup{root: root, host: synctest.Host{Root: root}}
	s.res = resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: s.host})

	outcome, err := s.res.Execute(t.Context(), s.input(t, list, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.text(listCopy2); got != "eggs" || outcome.Copy != listCopy2 {
		t.Errorf("copy = %q at %q, want eggs at %q", got, outcome.Copy, listCopy2)
	}
	if got, _ := s.text(list); got != "bread" {
		t.Errorf("note = %q, want the head bread", got)
	}
}

func TestResolve_NumbersTheCopyWhenTheNameIsNotANote(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	s.root.Refuse(listCopy, host.ErrNotANote)

	outcome, err := s.res.Execute(t.Context(), s.input(t, list, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.text(listCopy2); got != "eggs" || outcome.Copy != listCopy2 {
		t.Errorf("copy = %q at %q, want eggs at %q", got, outcome.Copy, listCopy2)
	}
}

// refusingHost answers that no copy name is a note, as a host whose ignore rule matches every copy does.
type refusingHost struct {
	ports.Host
	note string
}

func (h refusingHost) GetFiles(id domain.VaultID) ports.Files {
	return refusingFiles{Files: h.Host.GetFiles(id), note: h.note}
}

type refusingFiles struct {
	ports.Files
	note string
}

func (f refusingFiles) StatFile(ctx context.Context, path string) (domain.FileStat, error) {
	if path != f.note {
		return domain.FileStat{}, host.ErrNotANote
	}
	return f.Files.StatFile(ctx, path)
}

func TestResolve_KeepsTheConflictWhenNoCopyNameIsFree(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	var replaced int
	in := s.input(t, list, "bread", &replaced)
	res := resolveconflict.NewResolveConflict(resolveconflict.Deps{Host: refusingHost{Host: s.host, note: list}})

	_, err := res.Execute(t.Context(), in)

	if err == nil {
		t.Fatal("err = nil, want an error that ends the search")
	}
	if got, _ := s.text(list); got != "eggs" || replaced != 0 {
		t.Errorf("note = %q after %d replaces, want the local eggs untouched", got, replaced)
	}
}

func TestResolve_KeepsTheConflictForAFolderNearThePathLimit(t *testing.T) {
	s := newSetup(t)
	folder := strings.Repeat(strings.Repeat("d", 98)+"/", 10)
	filePath := folder + "a.md"
	s.root.WriteFile(filePath, "eggs")
	var replaced int

	_, err := s.res.Execute(t.Context(), s.input(t, filePath, "bread", &replaced))

	if err == nil {
		t.Fatal("err = nil, want the conflict kept")
	}
	if !errors.Is(err, resolveconflict.ErrNoRoom) {
		t.Errorf("error = %v, want %v", err, resolveconflict.ErrNoRoom)
	}
	if got, _ := s.text(filePath); got != "eggs" || replaced != 0 {
		t.Errorf("note = %q after %d replaces, want the local eggs untouched", got, replaced)
	}
}

func TestResolve_KeepsTheCopyOfALongPathSyncable(t *testing.T) {
	s := newSetup(t)
	folder := strings.Repeat(strings.Repeat("d", 98)+"/", 9) + strings.Repeat("d", 40)
	filePath := folder + "/" + strings.Repeat("a", 990-len(folder)-len("/.md")) + ".md"
	s.root.WriteFile(filePath, "eggs")

	outcome, err := s.res.Execute(t.Context(), s.input(t, filePath, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if !note.IsSyncable(outcome.Copy) || !strings.HasPrefix(outcome.Copy, folder+"/") {
		t.Errorf("copy = %q of %d bytes, want a syncable path in the folder of the note", outcome.Copy, len(outcome.Copy))
	}
	if got, _ := s.text(outcome.Copy); got != "eggs" {
		t.Errorf("copy = %q, want the local eggs", got)
	}
}
