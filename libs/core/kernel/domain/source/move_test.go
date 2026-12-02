package source_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func note(path, id string, size int64, hash string) source.FileKey {
	return source.FileKey{Path: path, Kind: domain.KindNote, ID: id, Size: size, Hash: hash}
}

func file(path string, size int64, hash string) source.FileKey {
	return source.FileKey{Path: path, Kind: domain.KindFile, Size: size, Hash: hash}
}

func TestMatchMovesPairsAnEditedNoteByItsIdentifier(t *testing.T) {
	vanished := []source.FileKey{note("physics/Entropy.md", "01JENTROPY", 120, "h-old")}
	added := []source.FileKey{note("science/Entropy.md", "01JENTROPY", 180, "h-new")}

	got := source.MatchMoves(vanished, added)
	want := []source.Move{{From: "physics/Entropy.md", To: "science/Entropy.md", IsEdited: true}}
	if !slices.Equal(got, want) {
		t.Errorf("moves %v, want %v", got, want)
	}
}

func TestMatchMovesPairsAFileBySizeAndHash(t *testing.T) {
	vanished := []source.FileKey{note("Inbox/Lecture.md", "", 64, "h-lecture"), file("talks/a.pdf", 900, "h-pdf")}
	added := []source.FileKey{file("archive/a.pdf", 900, "h-pdf"), note("Lectures/Lecture.md", "", 64, "h-lecture")}

	got := source.MatchMoves(vanished, added)
	want := []source.Move{
		{From: "Inbox/Lecture.md", To: "Lectures/Lecture.md"},
		{From: "talks/a.pdf", To: "archive/a.pdf"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("moves %v, want %v", got, want)
	}
}

func TestMatchMovesPairsNoFileByASharedHash(t *testing.T) {
	cases := map[string]struct{ vanished, added []source.FileKey }{
		"two vanished": {
			vanished: []source.FileKey{file("a.pdf", 10, "h"), file("b.pdf", 10, "h")},
			added:    []source.FileKey{file("c.pdf", 10, "h")},
		},
		"two added": {
			vanished: []source.FileKey{file("a.pdf", 10, "h")},
			added:    []source.FileKey{file("c.pdf", 10, "h"), file("d.pdf", 10, "h")},
		},
	}
	for name, c := range cases {
		if got := source.MatchMoves(c.vanished, c.added); len(got) != 0 {
			t.Errorf("%s: moves %v, want none", name, got)
		}
	}
}

func TestMatchMovesPairsNoNoteByASharedIdentifier(t *testing.T) {
	vanished := []source.FileKey{note("a.md", "01JCOPY", 10, "h-a"), note("b.md", "01JCOPY", 20, "h-b")}
	added := []source.FileKey{note("c.md", "01JCOPY", 30, "h-c")}

	if got := source.MatchMoves(vanished, added); len(got) != 0 {
		t.Errorf("moves %v, want none", got)
	}
}

func TestMatchMovesPairsNoEditedNoteWithoutIdentifier(t *testing.T) {
	vanished := []source.FileKey{note("Inbox/Draft.md", "", 40, "h-before")}
	added := []source.FileKey{note("Notes/Draft.md", "", 52, "h-after")}

	if got := source.MatchMoves(vanished, added); len(got) != 0 {
		t.Errorf("moves %v, want none", got)
	}
}

func TestMatchMovesPairsNoNoteWithAFileOfTheSameBytes(t *testing.T) {
	vanished := []source.FileKey{note("Readme.md", "", 10, "h")}
	added := []source.FileKey{file("Readme.txt", 10, "h")}

	if got := source.MatchMoves(vanished, added); len(got) != 0 {
		t.Errorf("moves %v, want none", got)
	}
}

func TestMatchMovesPairsNoFileWithoutHash(t *testing.T) {
	vanished := []source.FileKey{file("a.pdf", 10, "")}
	added := []source.FileKey{file("b.pdf", 10, "")}

	if got := source.MatchMoves(vanished, added); len(got) != 0 {
		t.Errorf("moves %v, want none", got)
	}
}

func TestMatchMovesMarksANoteMatchedByIdentifierAsEditedWhenOnlyItsBytesDiffer(t *testing.T) {
	vanished := []source.FileKey{note("physics/Entropy.md", "01JENTROPY", 120, "h-old")}
	added := []source.FileKey{note("science/Entropy.md", "01JENTROPY", 120, "h-new")}

	got := source.MatchMoves(vanished, added)
	want := []source.Move{{From: "physics/Entropy.md", To: "science/Entropy.md", IsEdited: true}}
	if !slices.Equal(got, want) {
		t.Errorf("moves %v, want %v", got, want)
	}
}

func TestMatchMovesMarksANoteMatchedByIdentifierAsEditedWhenItsOldHashIsUnknown(t *testing.T) {
	vanished := []source.FileKey{note("physics/Entropy.md", "01JENTROPY", 120, "")}
	added := []source.FileKey{note("science/Entropy.md", "01JENTROPY", 120, "h-new")}

	got := source.MatchMoves(vanished, added)
	want := []source.Move{{From: "physics/Entropy.md", To: "science/Entropy.md", IsEdited: true}}
	if !slices.Equal(got, want) {
		t.Errorf("moves %v, want %v", got, want)
	}
}
