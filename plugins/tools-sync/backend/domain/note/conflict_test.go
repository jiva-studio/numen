package note_test

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
)

func day() time.Time { return time.Date(2026, time.November, 23, 23, 30, 0, 0, time.UTC) }

func TestGetConflictCopyPath_NamesTheCopyAfterTheNoteAndTheDay(t *testing.T) {
	got, _ := note.GetConflictCopyPath("Shopping list.md", day(), 1)

	if want := "Shopping list (conflict 2026-11-23).md"; got != want {
		t.Errorf("copy path = %q, want %q", got, want)
	}
}

func TestGetConflictCopyPath_KeepsTheFolderOfTheNote(t *testing.T) {
	got, _ := note.GetConflictCopyPath("Food/Daily/Monday.md", day(), 1)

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
		if got, _ := note.GetConflictCopyPath("Shopping list.md", day(), number); got != want {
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
		if got, _ := note.GetConflictCopyPath(path, day(), 1); got != want {
			t.Errorf("copy path of %q = %q, want %q", path, got, want)
		}
	}
}

func TestGetConflictCopyPath_ReturnsNormalFormC(t *testing.T) {
	decomposed := "Café.md"

	got, _ := note.GetConflictCopyPath(decomposed, day(), 1)

	if want := "Café (conflict 2026-11-23).md"; got != want {
		t.Errorf("copy path = %q, want the composed form %q", got, want)
	}
}

func TestGetConflictCopyPath_UsesTheDayOfTheTimeItIsGiven(t *testing.T) {
	zone := time.FixedZone("east", 5*60*60)
	late := time.Date(2026, time.November, 23, 22, 0, 0, 0, zone)

	got, _ := note.GetConflictCopyPath("Shopping list.md", late, 1)

	if want := "Shopping list (conflict 2026-11-23).md"; got != want {
		t.Errorf("copy path = %q, want the day in the zone of the time", got)
	}
}

func TestIsCaseClash(t *testing.T) {
	cases := []struct {
		name string
		a, b string
		want bool
	}{
		{"names that differ in case", "Papers/Report.pdf", "Papers/report.pdf", true},
		{"names that differ in composition", "Café.md", "Café.md", false},
		{"names that differ in case and composition", "CafÉ.md", "Café.md", true},
		{"equal names", "Papers/Report.pdf", "Papers/Report.pdf", false},
		{"other names", "Papers/Report.pdf", "Papers/Plan.pdf", false},
		{"names of other folders", "Papers/Report.pdf", "papers2/Report.pdf", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := note.IsCaseClash(c.a, c.b); got != c.want {
				t.Errorf("IsCaseClash(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
			}
		})
	}
}

func TestGetConflictCopyPath_KeepsTheNameWithinTheLimitOfASegment(t *testing.T) {
	for _, number := range []int{1, 2, 12} {
		got, _ := note.GetConflictCopyPath("Food/"+strings.Repeat("a", 252)+".md", day(), number)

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
		got, _ := note.GetConflictCopyPath(stem+".md", day(), 1)

		if len(got) > 255 || !utf8.ValidString(got) {
			t.Errorf("copy name of %d bytes, valid %v, want at most 255 bytes and valid UTF-8", len(got), utf8.ValidString(got))
		}
	}
}

func TestGetConflictCopyPath_KeepsAShortNameWhole(t *testing.T) {
	stem := strings.Repeat("я", 100)

	got, _ := note.GetConflictCopyPath(stem+".md", day(), 1)

	if want := stem + " (conflict 2026-11-23).md"; got != want {
		t.Errorf("copy path = %q, want %q", got, want)
	}
}

func TestGetConflictCopyPath_TruncatesAnExtensionLongerThanTheLimitAndKeepsTheDay(t *testing.T) {
	for _, ext := range []string{"." + strings.Repeat("x", 253), "." + strings.Repeat("я", 126), "." + strings.Repeat("x", 300)} {
		for _, number := range []int{1, 12} {
			got, _ := note.GetConflictCopyPath("Food/a"+ext, day(), number)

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
				got, ok := note.GetConflictCopyPath(folder+"/"+stem+".md", day(), number)

				if !ok || len(got) > 1000 || !note.IsSyncable(got) || !utf8.ValidString(got) {
					t.Errorf("copy %d of a %d-byte path has %d bytes, made %v, syncable %v, want a syncable path of at most 1000 bytes",
						number, size, len(got), ok, note.IsSyncable(got))
				}
				if !strings.HasPrefix(got, folder+"/") || !strings.HasSuffix(got, ".md") || !strings.Contains(got, " (conflict 2026-11-23") {
					t.Errorf("copy %d of a %d-byte path = %q, want the folder, the day and the extension kept", number, size, got)
				}
			}
		}
	}
}

func TestGetConflictCopyPath_ReportsNoCopyWhenTheFolderLeavesNoRoomForTheDay(t *testing.T) {
	folder := strings.Repeat("d", 990)

	got, ok := note.GetConflictCopyPath(folder+"/a.md", day(), 1)

	if ok {
		t.Errorf("copy path = %q of %d bytes, want no copy for a folder that leaves no room for the day", got, len(got))
	}
}
