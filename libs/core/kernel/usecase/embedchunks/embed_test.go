package embedchunks_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedchunks"
)

// dimensions is the width of the model the tests embed with. One byte per
// dimension and one bit per dimension are two lengths, so a representation
// written in the place of the other is visible.
const dimensions = 32

func cutBooks(tb testing.TB, index *chunkIndex, shelf *libraryfake.Library, v domain.Vault) []domain.SearchResult {
	tb.Helper()
	if _, err := (newExtract(libraryfake.Vaults{v.ID: shelf}, index)).Execute(tb.Context(), v); err != nil {
		tb.Fatal(err)
	}
	small := indexfile.ListSmallChunks(tb.Context(), tb, index.db, v)
	if len(small) == 0 {
		tb.Fatal("the book was not cut into anything that carries a vector")
	}
	return small
}

func TestEmbeddingCarriesOnWhereItStopped(t *testing.T) {
	t.Parallel()
	// The book is long enough that the chunks still needing a vector are requested more than
	// once, so the query pages as well as resumes.
	ctx := t.Context()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile,
		libraryfake.CreateBook(t, "A Long Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 4500), libraryfake.GetWords(libraryfake.GetSanskrit(), 4500)), 1)

	small := cutBooks(t, index, shelf, libraryfake.GetFirst())
	if len(small) <= embedchunks.ChunksPerQuery {
		t.Fatalf("%d chunks need a vector, which one question answers with: the run would never resume", len(small))
	}

	stopCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	interrupted := &interruptedStore{VectorRepository: index.written, cancel: cancel, after: 2}
	model := &embedder{dims: dimensions}
	shelves := libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}
	stopped := embedchunks.NewEmbed(
		shelves, index.db.Chunks().Sources(), interrupted, openClaim{}, bookTexts{readers: shelves}, sourcefake.Wrap(model),
	)
	stopped.BatchCharacters = 4000
	if _, err := stopped.EmbedWithProgress(stopCtx, libraryfake.GetFirst(), nil, nil); err == nil {
		t.Fatal("a canceled context did not stop the run")
	}

	part := index.countEmbeddedChunks(t, libraryfake.GetFirst(), model)
	if interrupted.saved != interrupted.after || part == 0 || part == len(small) {
		t.Fatalf("the interrupted run embedded %d of %d chunks, want some of them", part, len(small))
	}

	embed := newEmbed(shelves, index, sourcefake.Wrap(model))
	embed.BatchCharacters = 4000
	res, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	// The two halves of resumption: nothing was embedded twice, and nothing was
	// skipped.
	if want := len(small) - part; res.Embedded != want {
		t.Errorf("the second run embedded %d chunks, want the %d the first did not", res.Embedded, want)
	}
	index.checkEmbeddedOnce(t, libraryfake.GetFirst(), model, small)

	// No chunk needs a vector, so a third run does no work.
	third, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if third.Pending != 0 || third.Embedded != 0 {
		t.Errorf("a run after everything was embedded reports %+v", third)
	}
}

