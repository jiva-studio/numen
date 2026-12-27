package markdown_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/markdown"
)

func vaultDir(t *testing.T) string {
	t.Helper()
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate this test file")
	}
	dir := filepath.Dir(self)
	for {
		candidate := filepath.Join(dir, "tests", "vault")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("fixture vault not found above " + filepath.Dir(self))
		}
		dir = parent
	}
}

func parseFile(t *testing.T, rel string) domain.Note {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(vaultDir(t), rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return markdown.Parse(domain.FileStat{Path: rel, Size: int64(len(raw))}, raw)
}

func TestFrontmatterIsCachedAsFound(t *testing.T) {
	n := parseFile(t, "notes/Entropy.md")

	if got := n.Frontmatter["status"]; got != "draft" {
		t.Errorf("status = %v, want draft", got)
	}
	// A key the application does not own must survive untouched: frontmatter is
	// shared with the user, not owned by us.
	if got := n.Frontmatter["custom-key-nobody-owns"]; got != "keep me verbatim" {
		t.Errorf("unknown key = %v, want it preserved verbatim", got)
	}
	if n.FrontmatterErr != "" {
		t.Errorf("unexpected frontmatter error: %s", n.FrontmatterErr)
	}
}

func TestTitlePreferenceOrder(t *testing.T) {
	if got := parseFile(t, "Thermodynamics.md").Title; got != "Thermodynamics" {
		t.Errorf("explicit title = %q", got)
	}
	if got := parseFile(t, "notes/Entropy.md").Title; got != "Entropy" {
		t.Errorf("title from the filename = %q", got)
	}
	if got := parseFile(t, "daily/2026-08-15.md").Title; got != "2026-08-15" {
		t.Errorf("title of a note with no frontmatter = %q", got)
	}
}

func TestTitleFallsBackToTheFilename(t *testing.T) {
	// What the user sees in a file manager, so it is never empty.
	n := markdown.Parse(domain.FileStat{Path: "notes/Some Note.md"}, []byte("no heading here\n"))
	if n.Title != "Some Note" {
		t.Errorf("title = %q, want the filename", n.Title)
	}
}

func TestHeadingsAreCollectedInOrder(t *testing.T) {
	n := parseFile(t, "Thermodynamics.md")
	var texts []string
	for _, h := range n.Headings {
		texts = append(texts, h.Text)
	}
	want := []string{"Thermodynamics", "First law", "Second law"}
	if !slices.Equal(texts, want) {
		t.Errorf("headings = %v, want %v", texts, want)
	}
	if n.Headings[0].Level != 1 || n.Headings[1].Level != 2 {
		t.Errorf("levels = %d, %d", n.Headings[0].Level, n.Headings[1].Level)
	}
	if !(n.Headings[0].Line < n.Headings[1].Line) {
		t.Error("positions are not in document order")
	}
}

func TestAHeadingCarriesTheByteItBeginsAt(t *testing.T) {
	// The offset addresses the body, and the frontmatter is not in the body. A
	// heading's line number is not its offset, so both are checked against the
	// bytes the parser passed.
	raw := []byte("---\ntitle: Cut\n---\nprose\n\n## First law\n\nmore prose\n\n### Second law\n")
	n := markdown.Parse(domain.FileStat{Path: "x.md", Size: int64(len(raw))}, raw)

	if len(n.Headings) != 2 {
		t.Fatalf("headings = %v", n.Headings)
	}
	for _, h := range n.Headings {
		want := strings.Repeat("#", h.Level) + " " + h.Text
		if h.Offset < 0 || h.Offset > len(n.Body) {
			t.Fatalf("%q begins at %d, and the body is %d bytes", h.Text, h.Offset, len(n.Body))
		}
		if !strings.HasPrefix(n.Body[h.Offset:], want) {
			t.Errorf("the body at %d is %q, want %q", h.Offset, shortenText(n.Body[h.Offset:]), want)
		}
		if h.Offset == h.Line {
			t.Errorf("%q begins at %d, which is its line number", h.Text, h.Offset)
		}
	}
}

func TestAHeadingInAFileSavedWithCRLFBeginsWhereItReturns(t *testing.T) {
	// A carriage return is a byte of the line and not of its text, so a heading
	// begins past every one of them.
	raw := []byte("# One\r\n\r\nprose\r\n\r\n## Two\r\n\r\nmore\r\n\r\n### Three\r\n")
	n := markdown.Parse(domain.FileStat{Path: "x.md", Size: int64(len(raw))}, raw)

	if len(n.Headings) != 3 {
		t.Fatalf("headings = %v", n.Headings)
	}
	for _, h := range n.Headings {
		want := strings.Repeat("#", h.Level) + " " + h.Text + "\r\n"
		if !strings.HasPrefix(n.Body[h.Offset:], want) {
			t.Errorf("the body at %d is %q, want %q", h.Offset, shortenText(n.Body[h.Offset:]), want)
		}
	}
}

func shortenText(s string) string {
	if len(s) > 20 {
		return s[:20]
	}
	return s
}

func TestFencedCodeIsNotParsedAsContent(t *testing.T) {
	n := parseFile(t, "edge/code-fence.md")
	for _, h := range n.Headings {
		if h.Text == "Not a heading" {
			t.Error("a heading inside a code fence was collected")
		}
	}
}

func TestBrokenFrontmatterIsReportedNotFatal(t *testing.T) {
	n := parseFile(t, "edge/broken-frontmatter.md")
	if n.FrontmatterErr == "" {
		t.Fatal("invalid YAML was accepted silently")
	}
	// The body is still readable text, so it is still indexed. Refusing the file
	// would hide it from the user.
	if n.Body == "" {
		t.Error("body was dropped along with the broken frontmatter")
	}
	if n.Title != "broken-frontmatter" {
		t.Errorf("title = %q, want the filename", n.Title)
	}
}

func TestCarriageReturnsDoNotLeakIntoParsedValues(t *testing.T) {
	n := parseFile(t, "edge/crlf.md")
	if n.Title != "CRLF" {
		t.Errorf("title = %q, want CRLF with no trailing carriage return", n.Title)
	}
	if len(n.Headings) != 1 || n.Headings[0].Text != "CRLF" {
		t.Errorf("headings = %v", n.Headings)
	}
}

func TestNonLatinTextSurvivesParsing(t *testing.T) {
	// The fixture vault keeps one note in another script deliberately, since a
	// vault is allowed to hold text that is not Latin.
	n := parseFile(t, "edge/unicode.md")
	for _, want := range []string{"энтропия", "熱力学"} {
		if !strings.Contains(n.Body, want) {
			t.Errorf("body lost %q", want)
		}
	}
}

func TestHorizontalRuleIsNotFrontmatter(t *testing.T) {
	raw := []byte("# Title\n\n---\n\nnot frontmatter\n")
	n := markdown.Parse(domain.FileStat{Path: "x.md"}, raw)
	if n.Frontmatter != nil {
		t.Errorf("a rule mid-document was read as frontmatter: %v", n.Frontmatter)
	}
	if n.Title != "x" {
		t.Errorf("title = %q", n.Title)
	}
}

func TestUnterminatedFrontmatterPreservesTheFileAlone(t *testing.T) {
	raw := []byte("---\ntitle: x\n\nbody with no closing delimiter\n")
	n := markdown.Parse(domain.FileStat{Path: "x.md"}, raw)
	if n.Frontmatter != nil {
		t.Error("an unterminated block was treated as frontmatter")
	}
	if n.Body != string(raw) {
		t.Error("body was truncated")
	}
}

func TestEmptyFileIsANote(t *testing.T) {
	n := markdown.Parse(domain.FileStat{Path: "empty.md"}, nil)
	if n.Title != "empty" {
		t.Errorf("title = %q", n.Title)
	}
	if len(n.Headings) != 0 {
		t.Errorf("empty file produced %v", n.Headings)
	}
}

func TestParseDoesNotOpenAFenceOnInlineCode(t *testing.T) {
	n := markdown.Parse(domain.FileStat{Path: "Entropy.md"}, []byte("```code``` here\n# H\n[[B]]\n"))
	if len(n.Headings) != 1 || len(n.Links) != 1 {
		t.Errorf("an inline code span opened a fence: headings %v, links %v, want one of each", n.Headings, n.Links)
	}
}

func TestParseIndexesNoLinkInsideALongerFence(t *testing.T) {
	cases := map[string]string{
		"backticks": "````md\n```\n[[Inside]]\n```\n````\n[[Outside]]\n",
		"tildes":    "~~~~md\n~~~\n[[Inside]]\n~~~\n~~~~\n[[Outside]]\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			n := markdown.Parse(domain.FileStat{Path: "Entropy.md"}, []byte(body))
			var targets []string
			for _, l := range n.Links {
				targets = append(targets, l.Target.Value)
			}
			if !slices.Equal(targets, []string{"Outside"}) {
				t.Errorf("a shorter inner fence closed the example: links %v, want [Outside]", targets)
			}
		})
	}
}

