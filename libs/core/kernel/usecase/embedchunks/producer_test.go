package embedchunks

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// noKeptVectors holds no vector and takes none.
type noKeptVectors struct{}

func (noKeptVectors) SaveVectors(context.Context, []vector.StoredVector) error { return nil }

func (noKeptVectors) GetKeptVectors(context.Context, string, [][]byte) (map[string][]byte, error) {
	return nil, nil
}

type batchCache struct {
	noKeptVectors
	err error
}

func (c batchCache) GetKeptVectors(context.Context, string, [][]byte) (map[string][]byte, error) {
	return map[string][]byte{"aa": {1, 2}, "": {3, 4}}, c.err
}

func TestBatchMapsCachedAndRepeatedTextsToTheirVectors(t *testing.T) {
	hashes := []string{"aa", "", "", "", "bb", "bb", "0g", "cc"}
	texts := []string{"cached", "one", "two", "one", "x", "x", "bad", "last"}
	pending := make([]domain.SearchResult, len(hashes))
	for i, hash := range hashes {
		pending[i].ChunkHash = hash
	}
	p := producer{vectors: batchCache{}}
	model := searchsource.Description{Width: 2}
	batch, err := p.prepareBatch(t.Context(), model, searchsource.Place{}, pending, texts)
	if err != nil {
		t.Fatal(err)
	}
	if batch.reusedCount != 1 || len(batch.reused) != 1 || !slices.Equal(batch.reused[0].Value, []byte{1, 2}) || !slices.Equal(batch.askingMap, []int{-1, 0, 1, 0, 2, 2, 3, 4}) {
		t.Errorf("batch = %+v, want one cached vector and five distinct texts", batch)
	}
	var got []string
	for _, item := range batch.asking {
		got = append(got, item.Text)
	}
	if !slices.Equal(got, []string{"one", "two", "x", "bad", "last"}) || batch.hashes[1] != nil || batch.hashes[6] != nil || !slices.Equal(batch.hashes[7], []byte{0xcc}) {
		t.Errorf("texts = %q, hashes = %x", got, batch.hashes)
	}
}

func TestBatchSkipsEmptyInputAndPropagatesCacheErrors(t *testing.T) {
	failure := errors.New("cache unavailable")
	p := producer{vectors: batchCache{err: failure}}
	model := searchsource.Description{Width: 2}
	if batch, err := p.prepareBatch(t.Context(), model, searchsource.Place{}, nil, nil); err != nil || len(batch.asking) != 0 {
		t.Errorf("empty batch = %+v, %v", batch, err)
	}
	if _, err := p.prepareBatch(t.Context(), model, searchsource.Place{}, []domain.SearchResult{{ChunkHash: "aa"}}, []string{"a"}); !errors.Is(err, failure) {
		t.Errorf("cache error = %v, want cache failure", err)
	}
}

type batchFiles struct {
	vaultport.VaultReader
	readCount int
	err       error
}

func (f *batchFiles) Read(context.Context, string) ([]byte, error) {
	f.readCount++
	return []byte("abcd"), f.err
}

func TestProducerSkipsDisplacedRangesAndReportsFirstSource(t *testing.T) {
	files := &batchFiles{}
	src := &extractor{files: files}
	p := newProducer(Embed{}, func(path, hash string) bool { return path == "skipped" })
	var reports []string
	res := &vaultreading.EmbedResult{}
	mu := &sync.Mutex{}
	track := newTracker(func(r vaultreading.EmbedResult) { reports = append(reports, r.CurrentSource) }, 1, res, mu)
	pending := []domain.SearchResult{
		{Path: "skipped", Length: 1},
		{Path: "first", Start: -1, Length: 1},
		{Path: "first", Start: 1, Length: 0},
		{Path: "first", Start: 1, Length: -1},
		{Path: "first", Start: 2, Length: 3},
		{Path: "first", Start: 0, Length: 1},
		{Path: "second", Start: 1, Length: 3},
	}
	chunks, texts, err := p.read(t.Context(), src, pending, res, mu, track)
	if err != nil || len(chunks) != 2 || !slices.Equal(texts, []string{"a", "bcd"}) || res.Skipped != 1 || res.Displaced != 4 {
		t.Errorf("chunks = %v, texts = %q, result = %+v, error = %v", chunks, texts, res, err)
	}
	if files.readCount != 2 || !slices.Equal(reports, []string{"first"}) {
		t.Errorf("reads = %d, reports = %v, want two reads and first source only", files.readCount, reports)
	}
}