func TestBothRepresentationsOfAVectorAreSavedTogether(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 400), libraryfake.GetWords(libraryfake.GetSanskrit(), 400)), 1)
	small := cutBooks(t, index, shelf, libraryfake.GetFirst())

	var progress []vaultreading.EmbedResult
	model := &embedder{dims: dimensions}
	emb := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(model))
	emb.BatchCharacters = 2000
	res, err := emb.EmbedWithProgress(ctx, libraryfake.GetFirst(), func(r vaultreading.EmbedResult) { progress = append(progress, r) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Embedded != len(small) {
		t.Errorf("embedded = %d, want the %d chunks that unembedded a vector", res.Embedded, len(small))
	}

	if len(index.written.groups) < 2 {
		t.Fatalf("the vectors arrived in %d writes, want a group at a time", len(index.written.groups))
	}
	for _, group := range index.written.groups {
		for _, v := range group {
			if v.Kind != vector.QuantizedInt8 {
				t.Errorf("chunk %s was stored as %q", v.ChunkID, v.Kind)
			}
			if len(v.Value) != dimensions {
				t.Errorf("chunk %s holds %d bytes for %d dimensions", v.ChunkID, len(v.Value), dimensions)
			}
			if want := (dimensions + 7) / 8; len(v.Coarse) != want {
				t.Errorf("chunk %s holds %d coarse bytes, want %d", v.ChunkID, len(v.Coarse), want)
			}
			if v.Recipe != model.Describe().Recipe() {
				t.Errorf("chunk %s was stored under %s", v.ChunkID, v.Recipe)
			}
		}
	}
	index.checkEmbeddedOnce(t, libraryfake.GetFirst(), model, small)

	if len(progress) < len(index.written.groups) {
		t.Errorf("progress was reported %d times for %d groups", len(progress), len(index.written.groups))
	}
	if last := progress[len(progress)-1]; last.CurrentSource != bookPath {
		t.Errorf("progress says it is extracting %q", last.CurrentSource)
	}
}

func TestWithNoEmbedderTheTextIsSplitAndNothingFails(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 400)), 1)
	cutBooks(t, index, shelf, libraryfake.GetFirst())

	res, err := (newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, noModel{})).EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil)
	if err != nil {
		t.Fatalf("a vault with no embedder is not an error: %v", err)
	}
	if !reflect.DeepEqual(res, vaultreading.EmbedResult{}) {
		t.Errorf("the run reports %+v, want nothing done", res)
	}
	if len(index.written.groups) != 0 {
		t.Errorf("vectors were written %d times with no model to make one", len(index.written.groups))
	}

	// What the words half answers over is there all the same.
	found, err := index.db.Chunks().Search().FindLexical(ctx, libraryfake.GetFirst().ID, source.LexicalQuery{
		Text: libraryfake.GetSanskrit()[0], Kinds: []domain.SourceKind{domain.KindFile}, Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Path != bookPath {
		t.Errorf("a search by a word of the book found %v, want the book", found)
	}
}

func TestAChunkWhoseSourceMovedOnIsLeftAsItIs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		replace func(t *testing.T, shelf *libraryfake.Library)
		want    func(t *testing.T, res vaultreading.EmbedResult, unembedded int)
	}{
		{
			name:    "the file is gone",
			replace: func(_ *testing.T, shelf *libraryfake.Library) { delete(shelf.Files, bookPath) },
			want: func(t *testing.T, res vaultreading.EmbedResult, unembedded int) {
				t.Helper()
				if res.Vanished != unembedded || res.Embedded != 0 {
					t.Errorf("the run reports %+v, want all %d chunks left alone", res, unembedded)
				}
			},
		},
		{
			name: "the file is no longer a book",
			replace: func(_ *testing.T, shelf *libraryfake.Library) {
				shelf.Put(bookPath, domain.KindFile, []byte("not an archive"), 2)
			},
			want: func(t *testing.T, res vaultreading.EmbedResult, unembedded int) {
				t.Helper()
				if res.Vanished != unembedded || res.Embedded != 0 {
					t.Errorf("the run reports %+v, want all %d chunks left alone", res, unembedded)
				}
			},
		},
		{
			name: "the file holds another text now, and the version the chunks were cut from is gone",
			replace: func(t *testing.T, shelf *libraryfake.Library) {
				t.Helper()
				shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 20)), 2)
			},
			want: func(t *testing.T, res vaultreading.EmbedResult, unembedded int) {
				t.Helper()
				if res.Vanished != unembedded || res.Embedded != 0 {
					t.Errorf("the run reports %+v, want all %d chunks left alone", res, unembedded)
				}
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
			shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 400)), 1)
			small := cutBooks(t, index, shelf, libraryfake.GetFirst())
			c.replace(t, shelf)

			emb := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(&embedder{dims: dimensions}))
			res, err := emb.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil)
			if err != nil {
				t.Fatalf("a source that moved on is not an error: %v", err)
			}
			if res.Pending != len(small) {
				t.Errorf("unembedded = %d, want the %d chunks with no vector", res.Pending, len(small))
			}
			if res.Embedded+res.Vanished+res.Displaced != res.Pending {
				t.Errorf("the run reports %+v, and every chunk it was given is embedded or accounted for", res)
			}
			c.want(t, res, len(small))
		})
	}
}

