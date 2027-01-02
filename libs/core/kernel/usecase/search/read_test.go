package search

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	textdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/text"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/textport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// fakeVault is a vault held in memory, safe to read from several goroutines, whose Read counts every call it gets
// and the order they came in, so a test can see how many times a source was
// decoded and in what order.
type fakeVault struct {
	mu      sync.Mutex
	content map[string]string
	calls   map[string]int
	order   []string
}

func (f *fakeVault) WalkFiles(context.Context, func(domain.FileStat) error) error { return nil }

func (f *fakeVault) List(context.Context, string) ([]domain.Entry, error) { return nil, nil }

func (f *fakeVault) Open(context.Context, string) (io.ReadSeekCloser, error) {
	return nil, errors.New("not read a part at a time by this fixture")
}

func (f *fakeVault) StatFile(_ context.Context, path string) (domain.FileStat, error) {
	if _, target := f.content[path]; !target {
		return domain.FileStat{}, fs.ErrNotExist
	}
	return domain.FileStat{Path: path, Kind: domain.KindNote}, nil
}

func (f *fakeVault) Read(_ context.Context, path string) ([]byte, error) {
	f.mu.Lock()
	f.calls[path]++
	f.order = append(f.order, path)
	f.mu.Unlock()
	raw, target := f.content[path]
	if !target {
		return nil, fs.ErrNotExist
	}
	return []byte(raw), nil
}

// fakeVaultReaders opens the single fakeVault it holds, for any requested vault.
type fakeVaultReaders struct{ reader *fakeVault }

func (f fakeVaultReaders) Open(domain.Vault) (vaultport.VaultReader, error) { return f.reader, nil }

func proseOf(source string, lines int) string {
	var b strings.Builder
	for i := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(source)
	}
	return b.String()
}

func TestReadFillsEveryResultOfASourceScatteredThroughFound(t *testing.T) {
	// A ranking scatters one source's search results across the result list, so a
	// source that appeared first can appear again after several others have been
	// read. Every search result must still return the text and line named by its
	// own offsets, whichever sources are adjacent to it in `found`.
	ctx := t.Context()
	vault := &fakeVault{content: map[string]string{}, calls: map[string]int{}}
	sources := []string{"a.md", "b.md", "c.md", "d.md", "e.md"}
	for _, s := range sources {
		vault.content[s] = proseOf(s, 10)
	}

	u := Search{readers: fakeVaultReaders{reader: vault}, texts: noTextReaders{}}

	// "a.md" is first and last; the four other sources lie between its two
	// search results, so it is read once and requested again only from the result of
	// that one read.
	found := []domain.SearchResult{
		{ChunkID: "1", Path: "a.md", Start: 0, Length: len("a.md")},
		{ChunkID: "2", Path: "b.md", Start: 0, Length: len("b.md")},
		{ChunkID: "3", Path: "c.md", Start: 0, Length: len("c.md")},
		{ChunkID: "4", Path: "d.md", Start: 0, Length: len("d.md")},
		{ChunkID: "5", Path: "e.md", Start: 0, Length: len("e.md")},
		// The second search result of "a.md" opens on its sixth line.
		{ChunkID: "6", Path: "a.md", Start: 5 * (len("a.md") + 1), Length: len("a.md")},
	}

	out, err := u.read(ctx, domain.Vault{ID: "v"}, found)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != len(found) {
		t.Fatalf("%d passages came back, want %d", len(out), len(found))
	}

	for i, p := range out {
		if p.ChunkID != found[i].ChunkID {
			t.Fatalf("passage %d is %s, want the output in found's own order: %+v", i, p.ChunkID, out)
		}
		if p.Text != p.Path {
			t.Errorf("%s came back with text %q, want its own name", p.ChunkID, p.Text)
		}
	}
	if out[0].MatchLine != 0 {
		t.Errorf("the first passage of a.md is on line %d, want 0", out[0].MatchLine)
	}
	if out[5].MatchLine != 5 {
		t.Errorf("the second passage of a.md is on line %d, want 5", out[5].MatchLine)
	}

	// The whole point of grouping by source: a.md's prose is decoded once, not
	// once per search result that names it, so nothing here ever holds more than one
	// source's decoded text at a time.
	for _, s := range sources {
		if vault.calls[s] != 1 {
			t.Errorf("%s was read %d times, want exactly 1", s, vault.calls[s])
		}
	}
	if vault.calls["a.md"] != 1 {
		t.Errorf("a.md was read %d times despite two scattered passages, want 1", vault.calls["a.md"])
	}

	// The reads of one source are consecutive, which shows one decode per source:
	// the text is read once and used before the next source is read.
	if got := vault.order; len(got) != len(sources) {
		t.Errorf("the vault was opened %d times for %d distinct sources: %v", len(got), len(sources), got)
	}
}