func TestParseIndexesNoLinkInsideAFenceOfAListItem(t *testing.T) {
	cases := map[string]string{
		"spaces":         "- Example:\n\n    ```\n    [[Inside]]\n    ```\n\n[[Outside]]\n",
		"nested tabs":    "- Recipes\n\t- Example:\n\t\t```\n\t\t[[Inside]]\n\t\t```\n[[Outside]]\n",
		"numbered item":  "1.  Example:\n\n     ~~~\n     [[Inside]]\n     ~~~\n[[Outside]]\n",
		"parent item":    "- Outer\n  - Inner\n\n  Outer paragraph\n\n    ```\n    [[Inside]]\n    ```\n[[Outside]]\n",
		"compact nested": "- - Example:\n\n      ```\n      [[Inside]]\n      ```\n[[Outside]]\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			n := markdown.Parse(domain.FileStat{Path: "Entropy.md"}, []byte(body))
			var targets []string
			for _, l := range n.Links {
				targets = append(targets, l.Target.Value)
			}
			if !slices.Equal(targets, []string{"Outside"}) {
				t.Errorf("the fence of a list item was read as prose: links %v, want [Outside]", targets)
			}
		})
	}
}

func TestParseReadsAFourSpaceFenceOutsideAListAsProse(t *testing.T) {
	n := markdown.Parse(domain.FileStat{Path: "Entropy.md"}, []byte("Intro\n\n    ```\n[[Outside]]\n"))
	if len(n.Links) != 1 {
		t.Errorf("an indented code line opened a fence: links %v, want [[Outside]]", n.Links)
	}
}