func TestEmbeddingStaysInsideItsVault(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index := openChunkIndex(t)
	shelves := libraryfake.Vaults{libraryfake.GetFirst().ID: libraryfake.NewLibrary(), libraryfake.GetSecond().ID: libraryfake.NewLibrary()}
	shelves[libraryfake.GetFirst().ID].Put("library/sanskrit.epub", domain.KindFile,
		libraryfake.CreateBook(t, "Sanskrit", libraryfake.GetWords(libraryfake.GetSanskrit(), 400)), 1)
	shelves[libraryfake.GetSecond().ID].Put("library/latin.epub", domain.KindFile,
		libraryfake.CreateBook(t, "Latin", libraryfake.GetWords(libraryfake.GetLatin(), 400)), 1)

	extract := newExtract(shelves, index)
	for _, v := range []domain.Vault{libraryfake.GetFirst(), libraryfake.GetSecond()} {
		if _, err := extract.Execute(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	mine, theirs := indexfile.ListSmallChunks(ctx, t, index.db, libraryfake.GetFirst()), indexfile.ListSmallChunks(ctx, t, index.db, libraryfake.GetSecond())
	if len(mine) == 0 || len(theirs) == 0 {
		t.Fatal("both vaults have to hold chunks for this to say anything")
	}

	model := &embedder{dims: dimensions}
	embed := newEmbed(shelves, index, sourcefake.Wrap(model))
	if _, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil); err != nil {
		t.Fatal(err)
	}
	index.checkEmbeddedOnce(t, libraryfake.GetFirst(), model, mine)
	if got := index.countEmbeddedChunks(t, libraryfake.GetSecond(), model); got != 0 {
		t.Fatalf("embedding the first vault gave %d chunks of the second a vector", got)
	}

	if _, err := embed.EmbedWithProgress(ctx, libraryfake.GetSecond(), nil, nil); err != nil {
		t.Fatal(err)
	}
	index.checkEmbeddedOnce(t, libraryfake.GetFirst(), model, mine)
	index.checkEmbeddedOnce(t, libraryfake.GetSecond(), model, theirs)
}

func TestEmbeddingWhileAnotherProcessClaimsVaultReportsBusy(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 400)), 1)
	small := cutBooks(t, index, shelf, libraryfake.GetFirst())

	claim := &fakeClaim{isIndexed: true}

	model := &embedder{dims: dimensions}
	shelves := libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}
	embed := embedchunks.NewEmbed(
		shelves, index.db.Chunks().Sources(), index.written, claim, bookTexts{readers: shelves}, sourcefake.Wrap(model),
	)
	embed.BatchCharacters = 4000

	res, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil)
	if err != nil {
		t.Fatalf("a claimed vault is not an error: %v", err)
	}
	if !res.IsBusy {
		t.Errorf("res.IsBusy = false, want true")
	}
	if res.Embedded != 0 || len(index.written.groups) != 0 {
		t.Errorf("embedded %d chunks while vault was claimed", res.Embedded)
	}
	if model.calls != 0 {
		t.Errorf("model was called %d times while vault was claimed", model.calls)
	}

	// Once released, embedding proceeds and completes.
	if err := claim.release(); err != nil {
		t.Fatal(err)
	}
	secondRes, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if secondRes.IsBusy {
		t.Errorf("secondRes.IsBusy = true, want false")
	}
	if secondRes.Embedded != len(small) {
		t.Errorf("secondRes.Embedded = %d, want %d", secondRes.Embedded, len(small))
	}
}

func TestPipelineConcurrentBatchesWithProgress(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 1200), libraryfake.GetWords(libraryfake.GetSanskrit(), 1200)), 1)
	small := cutBooks(t, index, shelf, libraryfake.GetFirst())

	var progressReports []vaultreading.EmbedResult
	model := &embedder{dims: dimensions}
	embed := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(model))
	embed.BatchCharacters = 1000
	res, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), func(r vaultreading.EmbedResult) {
		progressReports = append(progressReports, r)
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Embedded != len(small) {
		t.Errorf("res.Embedded = %d, want %d", res.Embedded, len(small))
	}
	if len(progressReports) < 2 {
		t.Errorf("got %d progress reports, want >= 2", len(progressReports))
	}
	for i := 1; i < len(progressReports); i++ {
		if progressReports[i].Embedded < progressReports[i-1].Embedded {
			t.Errorf("progress reports not monotonically increasing: report[%d]=%d < report[%d]=%d",
				i, progressReports[i].Embedded, i-1, progressReports[i-1].Embedded)
		}
	}
}

func TestDuplicateChunksInBatchAreDeduplicated(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	repeatedSection := libraryfake.GetWords(libraryfake.GetSanskrit(), 200)
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", repeatedSection, repeatedSection, repeatedSection), 1)
	small := cutBooks(t, index, shelf, libraryfake.GetFirst())

	model := &embedder{dims: dimensions}
	embed := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(model))
	embed.BatchCharacters = 50000

	res, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Embedded != len(small) {
		t.Errorf("res.Embedded = %d, want %d", res.Embedded, len(small))
	}
	uniqueTexts := map[string]struct{}{}
	for _, chunk := range small {
		uniqueTexts[chunk.ChunkHash] = struct{}{}
	}
	if len(uniqueTexts) >= len(small) {
		t.Fatalf("expected duplicate chunks in test fixture, got %d unique out of %d total", len(uniqueTexts), len(small))
	}
	if len(model.seenCount) != len(uniqueTexts) {
		t.Errorf("model saw %d texts, want %d unique texts", len(model.seenCount), len(uniqueTexts))
	}
	seenSet := map[string]struct{}{}
	for _, text := range model.seenCount {
		if _, exists := seenSet[text]; exists {
			t.Errorf("model saw duplicate text %q", text)
		}
		seenSet[text] = struct{}{}
	}
	index.checkEmbeddedOnce(t, libraryfake.GetFirst(), model, small)
}

