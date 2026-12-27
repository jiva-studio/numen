package domain_test

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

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

func getConflictDay() time.Time { return time.Date(2026, time.November, 23, 23, 30, 0, 0, time.UTC) }

func TestGetConflictCopyPath_NamesTheCopyAfterTheNoteAndTheDay(t *testing.T) {
	got, _ := domain.GetConflictCopyPath("Shopping list.md", getConflictDay(), 1)

	if want := "Shopping list (conflict 2026-11-23).md"; got != want {
		t.Errorf("copy path = %q, want %q", got, want)
	}
}

func TestGetConflictCopyPath_KeepsTheFolderOfTheNote(t *testing.T) {
	got, _ := domain.GetConflictCopyPath("Food/Daily/Monday.md", getConflictDay(), 1)

	if want := "Food/Daily/Monday (conflict 2026-11-23).md"; got != want {
		t.Errorf("copy path = %q, want %q", got, want)
	}
}

func TestGetConflictCopyPath_AddsTheNumberAfterTheDayFromTheSecondName(t *testing.T) {
	cases := map[int]string{
		2: "Shopping list (conflict 2026-11-23 2).md",
		3: "Shopping list (conflict 2026-11-23 3).md",
	}
	for number, want := range cases {
		if got, _ := domain.GetConflictCopyPath("Shopping list.md", getConflictDay(), number); got != want {
			t.Errorf("copy path %d = %q, want %q", number, got, want)
		}
	}
}

func TestGetConflictCopyPath_KeepsTheExtensionOfTheFile(t *testing.T) {
	for path, want := range map[string]string{
		"Shopping list.MD":  "Shopping list (conflict 2026-11-23).MD",
		"Papers/Report.pdf": "Papers/Report (conflict 2026-11-23).pdf",
		"Data/a.tar.gz":     "Data/a.tar (conflict 2026-11-23).gz",
		"Notes/README":      "Notes/README (conflict 2026-11-23)",
	} {
		if got, _ := domain.GetConflictCopyPath(path, getConflictDay(), 1); got != want {
			t.Errorf("copy path of %q = %q, want %q", path, got, want)
		}
	}
}

func TestGetConflictCopyPath_ReturnsNormalFormC(t *testing.T) {
	decomposed := "Café.md"

	got, _ := domain.GetConflictCopyPath(decomposed, getConflictDay(), 1)

	if want := "Café (conflict 2026-11-23).md"; got != want {
		t.Errorf("copy path = %q, want the composed form %q", got, want)
	}
}

func TestGetConflictCopyPath_UsesTheDayOfTheTimeItIsGiven(t *testing.T) {
	zone := time.FixedZone("east", 5*60*60)
	late := time.Date(2026, time.November, 23, 22, 0, 0, 0, zone)

	got, _ := domain.GetConflictCopyPath("Shopping list.md", late, 1)

	if want := "Shopping list (conflict 2026-11-23).md"; got != want {
		t.Errorf("copy path = %q, want the day in the zone of the time", got)
	}
}

func TestGetConflictCopyPath_KeepsTheNameWithinTheLimitOfASegment(t *testing.T) {
	for _, number := range []int{1, 2, 12} {
		got, _ := domain.GetConflictCopyPath("Food/"+strings.Repeat("a", 252)+".md", getConflictDay(), number)

		name := strings.TrimPrefix(got, "Food/")
		if len(name) > 255 {
			t.Errorf("copy name %d has %d bytes, want at most 255", number, len(name))
		}
		if !strings.HasSuffix(name, ".md") || !strings.Contains(name, " (conflict 2026-11-23") {
			t.Errorf("copy name %d = %q, want the day and the extension kept", number, name)
		}
	}
}

func TestGetConflictCopyPath_KeepsEveryRuneWhole(t *testing.T) {
	for _, stem := range []string{strings.Repeat("я", 126), "a" + strings.Repeat("я", 126), strings.Repeat("😀", 63)} {
		got, _ := domain.GetConflictCopyPath(stem+".md", getConflictDay(), 1)

		if len(got) > 255 || !utf8.ValidString(got) {
			t.Errorf("copy name of %d bytes, valid %v, want at most 255 bytes and valid UTF-8", len(got), utf8.ValidString(got))
		}
	}
}