func TestReadDropsAResultOfASourceTheVaultNoLongerContains(t *testing.T) {
	ctx := t.Context()
	vault := &fakeVault{content: map[string]string{"here.md": "here.md"}, calls: map[string]int{}}
	u := Search{readers: fakeVaultReaders{reader: vault}, texts: noTextReaders{}}

	found := []domain.SearchResult{
		{ChunkID: "1", Path: "gone.md", Start: 0, Length: 4},
		{ChunkID: "2", Path: "here.md", Start: 0, Length: len("here.md")},
	}

	out, err := u.read(ctx, domain.Vault{ID: "v"}, found)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].ChunkID != "2" {
		t.Fatalf("got %+v, want the one passage of the source still there", out)
	}
}

func TestPluginPassagesRequireTextAndTheCurrentHash(t *testing.T) {
	const path = "/plugin/example/texts/group/item"
	metadata := source.PluginText{Text: "first\nsecond", Title: "Journal", Author: "Sam", WrittenAt: time.Unix(123, 0)}
	of := sourceTexts{readPlugin: func(requestedPath, hash string) (source.PluginText, error) {
		if requestedPath != path || hash != "current" {
			t.Fatalf("plugin read for %q at %q, want %q at current", requestedPath, hash, path)
		}
		return metadata, nil
	}}
	found := []domain.SearchResult{
		{Kind: domain.KindPlugin, Path: path, FileHash: "current", Length: 5},
		{Kind: domain.KindPlugin, Path: path, FileHash: "old", Length: 5},
		{Kind: domain.KindPlugin, Path: path, FileHash: "current", Start: 6},
		{Kind: domain.KindPlugin, Path: path, FileHash: "current", Start: 6, Length: 20},
	}
	fill := resultFill{found: found, filled: make([]domain.SearchResult, len(found)), keep: make([]bool, len(found))}
	if err := fillSource(t.Context(), of, path, []int{0, 1, 2, 3}, fill); err != nil {
		t.Fatal(err)
	}
	if !fill.keep[0] || fill.keep[1] || fill.keep[2] || !fill.keep[3] {
		t.Fatalf("visible passages: %v", fill.keep)
	}
	got := fill.filled[3]
	if got.Text != "second" || got.MatchLine != 1 || got.Title != metadata.Title ||
		got.Author != metadata.Author || !got.WrittenAt.Equal(metadata.WrittenAt) {
		t.Fatalf("second passage: %+v", got)
	}
}

func TestSearchSpanBounds(t *testing.T) {
	for _, tc := range []struct {
		start, length int
		want          string
	}{
		{-1, 2, ""}, {0, 1, "a"}, {1, -1, ""}, {1, 0, ""}, {3, 1, ""}, {2, 5, "c"},
	} {
		if got := cutSpan("abc", tc.start, tc.length); got != tc.want {
			t.Errorf("span %d:%d = %q, want %q", tc.start, tc.length, got, tc.want)
		}
	}
}

type failingReaders struct{ err error }

func (r failingReaders) Open(domain.Vault) (vaultport.VaultReader, error) { return nil, r.err }

type failingTextReaders struct{ err error }

func (r failingTextReaders) Open(domain.Vault) (textport.VaultTexts, error) { return nil, r.err }

func TestSearchOpeningErrorsStopBeforeReading(t *testing.T) {
	failure := errors.New("open failure")
	vault := &fakeVault{calls: map[string]int{}}
	for _, runner := range []Search{
		{readers: failingReaders{err: failure}, texts: noTextReaders{}},
		{readers: fakeVaultReaders{reader: vault}, texts: failingTextReaders{err: failure}},
	} {
		results, err := runner.read(t.Context(), domain.Vault{}, []domain.SearchResult{{Path: "a.md"}})
		if !errors.Is(err, failure) || len(results) != 0 || len(vault.calls) != 0 {
			t.Errorf("results = %v, error = %v, reads = %v", results, err, vault.calls)
		}
	}
}

func TestSearchTextReadErrorsAndCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	hit := domain.SearchResult{Kind: domain.KindPlugin, Path: "file"}
	if _, err := (Search{}).readForQuery(ctx, domain.Vault{}, "a", []domain.SearchResult{hit}); !errors.Is(err, context.Canceled) {
		t.Errorf("query = %v, want cancellation", err)
	}
	if _, err := (sourceTexts{}).getSourceText(t.Context(), hit); !errors.Is(err, errUnreadable) {
		t.Errorf("absent reader = %v, want unreadable", err)
	}
	reader := sourceTexts{readPlugin: func(string, string) (source.PluginText, error) { return source.PluginText{}, context.Canceled }}
	if _, err := reader.getSourceText(ctx, hit); !errors.Is(err, context.Canceled) {
		t.Errorf("plugin read = %v, want cancellation", err)
	}
}

func TestReadCountsLinesAfterCompleteFrontMatter(t *testing.T) {
	const header = "\ufeff---\r\ntitle: River\r\n---\r\n"
	const body = "first\r\nsecond\r\nthird"
	vault := &fakeVault{content: map[string]string{"river.md": header + body}, calls: map[string]int{}}
	u := Search{readers: fakeVaultReaders{reader: vault}, texts: noTextReaders{}}
	found, err := u.read(t.Context(), domain.Vault{ID: "v"}, []domain.SearchResult{
		{Path: "river.md", Start: len(header), Length: len(body), MatchOffset: len("first\r\n")},
		{Path: "river.md", Start: len(header), Length: len(body), MatchOffset: len(body) + 1},
	})
	if err != nil || len(found) != 2 || found[0].MatchLine != 1 || found[1].MatchLine != 2 {
		t.Fatalf("results: %+v, error: %v", found, err)
	}
}

func TestProseOffsetRequiresCompleteSeparatorLines(t *testing.T) {
	for _, tc := range []struct {
		text string
		want int
	}{
		{"---", 0},
		{"---\ntitle: River\n---extra\nfirst", 0},
		{"title: River\n---\nfirst", 0},
		{"---\n---", len("---\n---")},
		{"---\n\n---\nfirst", len("---\n\n---\n")},
		{"---\ntitle: River\n---\nfirst", len("---\ntitle: River\n---\n")},
	} {
		if got := countProseOpens(tc.text); got != tc.want {
			t.Errorf("%q: prose starts at %d, want %d", tc.text, got, tc.want)
		}
	}
}

func TestMatchOffsetPrefersIndexPositionThenEarliestQueryTerm(t *testing.T) {
	hit := domain.SearchResult{Text: "The RIVER flows past the bridge", MatchOffset: 8}
	const query = "missing bridge river"
	if got := getMatchOffset(hit, query); got != 8 {
		t.Fatalf("index position: %d, want 8", got)
	}
	hit.MatchOffset = 0
	if got := getMatchOffset(hit, query); got != 4 {
		t.Fatalf("first match: %d, want 4", got)
	}
	if got := getMatchOffset(hit, "the river"); got != 0 {
		t.Errorf("match at the start = %d, want 0", got)
	}
	if got := getMatchOffset(hit, "missing"); got != 0 {
		t.Fatalf("no matching words: %d, want 0", got)
	}
}

type failingVersionReader struct {
	textport.Texts
	err error
}

func (r failingVersionReader) GetVersionText(context.Context, string, domain.TextVersionID) (domain.VersionText, error) {
	return domain.VersionText{}, r.err
}

func TestReadSkipsMissingVersionsAndReportsStorageErrors(t *testing.T) {
	failure := errors.New("storage unavailable")
	for _, tc := range []struct {
		reader textport.Texts
		want   error
	}{
		{nil, errUnreadable},
		{failingVersionReader{err: textdomain.ErrNoText}, errUnreadable},
		{failingVersionReader{err: failure}, failure},
	} {
		reader := sourceTexts{texts: tc.reader}
		_, _, err := reader.getText(t.Context(), "talk.mp3", "v1")
		if !errors.Is(err, tc.want) {
			t.Errorf("read error: %v, want %v", err, tc.want)
		}
	}
}

type pluginReader struct {
	vaultID domain.VaultID
	path    string
}

func (r pluginReader) ReadPluginSource(_ context.Context, v domain.Vault, path, hash string) (source.PluginText, error) {
	if v.ID != r.vaultID || path != r.path || hash != "current" {
		return source.PluginText{}, source.ErrPluginSourceUnavailable
	}
	return source.PluginText{Text: "Wolves follow the trail."}, nil
}