// Chunks of recently modified sources are embedded before older sources.
func TestEmbeddingPrioritizesRecentlyModifiedSources(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put("library/old.epub", domain.KindFile, libraryfake.CreateBook(t, "Old Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 400)), 100)
	shelf.Put("library/recent.epub", domain.KindFile, libraryfake.CreateBook(t, "Recent Book", libraryfake.GetWords(libraryfake.GetLatin(), 400)), 200)

	extract := newExtract(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index)
	if _, err := extract.Execute(ctx, libraryfake.GetFirst()); err != nil {
		t.Fatal(err)
	}

	model := &embedder{dims: dimensions}
	embed := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(model))
	embed.BatchCharacters = 4000
	if _, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil); err != nil {
		t.Fatal(err)
	}

	if len(model.seenCount) == 0 {
		t.Fatal("no texts were embedded")
	}
	sawSanskrit := false
	for _, text := range model.seenCount {
		isLatin := strings.Contains(text, "aqua") || strings.Contains(text, "terra")
		isSanskrit := strings.Contains(text, "udyana") || strings.Contains(text, "vrksa")
		if isSanskrit {
			sawSanskrit = true
		}
		if isLatin && sawSanskrit {
			t.Errorf("recent source (latin) was embedded after older source (sanskrit): %q", text)
		}
	}
}

func TestEmbeddingWithConcurrentWorkers(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "Concurrent Test Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 1000), libraryfake.GetWords(libraryfake.GetLatin(), 1000)), 1)

	small := cutBooks(t, index, shelf, libraryfake.GetFirst())
	if len(small) == 0 {
		t.Fatal("no chunks created")
	}

	model := &embedder{dims: dimensions}
	embed := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(model))
	embed.BatchCharacters = 200
	embed.Concurrency = 3

	res, err := embed.EmbedWithProgress(ctx, libraryfake.GetFirst(), nil, nil)
	if err != nil {
		t.Fatalf("concurrent execution failed: %v", err)
	}

	if res.Embedded != len(small) {
		t.Fatalf("embedded %d chunks, want %d", res.Embedded, len(small))
	}
	index.checkEmbeddedOnce(t, libraryfake.GetFirst(), model, small)
}

// holdingEmbedder embeds every text except those of a source it is configured to
// hold: a call with one blocks until its context ends.
type holdingEmbedder struct {
	*embedder
	holds   func(text string) bool
	started chan struct{}
}

func (h *holdingEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if slices.ContainsFunc(texts, h.holds) {
		select {
		case h.started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return h.embedder.Embed(ctx, texts)
}

// embedLog keeps the progress reports of a run, newest last.
type embedLog struct {
	mu      sync.Mutex
	reports []vaultreading.EmbedResult
}

func (l *embedLog) add(r vaultreading.EmbedResult) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reports = append(l.reports, r)
}

func (l *embedLog) getLastResult() vaultreading.EmbedResult {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.reports) == 0 {
		return vaultreading.EmbedResult{}
	}
	return l.reports[len(l.reports)-1]
}