func TestGetConflictCopyPath_KeepsAShortNameWhole(t *testing.T) {
	stem := strings.Repeat("я", 100)

	got, _ := domain.GetConflictCopyPath(stem+".md", getConflictDay(), 1)

	if want := stem + " (conflict 2026-11-23).md"; got != want {
		t.Errorf("copy path = %q, want %q", got, want)
	}
}

func TestGetConflictCopyPath_TruncatesAnExtensionLongerThanTheLimitAndKeepsTheDay(t *testing.T) {
	for _, ext := range []string{"." + strings.Repeat("x", 253), "." + strings.Repeat("я", 126), "." + strings.Repeat("x", 300)} {
		for _, number := range []int{1, 12} {
			got, _ := domain.GetConflictCopyPath("Food/a"+ext, getConflictDay(), number)

			name := strings.TrimPrefix(got, "Food/")
			if len(name) > 255 || !utf8.ValidString(name) {
				t.Errorf("copy name of %d bytes, valid %v, want at most 255 bytes and valid UTF-8", len(name), utf8.ValidString(name))
			}
			if !strings.Contains(name, " (conflict 2026-11-23") {
				t.Errorf("copy name %q, want the day kept", name)
			}
		}
	}
}

func TestGetConflictCopyPath_KeepsThePathWithinTheLimitOfASyncedPath(t *testing.T) {
	folder := strings.Repeat(strings.Repeat("d", 99)+"/", 8) + strings.Repeat("d", 99)
	for _, size := range []int{978, 979, 1000} {
		room := size - len(folder+"/.md")
		for _, stem := range []string{strings.Repeat("a", room), strings.Repeat("я", room/2) + strings.Repeat("a", room%2)} {
			for _, number := range []int{1, 12} {
				got, ok := domain.GetConflictCopyPath(folder+"/"+stem+".md", getConflictDay(), number)

				if !ok || len(got) > 1000 || !utf8.ValidString(got) {
					t.Errorf("copy %d of a %d-byte path has %d bytes, made %v, want valid UTF-8 of at most 1000 bytes", number, size, len(got), ok)
				}
				if !strings.HasPrefix(got, folder+"/") || !strings.HasSuffix(got, ".md") || !strings.Contains(got, " (conflict 2026-11-23") {
					t.Errorf("copy %d of a %d-byte path = %q, want the folder, the day and the extension kept", number, size, got)
				}
			}
		}
	}
}

func TestGetConflictCopyPath_ReportsNoCopyForAFolderNearThePathLimit(t *testing.T) {
	folder := strings.Repeat("d", 990)

	got, ok := domain.GetConflictCopyPath(folder+"/a.md", getConflictDay(), 1)

	if ok {
		t.Errorf("copy path = %q of %d bytes, want no copy for a folder that leaves no room for the day", got, len(got))
	}
}

func TestGetConflictCopyPath_KeepsEveryMarkOfTheNoteAndAddsOne(t *testing.T) {
	marks := " (conflict 2026-11-20) (conflict 2026-11-21 12)"
	for _, length := range []int{1, 150, 204, 205, 206, 240} {
		for _, letter := range []string{"a", "я"} {
			filePath := "Food/a" + strings.Repeat(letter, length/len(letter)) + marks + ".md"
			for _, number := range []int{1, 2, 100} {
				got, ok := domain.GetConflictCopyPath(filePath, getConflictDay(), number)

				if !ok || domain.CountConflictMarks(got) != domain.CountConflictMarks(filePath)+1 {
					t.Errorf("copy %d of %q = %q, made %v, want one mark more than the note", number, filePath, got, ok)
				}
				if !strings.Contains(got, marks+" (conflict 2026-11-23") {
					t.Errorf("copy %d of %q = %q, want the marks of the note kept", number, filePath, got)
				}
				if name := strings.TrimPrefix(got, "Food/"); len(name) > 255 || !utf8.ValidString(name) {
					t.Errorf("copy %d has a name of %d bytes, want valid UTF-8 of at most 255 bytes", number, len(name))
				}
			}
		}
	}
}

func TestGetConflictCopyPath_ReportsNoCopyWhenTheMarksLeaveNoRoom(t *testing.T) {
	filePath := "a" + strings.Repeat(" (conflict 2026-11-20)", 11) + ".md"

	got, ok := domain.GetConflictCopyPath(filePath, getConflictDay(), 1)

	if ok {
		t.Errorf("copy path = %q, want no copy for a name with no room for another mark", got)
	}
}
