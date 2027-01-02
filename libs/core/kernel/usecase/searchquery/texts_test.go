package searchquery

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func TestListTextPathsListsEachPathOnceAndOnlyNotesOfTheDocuments(t *testing.T) {
	t.Parallel()
	candidates := []domain.SearchResult{
		{Path: "a.md", VersionID: ""},
		{Path: "a.md", VersionID: "v2"},
		{Path: "b.pdf", VersionID: "v1"},
	}
	documents := []searchquery.Document{
		{Path: "a.md", SourceKind: domain.KindNote},
		{Path: "c.md", SourceKind: domain.KindNote},
		{Path: "d.pdf", SourceKind: domain.KindFile},
	}

	paths, versions := listTextPaths(candidates, documents)
	wantPaths := []string{"a.md", "b.pdf", "c.md"}
	if !slices.Equal(paths, wantPaths) {
		t.Fatalf("paths = %v, want %v", paths, wantPaths)
	}
	if versions["a.md"] != "" || versions["b.pdf"] != "v1" || versions["c.md"] != "" {
		t.Fatalf("versions = %v", versions)
	}
	if _, found := versions["d.pdf"]; found {
		t.Fatalf("versions has d.pdf, which is no note")
	}
}

func TestReadTextReadsTheFileOfANote(t *testing.T) {
	t.Parallel()
	got, err := readText(t.Context(), func(_ context.Context, _ string) ([]byte, error) {
		return []byte("hello"), nil
	}, nil, "a.md", "")
	if err != nil || !got.isRead || got.prose != "hello" || got.version != nil {
		t.Fatalf("readText = (%+v, %v)", got, err)
	}
}

func TestReadTextReadsNothingFromAFileThatIsNoNote(t *testing.T) {
	t.Parallel()
	for _, reason := range []error{fs.ErrNotExist, edit.ErrNotANote} {
		got, err := readText(t.Context(), func(_ context.Context, _ string) ([]byte, error) {
			return nil, reason
		}, nil, "missing.md", "")
		if err != nil || got.isRead {
			t.Errorf("readText after %v = (%+v, %v)", reason, got, err)
		}
	}
}

func TestReadTextReturnsTheErrorOfANote(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	if _, err := readText(t.Context(), func(_ context.Context, _ string) ([]byte, error) {
		return nil, boom
	}, nil, "a.md", ""); !errors.Is(err, boom) {
		t.Fatalf("readText = %v, want boom", err)
	}
}

func TestReadTextReadsTheVersionOfAFile(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	texts := &stubVaultTexts{
		docs: map[string]domain.VersionText{"doc.pdf@v1": {Text: "extracted"}},
		errs: map[string]error{"doc.pdf@err": boom},
	}

	got, err := readText(t.Context(), nil, texts, "doc.pdf", "v1")
	if err != nil || !got.isRead || got.prose != "extracted" || got.version == nil || got.version.Text != "extracted" {
		t.Errorf("readText = (%+v, %v)", got, err)
	}
	got, err = readText(t.Context(), nil, texts, "doc.pdf", "missing")
	if err != nil || got.isRead {
		t.Errorf("readText of a missing version = (%+v, %v)", got, err)
	}
	if _, err := readText(t.Context(), nil, texts, "doc.pdf", "err"); !errors.Is(err, boom) {
		t.Errorf("readText = %v, want boom", err)
	}
	got, err = readText(t.Context(), nil, nil, "doc.pdf", "v1")
	if err != nil || got.isRead {
		t.Errorf("readText without stored texts = (%+v, %v)", got, err)
	}
}

func TestReadTextsOfNoPathOpensNoVault(t *testing.T) {
	t.Parallel()
	readers := &stubVaultReaders{}
	out, err := textReader{readers: readers}.readTexts(t.Context(), nil, nil)
	if err != nil || out == nil || len(out) != 0 || readers.opened != 0 {
		t.Fatalf("readTexts = (%v, %v) after %d openings", out, err, readers.opened)
	}
}