// While the second of three sources is embedding, the report names that source:
// the first has finished, and the third is only read ahead.
func TestProgressNamesTheSourceBeingEmbedded(t *testing.T) {
	t.Parallel()
	first := libraryfake.GetFirst()
	const (
		pathA = "library/a.epub"
		pathB = "library/b.epub"
		pathC = "library/c.epub"
	)
	third := []string{"harbor", "quay", "mast", "keel", "rope", "sail", "buoy", "tide"}
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(pathA, domain.KindFile, libraryfake.CreateBook(t, "A", libraryfake.GetWords(libraryfake.GetLatin(), 300)), 300)
	shelf.Put(pathB, domain.KindFile, libraryfake.CreateBook(t, "B", libraryfake.GetWords(libraryfake.GetSanskrit(), 300)), 200)
	shelf.Put(pathC, domain.KindFile, libraryfake.CreateBook(t, "C", libraryfake.GetWords(third, 300)), 100)
	cutBooks(t, index, shelf, first)

	aChunks := 0
	for _, chunk := range indexfile.ListSmallChunks(t.Context(), t, index.db, first) {
		if chunk.Path == pathA {
			aChunks++
		}
	}
	isB := func(text string) bool { return strings.Contains(text, libraryfake.GetSanskrit()[0]) }
	model := &holdingEmbedder{
		embedder: &embedder{dims: dimensions}, holds: isB, started: make(chan struct{}, 1),
	}
	var log embedLog
	embed := newEmbed(libraryfake.Vaults{first.ID: shelf}, index, sourcefake.Wrap(model))
	embed.BatchCharacters = 1

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		_, err := embed.EmbedWithProgress(ctx, first, log.add, nil)
		ended <- err
	}()

	select {
	case <-model.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the run never reached the second source")
	}
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(10 * time.Second)
	for log.getLastResult().Embedded < aChunks {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("%d chunks of the first source are stored, want %d", log.getLastResult().Embedded, aChunks)
		}
	}
	if got := log.getLastResult().Embedded; got != aChunks {
		t.Fatalf("%d chunks of the first source are stored, want %d", got, aChunks)
	}

	last := log.getLastResult()
	if last.CurrentSource != pathB {
		t.Errorf("the report names %q while %q is embedding", last.CurrentSource, pathB)
	}
	if !slices.Equal(last.Active, []string{pathB}) {
		t.Errorf("the report lists %v as in flight, want only %q", last.Active, pathB)
	}
	cancel()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("the run ended with %v, want context.Canceled", err)
	}
}

// queryAware tells a query from a document and counts the queries it was asked for.
type queryAware struct {
	*embedder
	queries int
}

func (q *queryAware) EmbedQueries(ctx context.Context, texts []string) ([][]float32, error) {
	q.queries += len(texts)
	return q.Embed(ctx, texts)
}

func TestEmbeddingTheChunksOfAVaultMakesDocumentVectors(t *testing.T) {
	t.Parallel()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Book", libraryfake.GetWords(libraryfake.GetSanskrit(), 400)), 1)
	cutBooks(t, index, shelf, libraryfake.GetFirst())

	aware := &queryAware{embedder: &embedder{dims: dimensions}}
	source := sourcefake.Wrap(aware)
	source.Queries = aware.EmbedQueries
	embed := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, source)
	if _, err := embed.EmbedWithProgress(t.Context(), libraryfake.GetFirst(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if aware.calls == 0 {
		t.Fatal("nothing was embedded")
	}
	if aware.queries != 0 {
		t.Errorf("%d chunks were embedded as queries, want every chunk embedded as a document", aware.queries)
	}
}

// pausingEmbedder refuses every text until a time, and counts the calls it refused.
type pausingEmbedder struct {
	*embedder
	until time.Time
	calls int
}

func (p *pausingEmbedder) Embed(context.Context, []string) ([][]float32, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return nil, &searchsource.PauseError{Until: p.until}
}

func TestAPauseOfTheSourceEndsThePassWithoutAskingItAgain(t *testing.T) {
	t.Parallel()
	index, shelf := openChunkIndex(t), libraryfake.NewLibrary()
	shelf.Put(bookPath, domain.KindFile, libraryfake.CreateBook(t, "A Treatise on Heat", libraryfake.GetWords(libraryfake.GetLatin(), 1000), libraryfake.GetWords(libraryfake.GetSanskrit(), 1000)), 1)
	cutBooks(t, index, shelf, libraryfake.GetFirst())
	until := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	model := &pausingEmbedder{embedder: &embedder{dims: dimensions}, until: until}
	embed := newEmbed(libraryfake.Vaults{libraryfake.GetFirst().ID: shelf}, index, sourcefake.Wrap(model))
	embed.BatchCharacters = 200
	embed.Concurrency = 1

	_, err := embed.EmbedWithProgress(t.Context(), libraryfake.GetFirst(), nil, nil)

	pause, isPause := errors.AsType[*searchsource.PauseError](err)
	if !isPause || !pause.Until.Equal(until) {
		t.Fatalf("the pass ended with %v, want the pause until %v", err, until)
	}
	if model.calls != 1 {
		t.Errorf("the source was asked %d times, want once", model.calls)
	}
	if len(index.written.groups) != 0 {
		t.Errorf("vectors were stored %d times", len(index.written.groups))
	}
}
