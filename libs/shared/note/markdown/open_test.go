package markdown_test

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/markdown"
)

// TestANoteWithNoFrontmatterIsWrittenTo. Three dashes below the first line are
// a rule in the prose. The whole file is body, and a write applies to it.
func TestANoteWithNoFrontmatterIsSavedTo(t *testing.T) {
	raw := "# Title\n\n---\n\nnot frontmatter\n"

	d, err := markdown.Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if d.Body() != raw {
		t.Fatalf("the body opened as %q", d.Body())
	}
	if err := d.ReplaceBody(0, len("# Title"), "# Another"); err != nil {
		t.Fatalf("splice: %v", err)
	}
	if got, want := string(d.Bytes()), "# Another\n\n---\n\nnot frontmatter\n"; got != want {
		t.Errorf("wrote %q, want %q", got, want)
	}
}

// TestASpliceOutsideTheBodyIsRefused. Bounds that name no run of the prose are
// answered with an error.
func TestASpliceOutsideTheBodyIsRefused(t *testing.T) {
	d, err := markdown.Open([]byte("---\nid: 01J\n---\nbody\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	for _, one := range []struct {
		name       string
		start, end int
	}{
		{"beginning before the body", -1, 2},
		{"ending before it begins", 3, 1},
		{"reaching one byte past the end", 0, len("body\n") + 1},
	} {
		if err := d.ReplaceBody(one.start, one.end, "x"); err == nil {
			t.Errorf("%s: %d:%d was allowed", one.name, one.start, one.end)
		}
	}
}

// TestANoteMadeHereEndsWithALineEnding. What the user starts a note with is
// theirs, and the file it is saved in ends the way a text file ends.
func TestANoteMadeHereEndsWithALineEnding(t *testing.T) {
	for _, body := range []string{"# Note", "# Note\n", ""} {
		if got := string(markdown.Create("01J", body)); !strings.HasSuffix(got, "\n") {
			t.Errorf("a note started with %q was made as %q", body, got)
		}
	}
}

// TestOpenSplitsTheProseFromTheFrontmatterAndSaveRestoresTheFrontmatter. The
// prose of each shape is what the editor shows, and a save changes the prose
// alone.
func TestOpenSplitsTheProseFromTheFrontmatterAndSaveRestoresTheFrontmatter(t *testing.T) {
	for name, tc := range map[string]struct {
		frontmatter string
		prose       string
		saved       string
	}{
		"an empty body":                      {"---\nid: 01J8\n---\n", "", "tail\n"},
		"an unfinished wikilink":             {"---\nid: 01J8\n---\n", "[[B\n", "[[B tail\n"},
		"several keys":                       {"---\nid: 01J8\ntags: [alpha, beta]\nsource: Test\n---\n", "Body line\n", "Body line tail\n"},
		"CRLF line ends":                     {"---\r\nid: 01J8\r\n---\r\n", "Body line\r\n", "Body line tail\r\n"},
		"an id only and prose":               {"---\nid: 01J8\n---\n", "Prose under the id.\n", "Prose under the id. tail\n"},
		"a new note typed into before prose": {"---\nid: 01J8\n---\n", "", "[[B\n"},
	} {
		t.Run(name, func(t *testing.T) {
			d, err := markdown.Open([]byte(tc.frontmatter + tc.prose))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			if d.Body() != tc.prose {
				t.Fatalf("the prose opened as %q, want %q", d.Body(), tc.prose)
			}
			if err := d.SetBody(strings.TrimRight(tc.saved, "\r\n")); err != nil {
				t.Fatalf("set body: %v", err)
			}
			if got, want := string(d.Bytes()), tc.frontmatter+tc.saved; got != want {
				t.Errorf("saved %q, want %q", got, want)
			}
		})
	}
}

func TestIsFrontmatterStart(t *testing.T) {
	for text, want := range map[string]bool{
		"---\nid: x\n---\nMine.\n":   true,
		"---\r\nid: x\r\n---\r\n":    true,
		"\ufeff---\nid: x\n---\n":    true,
		"---":                        false,
		"--- a line\n":               false,
		"----\n":                     false,
		"Mine.\n---\nid: x\n---\n":   false,
		"\n---\nid: x\n---\nMine.\n": false,
		"":                           false,
	} {
		if got := markdown.IsFrontmatterStart(text); got != want {
			t.Errorf("IsFrontmatterStart(%q) = %v, want %v", text, got, want)
		}
	}
}