func TestSourceOrderAndTextLengthPreserveChunkPairs(t *testing.T) {
	chunks := []domain.SearchResult{
		{Path: "b", ChunkID: "1"}, {Path: "a", ChunkID: "2"}, {Path: "b", ChunkID: "3"}, {Path: "a", ChunkID: "4"}, {Path: "b", ChunkID: "5"},
	}
	texts := []string{"long", "a", "bc", "xyz", "de"}
	sortBySource(chunks, texts)
	var ids []domain.ChunkID
	for _, chunk := range chunks {
		ids = append(ids, chunk.ChunkID)
	}
	if !slices.Equal(ids, []domain.ChunkID{"3", "5", "1", "2", "4"}) || !slices.Equal(texts, []string{"bc", "de", "long", "a", "xyz"}) {
		t.Errorf("order = %v, texts = %q", ids, texts)
	}
}

func TestTrackerReportsBatchOrderAndNextSource(t *testing.T) {
	var reports []string
	track := newTracker(func(res vaultreading.EmbedResult) { reports = append(reports, res.CurrentSource) }, 1, &vaultreading.EmbedResult{}, &sync.Mutex{})
	track.publishNext("first")
	first := track.enter([]string{"first"})
	second := track.enter([]string{"second"})
	if first != 1 || second != 2 || track.isIdle() {
		t.Errorf("batch IDs = %d, %d, idle = %t", first, second, track.isIdle())
	}
	track.publishNext("third")
	track.leave(first)
	track.publishNext("third")
	track.leave(second)
	track.publishNext("third")
	if !slices.Equal(reports, []string{"first", "first", "second", "third"}) {
		t.Errorf("sources = %v", reports)
	}
}

type pagedChunks struct{}

func (pagedChunks) GetUnembeddedChunks(ctx context.Context, _ domain.VaultID, _ string, after vector.ChunkCursor, limit int) ([]domain.SearchResult, vector.ChunkCursor, error) {
	caller, ok := plugin.GetCaller(ctx)
	if !ok || caller.Who != plugin.WhoIndexing || limit != 200 {
		return nil, "", errors.New("wrong indexing context or page size")
	}
	switch after {
	case "":
		return []domain.SearchResult{{Path: "a.md", Length: 1}}, "a", nil
	case "a":
		return []domain.SearchResult{{Path: "b.md", Length: 1}}, "b", nil
	default:
		return nil, "", nil
	}
}

type batchReaders struct{ files *batchFiles }

func (r batchReaders) Open(domain.Vault) (vaultport.VaultReader, error) { return r.files, nil }

type releaseError struct{ err error }

func (r releaseError) ClaimIndex(context.Context) (func() error, error) {
	return func() error { return r.err }, nil
}

func TestEmbeddingCountsPendingAcrossPagesAndReportsReleaseError(t *testing.T) {
	failure := errors.New("release failure")
	source := inferenceSource{model: searchsource.Description{Width: 2}, vectors: [][]float32{{1, 2}}}
	u := NewEmbed(batchReaders{files: &batchFiles{}}, pagedChunks{}, noKeptVectors{}, releaseError{err: failure}, nil, source)
	result, err := u.EmbedWithProgress(t.Context(), domain.Vault{ID: "v"}, nil, nil)
	if !errors.Is(err, failure) || result.Pending != 2 || result.Embedded != 2 {
		t.Errorf("result = %+v, error = %v, want two chunks and release failure", result, err)
	}
}

// A batch whose send is canceled leaves the reports: they name only a source still in flight,
// and none when an earlier batch finished while the send waited.
func TestACanceledSendWithdrawsItsBatchFromTheReport(t *testing.T) {
	t.Parallel()
	const (
		inFlight = "library/in-flight.epub"
		finished = "library/finished.epub"
		unsent   = "library/a.epub"
	)
	var last vaultreading.EmbedResult
	send := newProducer(Embed{vectors: noKeptVectors{}}, nil)
	target := batchTarget{model: searchsource.Description{Name: "m", Width: 32}}
	res := &vaultreading.EmbedResult{}
	track := newTracker(func(r vaultreading.EmbedResult) { last = r }, 1, res, &sync.Mutex{})
	activeID := track.enter([]string{inFlight})
	track.publish(func(*vaultreading.EmbedResult) {})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := send.sendBatches(ctx, target,
		[]domain.SearchResult{{Path: unsent}}, []string{"a passage of the book"}, track, make(chan preparedBatch))

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the send ended with %v, want context.Canceled", err)
	}
	if last.CurrentSource != inFlight || !slices.Equal(last.Active, []string{inFlight}) {
		t.Errorf("the last report names %q with %v in flight, want %q alone", last.CurrentSource, last.Active, inFlight)
	}
	track.leave(activeID)

	res.CurrentSource = finished
	err = send.sendBatches(ctx, target,
		[]domain.SearchResult{{Path: unsent}}, []string{"a passage of the book"}, track, make(chan preparedBatch))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("the send ended with %v, want context.Canceled", err)
	}
	if last.CurrentSource != "" || len(last.Active) != 0 {
		t.Errorf("the last report names %q with %v in flight, want no source after the earlier batch finished", last.CurrentSource, last.Active)
	}
	if !track.isIdle() {
		t.Error("the unsent batch is still listed as in flight")
	}
}
