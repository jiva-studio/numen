package domain

import (
	"errors"
	"testing"
)

func TestCheckPathRefusesNamesNoFileCanHave(t *testing.T) {
	for _, path := range []string{
		"note:dd.md", "a/note:dd.md", `a\b.md`, "star*.md", "what?.md", `quote".md`,
		"<in>.md", "a|b.md", "dd.md ", "dd.", "folder /dd.md", "folder./dd.md",
		"./note:dd.md", "../dd.",
	} {
		if err := CheckPath(path); !errors.Is(err, ErrInvalidName) {
			t.Errorf("CheckPath(%q) = %v, want ErrInvalidName", path, err)
		}
	}
}

func TestCheckPathKeepsOrdinaryPaths(t *testing.T) {
	for _, path := range []string{
		"dd.md", "Books/x.md", "notes/Мысли о приливе.md", "two words.md", ".hidden/a.md", "./a.md", "a/../b.md", "a/#tag.md", "",
	} {
		if err := CheckPath(path); err != nil {
			t.Errorf("CheckPath(%q) = %v, want nil", path, err)
		}
	}
}

func TestTruncateAtRuneBoundary(t *testing.T) {
	for _, c := range []struct {
		text string
		size int
		want string
	}{
		{"short", 10, "short"},
		{"exact", 5, "exact"},
		{"aś", 2, "a"},
		{"\x80\x80", 1, ""},
	} {
		if got := truncateAtRuneBoundary(c.text, c.size); got != c.want {
			t.Errorf("truncateAtRuneBoundary(%q, %d) = %q, want %q", c.text, c.size, got, c.want)
		}
	}
}
