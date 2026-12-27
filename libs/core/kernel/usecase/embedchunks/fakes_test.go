package embedchunks_test

import (
	"context"
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedchunks"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
)

// embedder returns the same vector for the same text, so a returned vector
// identifies its input.
type embedder struct {
	dims   int
	minLen int

	mu        sync.Mutex
	calls     int
	seenCount []string
}

func (e *embedder) Describe() searchsource.Description {
	return searchsource.Description{Name: "fake", Width: e.dims, MinTextLength: e.minLen}
}

func (*embedder) Close() error { return nil }

// chunkIndex is an index holding the two vaults of libraryfake, fitted to the width of the model of the
// tests, and the vectors written to it.
type chunkIndex struct {
	db      *index.DB
	written *vectorLog
}

// vectorLog keeps every group of vectors the index stored.
type vectorLog struct {
	embedchunks.VectorRepository
	groups [][]vector.StoredVector
}

func (l *vectorLog) SaveVectors(ctx context.Context, vectors []vector.StoredVector) error {
	if err := l.VectorRepository.SaveVectors(ctx, vectors); err != nil {
		return err
	}
	l.groups = append(l.groups, slices.Clone(vectors))
	return nil
}

func openChunkIndex(tb testing.TB) *chunkIndex {
	tb.Helper()
	db := indexfile.Open(tb, libraryfake.GetFirst(), libraryfake.GetSecond())
	x := &chunkIndex{db: db, written: &vectorLog{VectorRepository: db.Chunks().Sources()}}
	x.fit(tb, &embedder{dims: dimensions}, false)
	return x
}

// fit makes the index hold vectors of the model, as opening a vault does. A rebuild deletes the vectors
// of every other model.
func (x *chunkIndex) fit(tb testing.TB, model sourcefake.Embedder, isRebuild bool) {
	tb.Helper()
	if err := indexing.NewFitIndex(x.db.Chunks().VectorIndex(), nil, isRebuild).Execute(tb.Context(), sourcefake.Wrap(model)); err != nil {
		tb.Fatal(err)
	}
}

// countEmbedded returns how many small chunks of the vault carry a vector of the model.
func (x *chunkIndex) countEmbedded(tb testing.TB, v domain.Vault, model sourcefake.Embedder) int {
	tb.Helper()
	_, embedded, err := x.db.Chunks().Vectors().GetProgress(tb.Context(), v.ID, model.Describe().Recipe())
	if err != nil {
		tb.Fatal(err)
	}
	return int(embedded)
}

// checkEmbeddedOnce fails the test unless a vector of the model was written once for each of the chunks
// and the index holds it.
func (x *chunkIndex) checkEmbeddedOnce(tb testing.TB, v domain.Vault, model sourcefake.Embedder, chunks []domain.SearchResult) {
	tb.Helper()
	writes := map[domain.ChunkID]int{}
	for _, group := range x.written.groups {
		for _, one := range group {
			if one.Recipe == model.Describe().Recipe() {
				writes[one.ChunkID]++
			}
		}
	}
	for _, chunk := range chunks {
		if writes[chunk.ChunkID] != 1 {
			tb.Fatalf("a vector was written %d times for chunk %s, want once", writes[chunk.ChunkID], chunk.ChunkID)
		}
	}
	if got := x.countEmbedded(tb, v, model); got != len(chunks) {
		tb.Fatalf("%d chunks of %s carry a vector, want %d", got, v.Name, len(chunks))
	}
}

// interruptedStore cancels the run after its Nth write and rejects every later
// write, so exactly N groups of vectors are stored.
type interruptedStore struct {
	embedchunks.VectorRepository
	cancel context.CancelFunc
	after  int
	saved  int
}

func (s *interruptedStore) SaveVectors(ctx context.Context, vectors []vector.StoredVector) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.VectorRepository.SaveVectors(ctx, vectors); err != nil {
		return err
	}
	s.saved++
	if s.saved == s.after {
		s.cancel()
	}
	return nil
}

func (e *embedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	e.mu.Lock()
	e.calls++
	e.mu.Unlock()
	out := make([][]float32, 0, len(texts))
	for _, text := range texts {
		e.mu.Lock()
		e.seenCount = append(e.seenCount, text)
		e.mu.Unlock()
		out = append(out, vectorOf(text, e.dims))
	}
	return out, nil
}

func vectorOf(text string, dims int) []float32 {
	sum := fnv.New64a()
	sum.Write([]byte(text))
	numbers := rand.New(rand.NewPCG(sum.Sum64(), 0x9E3779B97F4A7C15))

	out := make([]float32, dims)
	for i := range out {
		out[i] = float32(numbers.NormFloat64())
	}
	return out
}

const bookPath = "library/book.epub"

func newEmbed(readers vaultport.VaultReaders, index *chunkIndex, source searchsourceport.Source) embedchunks.Embed {
	return embedchunks.NewEmbed(readers, index.db.Chunks().Sources(), index.written, openClaim{}, bookTexts{readers: readers}, source)
}

func newExtract(
	readers vaultport.VaultReaders, index *chunkIndex,
) indexing.Index {
	stored := index.db.Chunks().Sources()
	extract := indexing.NewIndex(indexing.IndexDeps{
		Readers: readers, Sources: stored, Records: stored, Backlog: stored, Lookup: stored,
		Texts: bookTexts{readers: readers},
	})
	return extract
}

// openClaim holds nothing and is never busy.
type openClaim struct{}

func (openClaim) ClaimIndex(context.Context) (func() error, error) {
	return func() error { return nil }, nil
}

// noModel is a search source without a model, so nothing is embedded.
type noModel struct{}

func (noModel) Describe() searchsource.Description { return searchsource.Description{} }

func (noModel) IndexTexts(context.Context, searchsource.Place, []searchsource.Text) ([][]float32, error) {
	return nil, nil
}

func (noModel) SearchChunks(context.Context, searchsource.Place, searchsource.Query) ([]searchsource.Match, error) {
	return nil, nil
}