func TestReadTextsReturnsTheErrorOfAReader(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	for name, c := range map[string]struct {
		reader textReader
		path   string
		text   string
	}{
		"the vault does not open": {textReader{readers: &stubVaultReaders{err: boom}}, "a.md", ""},
		"the texts do not open": {
			textReader{readers: &stubVaultReaders{reader: &stubVaultReader{}}, texts: &stubTextReaders{err: boom}}, "a.md", "",
		},
		"the note cannot be read": {
			textReader{readers: &stubVaultReaders{reader: &stubVaultReader{errs: map[string]error{"bad.md": boom}}}}, "bad.md", "bad.md",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := c.reader.readTexts(t.Context(), []domain.SearchResult{{Path: c.path}}, nil)
			if !errors.Is(err, boom) || !strings.Contains(err.Error(), c.text) {
				t.Errorf("readTexts = %v, want boom with %q", err, c.text)
			}
		})
	}
}

func TestReadTextsStopsWhenTheSearchIsCanceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	reader := textReader{
		readers: &stubVaultReaders{reader: &stubVaultReader{files: map[string][]byte{"a.md": []byte("x")}}},
	}
	if _, err := reader.readTexts(ctx, []domain.SearchResult{{Path: "a.md"}}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("readTexts = %v, want context.Canceled", err)
	}
}

func TestReadTextsReadsNotesAndVersions(t *testing.T) {
	t.Parallel()
	reader := textReader{
		readers: &stubVaultReaders{reader: &stubVaultReader{files: map[string][]byte{"a.md": []byte("note")}}},
		texts:   &stubTextReaders{texts: &stubVaultTexts{docs: map[string]domain.VersionText{"b.pdf@v1": {Text: "pdf"}}}},
	}
	out, err := reader.readTexts(t.Context(), []domain.SearchResult{{Path: "a.md"}, {Path: "b.pdf", VersionID: "v1"}}, nil)
	if err != nil || out["a.md"].prose != "note" || out["b.pdf"].prose != "pdf" {
		t.Fatalf("readTexts = (%+v, %v)", out, err)
	}
}

func TestGetSpanStaysWithinTheText(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		start, length int
		want          string
	}{
		{-1, 3, ""},
		{6, 1, ""},
		{2, 0, ""},
		{2, -3, ""},
		{4, 10, "ef"},
		{1, 3, "bcd"},
		{0, 1, "a"},
	} {
		if got := getSpan("abcdef", c.start, c.length); got != c.want {
			t.Errorf("getSpan(%d, %d) = %q, want %q", c.start, c.length, got, c.want)
		}
	}
}

func TestGetExcerptNeverSplitsARune(t *testing.T) {
	t.Parallel()
	exact := strings.Repeat("a", searchquery.MaxExcerptBytes)
	if got := getExcerpt(exact, 0, len(exact)); got != exact {
		t.Errorf("an excerpt of the largest size has %d bytes, want %d", len(got), len(exact))
	}
	prefix := strings.Repeat("a", searchquery.MaxExcerptBytes-1)
	text := prefix + "я" + "tail"
	if got := getExcerpt(text, 0, len(text)); !utf8.ValidString(got) || got != prefix {
		t.Errorf("getExcerpt = %q (%d bytes), want %d bytes", got, len(got), len(prefix))
	}
}

func TestGetProseStartSkipsTheFrontmatter(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text, want string
	}{
		{"plain text\nline 2", "plain text\nline 2"},
		{"---", "---"},
		{"---\nkey: val\n", "---\nkey: val\n"},
		{"---\ntitle: Hi\n---\nbody\nline2", "body\nline2"},
		{"\ufeff---\r\nkey: 1\r\n---\r\nprose", "prose"},
		{"---\nkey: 1\n---", ""},
		{"---\n\n---\nbody", "body"},
		{"title\n---\nbody", "title\n---\nbody"},
	} {
		if got := c.text[getProseStart(c.text):]; got != c.want {
			t.Errorf("the prose of %q = %q, want %q", c.text, got, c.want)
		}
	}
}

func TestGetLineCountsTheLinesOfTheProse(t *testing.T) {
	t.Parallel()
	text := "---\ntitle: Hi\n---\nbody\nline2"
	for _, c := range []struct{ offset, want int }{
		{5, 0},
		{len("---\ntitle: Hi\n---\n"), 0},
		{len(text) - len("line2"), 1},
		{9999, 1},
	} {
		if got := getLine(text, c.offset); got != c.want {
			t.Errorf("getLine(%d) = %d, want %d", c.offset, got, c.want)
		}
	}
}
