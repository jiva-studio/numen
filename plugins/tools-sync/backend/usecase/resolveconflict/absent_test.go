package resolveconflict_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
)

func TestResolve_NumbersTheCopyWhenTheNameIsListedWithoutItsContent(t *testing.T) {
	s := newSetup(t)
	s.root.WriteFile(list, "eggs")
	absent := host.AbsentFile{Path: listCopy, Size: 4, ModTime: time.Unix(0, 0), Hash: note.Hash([]byte("milk"))}
	if err := s.root.PutAbsentFiles(t.Context(), []host.AbsentFile{absent}); err != nil {
		t.Fatal(err)
	}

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
