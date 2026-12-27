package hosttest_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
)

func TestMoveNotesReportsEachPathInOrder(t *testing.T) {
	v := hosttest.New("Physics")
	v.WriteFile("a.md", "a")
	v.WriteFile("b.md", "b")
	v.WriteFile("archive/b.md", "taken")

	got, err := v.MoveNotes(t.Context(), []string{"a.md", "gone.md", "b.md"}, "archive")
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 3 {
		t.Fatalf("got %d moves, want 3", len(got))
	}
	if got[0].Err != nil || got[0].Move.To != "archive/a.md" || !got[0].Move.IsMoved {
		t.Errorf("got %+v", got[0])
	}
	if !errors.Is(got[1].Err, host.ErrNotExist) || got[1].Move.From != "gone.md" || got[1].Move.IsMoved {
		t.Errorf("got %+v", got[1])
	}
	if !errors.Is(got[2].Err, host.ErrAlreadyExists) || got[2].Move.From != "b.md" {
		t.Errorf("got %+v", got[2])
	}
	if content, _ := v.ReadContent("archive/a.md"); content != "a" {
		t.Errorf("got %q", content)
	}
}

func TestRemoveNotesMovesTheNoteToTheTrashAndReportsDanglingLinks(t *testing.T) {
	v := hosttest.New("Physics")
	v.WriteFile("Entropy.md", "heat")
	v.WriteFile("Notes.md", "see [[Entropy]]")
	v.WriteFile("folder/inner.md", "x")

	got, err := v.RemoveNotes(t.Context(), []string{"Entropy.md", "folder", "gone.md"})
	if err != nil {
		t.Fatal(err)
	}

	if got[0].Err != nil || got[0].TrashPath != ".trash/Entropy.md" || !slices.Equal(got[0].BrokenLinks, []string{"Notes.md"}) {
		t.Errorf("got %+v", got[0])
	}
	if !errors.Is(got[1].Err, host.ErrNotANote) {
		t.Errorf("got %+v", got[1])
	}
	if !errors.Is(got[2].Err, host.ErrNotExist) {
		t.Errorf("got %+v", got[2])
	}
	if content, _ := v.ReadContent(".trash/Entropy.md"); content != "heat" {
		t.Errorf("got %q in the trash", content)
	}
	if _, isThere := v.ReadContent("Entropy.md"); isThere {
		t.Error("the removed note is still there")
	}
}
