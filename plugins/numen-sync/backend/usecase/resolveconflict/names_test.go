package resolveconflict_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/resolveconflict"
)

func TestResolve_NumbersTheCopyWhenTheHostHasNoStatOfTheNameOfTheCopy(t *testing.T) {
	for name, statErr := range map[string]error{
		"a folder":                             host.ErrIsFolder,
		"a file listed without its content":    host.ErrFileAbsent,
		"a path that the vault does not serve": host.ErrNotANote,
	} {
		t.Run(name, func(t *testing.T) {
			s := newSetup()
			s.vault.put(list, "eggs")
			s.vault.statErrs[listCopy] = statErr

			outcome, err := s.res.Execute(t.Context(), s.input(list, "bread", new(int)))

			if err != nil {
				t.Fatal(err)
			}
			if got, _ := s.vault.get(listCopy2); got != "eggs" || outcome.Copy != listCopy2 {
				t.Errorf("copy = %q at %q, want eggs at %q", got, outcome.Copy, listCopy2)
			}
			if _, isThere := s.vault.get(listCopy); isThere {
				t.Errorf("a copy was placed at %q", listCopy)
			}
			if got, _ := s.vault.get(list); got != "bread" {
				t.Errorf("note = %q, want the head bread", got)
			}
		})
	}
}

func TestResolve_KeepsTheConflictForAFolderNearThePathLimit(t *testing.T) {
	s := newSetup()
	folder := strings.Repeat(strings.Repeat("d", 98)+"/", 10)
	filePath := folder + "a.md"
	s.vault.put(filePath, "eggs")
	var replaced int

	_, err := s.res.Execute(t.Context(), s.input(filePath, "bread", &replaced))

	if err == nil {
		t.Fatal("err = nil, want the conflict kept")
	}
	if !errors.Is(err, resolveconflict.ErrNoRoom) {
		t.Errorf("error = %v, want %v", err, resolveconflict.ErrNoRoom)
	}
	if got, _ := s.vault.get(filePath); got != "eggs" || replaced != 0 {
		t.Errorf("note = %q after %d replaces, want the local eggs untouched", got, replaced)
	}
}

func TestResolve_KeepsTheCopyOfALongPathSyncable(t *testing.T) {
	s := newSetup()
	folder := strings.Repeat(strings.Repeat("d", 98)+"/", 9) + strings.Repeat("d", 40)
	filePath := folder + "/" + strings.Repeat("a", 990-len(folder)-len("/.md")) + ".md"
	s.vault.put(filePath, "eggs")

	outcome, err := s.res.Execute(t.Context(), s.input(filePath, "bread", new(int)))

	if err != nil {
		t.Fatal(err)
	}
	if !note.IsSyncable(outcome.Copy) || !strings.HasPrefix(outcome.Copy, folder+"/") {
		t.Errorf("copy = %q of %d bytes, want a syncable path in the folder of the note", outcome.Copy, len(outcome.Copy))
	}
	if got, _ := s.vault.get(outcome.Copy); got != "eggs" {
		t.Errorf("copy = %q, want the local eggs", got)
	}
}
