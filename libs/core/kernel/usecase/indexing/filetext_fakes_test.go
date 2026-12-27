package indexing_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/libraryfake"
	"github.com/jiva-studio/numen/libs/core/kernel/port/sourceport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// bookIndex is an index holding the two vaults of libraryfake, and the extractions written to it.
type bookIndex struct {
	db      *index.DB
	written *extractionLog
}

// extractionLog keeps every extraction it passes on to the index.
type extractionLog struct {
	sourceport.SourceRepository
	extractions []domain.SourceChunks
}

func (l *extractionLog) SaveExtraction(ctx context.Context, vaultID domain.VaultID, e domain.SourceChunks) error {
	l.extractions = append(l.extractions, e)
	return l.SourceRepository.SaveExtraction(ctx, vaultID, e)
}

func openBookIndex(t *testing.T) *bookIndex {
	t.Helper()
	db := indexfile.Open(t, libraryfake.GetFirst(), libraryfake.GetSecond())
	return &bookIndex{db: db, written: &extractionLog{SourceRepository: db.Chunks().Sources()}}
}

// countExtractions returns how many times the chunks of the file at path were written.
func (x *bookIndex) countExtractions(path string) int {
	n := 0
	for _, e := range x.written.extractions {
		if e.Source.FileStat.Path == path {
			n++
		}
	}
	return n
}

// getSource returns what the index holds about the file at path, and false when it holds nothing.
func (x *bookIndex) getSource(t *testing.T, v domain.Vault, path string) (source.Text, bool) {
	t.Helper()
	found, isSource, err := x.db.Chunks().Sources().GetSourceText(t.Context(), v.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	return found, isSource
}

// isCut reports whether the index holds a small chunk of the file at path.
func (x *bookIndex) isCut(t *testing.T, v domain.Vault, path string) bool {
	t.Helper()
	for _, one := range indexfile.ListSmallChunks(t, x.db, v) {
		if one.Path == path {
			return true
		}
	}
	return false
}

// getLargeChunk returns the large chunk the index holds the given small chunk in.
func (x *bookIndex) getLargeChunk(t *testing.T, v domain.Vault, id domain.ChunkID) chunk.Record {
	t.Helper()
	row, err := chunk.ParseRow(id)
	if err != nil {
		t.Fatal(err)
	}
	files := x.db.Chunks().Files()
	small, _, err := files.GetRecord(t.Context(), v.ID, row)
	if err != nil {
		t.Fatal(err)
	}
	large, isStored, err := files.GetRecord(t.Context(), v.ID, small.Parent)
	if err != nil {
		t.Fatal(err)
	}
	if !isStored {
		t.Fatalf("chunk %s names the large chunk %d, which the index does not hold", id, small.Parent)
	}
	return large
}

// findWord returns the passages of the files of the vault that hold the word.
func (x *bookIndex) findWord(t *testing.T, v domain.Vault, word string) []domain.SearchResult {
	t.Helper()
	found, err := x.db.Chunks().Search().FindLexical(t.Context(), v.ID, source.LexicalQuery{
		Text: word, Kinds: []domain.SourceKind{domain.KindFile}, Limit: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func newIndex(shelves libraryfake.Vaults, index *bookIndex) indexing.Index {
	return indexing.NewIndex(newIndexDeps(shelves, index))
}

func newIndexWithSizes(shelves libraryfake.Vaults, index *bookIndex, sizes chunking.Sizes) indexing.Index {
	deps := newIndexDeps(shelves, index)
	deps.Sizes = sizes
	return indexing.NewIndex(deps)
}

func newIndexWithTexts(shelves libraryfake.Vaults, index *bookIndex) (indexing.Index, *libraryTexts) {
	deps, texts := newIndexDeps(shelves, index), newLibraryTexts(shelves)
	deps.Texts = texts
	return indexing.NewIndex(deps), texts
}

func newIndexDeps(shelves libraryfake.Vaults, index *bookIndex) indexing.IndexDeps {
	stored := index.db.Chunks().Sources()
	return indexing.IndexDeps{
		Readers: shelves, Sources: index.written, Records: stored, Backlog: stored, Lookup: stored, Texts: newLibraryTexts(shelves),
	}
}