func TestParseReadsTheFirstHeadingOfANoteThatStartsWithAByteOrderMark(t *testing.T) {
	n := markdown.Parse(domain.FileStat{Path: "a.md"}, []byte("\xef\xbb\xbf# Title\n"))

	if len(n.Headings) != 1 || n.Headings[0].Text != "Title" {
		t.Errorf("headings = %+v, want one heading Title: the byte order mark stays in the body before #", n.Headings)
	}
}

func TestParseKeepsAHashThatEndsTheHeadingText(t *testing.T) {
	n := markdown.Parse(domain.FileStat{Path: "a.md"}, []byte("# C#\n## Notes ##\n"))

	got := make([]string, 0, len(n.Headings))
	for _, h := range n.Headings {
		got = append(got, h.Text)
	}
	if want := []string{"C#", "Notes"}; !slices.Equal(got, want) {
		t.Errorf("headings = %q, want %q: a # with no blank before it is text, not a closing sequence", got, want)
	}
}

func TestTheParsedBodyIsTheEndOfTheFileWithItsLineEndings(t *testing.T) {
	raw := []byte("---\r\nid: 01J8F3K2M9QRSTVWXYZ012\r\n---\r\n# Entropy\r\n\r\nA measure of disorder.\r\n")
	n := markdown.Parse(domain.FileStat{Path: "Entropy.md", Size: int64(len(raw))}, raw)

	if want := "# Entropy\r\n\r\nA measure of disorder.\r\n"; n.Body != want {
		t.Errorf("body = %q, want %q", n.Body, want)
	}
}

func TestTextBeforeADelimiterIsTheBody(t *testing.T) {
	if got := markdown.Parse(domain.FileStat{}, []byte("not-delim\n---\n")).Body; got != "not-delim\n---\n" {
		t.Errorf("body = %q", got)
	}
}