func TestReadKeepsNotesAndCurrentPluginPassages(t *testing.T) {
	v := domain.Vault{ID: "writing"}
	vault := &fakeVault{content: map[string]string{"here.md": "The trail"}, calls: map[string]int{}}
	u := Search{readers: fakeVaultReaders{reader: vault}, texts: noTextReaders{}}
	const path = "/plugin/example/texts/group/item"
	found := []domain.SearchResult{
		{Kind: domain.KindPlugin, Path: path, FileHash: "current", Start: 18, Length: 5},
		{Kind: domain.KindNote, Path: "here.md", Length: 9},
		{Kind: domain.KindPlugin, Path: path, FileHash: "old", Length: 5},
		{Kind: domain.KindPlugin, Path: "/plugin/example/texts/group/gone", FileHash: "current", Length: 5},
	}
	reader := pluginReader{vaultID: v.ID, path: path}
	withReader := u.WithPluginReader(func() sourceport.PluginReader { return reader })
	out, err := withReader.read(t.Context(), v, found)
	if err != nil || len(out) != 2 || out[0].Text != "trail" || out[1].Text != "The trail" {
		t.Fatalf("mixed results: %+v, %v", out, err)
	}
	out, err = u.read(t.Context(), v, found)
	if err != nil || len(out) != 1 || out[0].Text != "The trail" {
		t.Fatalf("without a plugin reader: %+v, %v", out, err)
	}
	if len(vault.calls) != 1 || vault.calls["here.md"] != 2 {
		t.Fatalf("the vault read %v", vault.calls)
	}
}

func (u Search) read(ctx context.Context, v domain.Vault, found []domain.SearchResult) ([]domain.SearchResult, error) {
	return u.readForQuery(ctx, v, "", found)
}

type failingPluginReader struct{ err error }

func (r failingPluginReader) ReadPluginSource(context.Context, domain.Vault, string, string) (source.PluginText, error) {
	return source.PluginText{}, r.err
}

func TestReadDropsAPluginPassageWhenItsOwnerCannotAnswer(t *testing.T) {
	v := domain.Vault{ID: "writing"}
	vault := &fakeVault{content: map[string]string{"here.md": "The trail"}, calls: map[string]int{}}
	u := Search{readers: fakeVaultReaders{reader: vault}, texts: noTextReaders{}}.
		WithPluginReader(func() sourceport.PluginReader {
			return failingPluginReader{err: errors.New("connection refused")}
		})
	found := []domain.SearchResult{
		{Kind: domain.KindPlugin, Path: "/plugin/example/texts/group/item", FileHash: "current", Length: 5},
		{Kind: domain.KindNote, Path: "here.md", Length: 9},
	}
	out, err := u.read(t.Context(), v, found)
	if err != nil || len(out) != 1 || out[0].Text != "The trail" {
		t.Fatalf("results: %+v, %v", out, err)
	}
}

type hangingPluginReader struct{}

func (hangingPluginReader) ReadPluginSource(ctx context.Context, _ domain.Vault, _, _ string) (source.PluginText, error) {
	<-ctx.Done()
	return source.PluginText{}, ctx.Err()
}

func TestReadDoesNotWaitForAHangingOwnerPastTheSourceTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := domain.Vault{ID: "writing"}
		vault := &fakeVault{content: map[string]string{"here.md": "The trail"}, calls: map[string]int{}}
		u := Search{readers: fakeVaultReaders{reader: vault}, texts: noTextReaders{}, Extractors: 1}.
			WithPluginReader(func() sourceport.PluginReader { return hangingPluginReader{} })
		var found []domain.SearchResult
		for _, item := range []string{"one", "two", "three"} {
			found = append(found, domain.SearchResult{Kind: domain.KindPlugin, Path: "/plugin/example/texts/group/" + item, FileHash: "current", Length: 5})
		}
		found = append(found, domain.SearchResult{Kind: domain.KindNote, Path: "here.md", Length: 9})
		// The read gives up on the owner before the caller gives up on the search.
		ctx, cancel := context.WithTimeout(t.Context(), sourceTimeout+time.Second)
		defer cancel()
		out, err := u.read(ctx, v, found)
		if err != nil || len(out) != 1 || out[0].Text != "The trail" || ctx.Err() != nil {
			t.Fatalf("results: %+v, %v, %v", out, err, ctx.Err())
		}
	})
}
