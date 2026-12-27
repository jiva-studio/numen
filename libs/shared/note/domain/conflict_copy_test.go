package domain_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestCountConflictMarksReadsTheEndOfTheFileName(t *testing.T) {
	cases := []struct {
		path string
		want int
	}{
		{"Shopping list.md", 0},
		{"Shopping list (conflict 2026-12-27).md", 1},
		{"Shopping list (conflict 2026-12-27 2).md", 1},
		{"Shopping list (conflict 2026-12-27 12).md", 1},
		{"Food/Shopping list (conflict 2026-12-27).md", 1},
		{"Food (conflict 2026-12-27)/Shopping list.md", 0},
		{"Shopping list (conflict 2026-12-27) (conflict 2026-12-28 2).md", 2},
		{"Shopping list (conflict 2026-12-27) milk.md", 0},
		{"Shopping list (conflict 2026-12-27) milk (conflict 2026-12-28).md", 1},
		{"Shopping list(conflict 2026-12-27).md", 0},
		{"Shopping list (conflict).md", 0},
		{"Shopping list (conflict yesterday).md", 0},
		{"Shopping list (conflict 2026-12-27 two).md", 0},
	}
	for _, one := range cases {
		if got := domain.CountConflictMarks(one.path); got != one.want {
			t.Errorf("%q has %d conflict marks, want %d", one.path, got, one.want)
		}
	}
}
