package chunk_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestSmallChunksFollowTheRequestedOrderAndStayInTheVault(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	s.cut(repoVaultA, "note", "a.md", []chunk.Chunk{{
		Text: "river bank", Length: 10, Small: []chunk.Chunk{
			{Text: "river", Length: 5}, {Text: "bank", Start: 6, Length: 4},
		},
	}})
	s.cut(repoVaultB, "note", "b.md", []chunk.Chunk{{Text: "hill", Length: 4}})
	rows := s.rowsOf(repoVaultA, "a.md")
	if len(rows) != 3 {
		t.Fatalf("chunk rows: %v", rows)
	}
	parent, first, second := chunk.FormatID(rows[0]), chunk.FormatID(rows[1]), chunk.FormatID(rows[2])
	other := chunk.FormatID(s.rowsOf(repoVaultB, "b.md")[0])
	ids := []domain.ChunkID{second, other, parent}
	got, err := s.db.Chunks().Search().ListSmallChunks(t.Context(), repoVaultA, ids)
	want := []sourcedomain.SmallChunk{
		{Chunk: second, Small: first}, {Chunk: second, Small: second},
		{Chunk: parent, Small: first}, {Chunk: parent, Small: second},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("small chunks: %v, error: %v, want %v", got, err, want)
	}
}

func TestMoveKeysUseTheCurrentVaultAndIncludeSourceMetadata(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	const notePath = "notes/river.md"
	const filePath = "books/map.pdf"
	source{path: notePath, kind: "note", size: 123, hash: "note-hash"}.save(t, db)
	source{path: filePath, kind: "file", size: 456, hash: "book-hash"}.save(t, db)
	source{vault: vaultB, path: notePath, kind: "note", size: 999}.save(t, db)
	paths := []string{notePath, "gone.md", filePath, notePath}
	got, err := db.Chunks().Files().GetMoveKeys(t.Context(), vaultA, paths)
	want := []sourcedomain.FileKey{
		{Path: filePath, Kind: domain.KindFile, Size: 456, Hash: "book-hash"},
		{Path: notePath, Kind: domain.KindNote, Size: 123, Hash: "note-hash"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("move keys: %v, error: %v, want %v", got, err, want)
	}
}

func TestDocumentAndWordQueriesCombineKindsWithBothPathForms(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	const path = "cafe\u0301/river.md"
	source{path: path, kind: "note", large: "river", smalls: []string{"river bank"}, size: 42, mtime: century}.save(t, db)
	source{path: "café/map.pdf", kind: "file", large: "map", smalls: []string{"river map"}}.save(t, db)
	source{path: "other/river.md", kind: "note", large: "water", smalls: []string{"river water"}}.save(t, db)
	q := db.Chunks().Search()
	prefixes := []string{"empty/", "café/"}
	kinds := []domain.SourceKind{domain.KindNote}
	docs, err := q.ListDocuments(t.Context(), vaultA, searchquery.DocumentQuery{
		PathPrefixes: prefixes, SourceKinds: kinds, Limit: -1,
	})
	if err != nil || len(docs) != 1 || docs[0].Path != path || docs[0].Size != 42 ||
		!docs[0].ModifiedAt.Equal(time.Unix(0, century)) {
		t.Fatalf("documents: %+v, error: %v", docs, err)
	}
	words, err := q.FindWords(t.Context(), vaultA, searchquery.WordQuery{
		Expression: "river", PathPrefixes: prefixes, SourceKinds: kinds, Limit: 10,
	})
	if err != nil || len(words) != 1 || words[0].Score <= 0 {
		t.Fatalf("words: %+v, error: %v", words, err)
	}
	hits, err := q.GetEnclosingResults(t.Context(), vaultA, []domain.ChunkID{words[0].Chunk})
	if err != nil || len(hits) != 1 || hits[0].Path != path {
		t.Fatalf("enclosing results: %+v, error: %v", hits, err)
	}
}

func TestLookupRejectsMalformedChunkIDsBeforeReadingRows(t *testing.T) {
	t.Parallel()
	q := openIndex(t).Chunks().Search()
	ctx := t.Context()
	ids := []domain.ChunkID{"1", "bad-id"}
	_, smallErr := q.ListSmallChunks(ctx, vaultA, ids)
	_, wordsErr := q.GetWordScores(ctx, vaultA, "river", ids)
	_, vectorErr := q.ListDocumentVectors(ctx, vaultA, searchquery.DocumentVectorQuery{
		Paths: []string{"river.md"}, After: ids[1], Limit: 1,
	})
	for name, err := range map[string]error{"small chunks": smallErr, "word scores": wordsErr, "vector cursor": vectorErr} {
		if err == nil || !strings.Contains(err.Error(), "bad-id") {
			t.Errorf("%s: error = %v, want the invalid identifier", name, err)
		}
	}
}

func TestUnknownVaultReturnsNoDocumentsWordsVectorsOrMoveKeys(t *testing.T) {
	t.Parallel()
	q := queriesOf(openIndex(t))
	ctx := t.Context()
	paths := []string{"river.md"}
	docs, err := q.ListDocuments(ctx, nobody, searchquery.DocumentQuery{})
	if err != nil || docs != nil {
		t.Errorf("documents: %v, error: %v", docs, err)
	}
	words, err := q.FindWords(ctx, nobody, searchquery.WordQuery{Expression: "river", Limit: 1})
	if err != nil || words != nil {
		t.Errorf("words: %v, error: %v", words, err)
	}
	vectors, err := q.ListDocumentVectors(ctx, nobody, searchquery.DocumentVectorQuery{Paths: paths, Limit: 1})
	if err != nil || vectors != nil {
		t.Errorf("vectors: %v, error: %v", vectors, err)
	}
	keys, err := q.GetMoveKeys(ctx, nobody, paths)
	if err != nil || keys != nil {
		t.Errorf("move keys: %v, error: %v", keys, err)
	}
	small, err := q.ListSmallChunks(ctx, nobody, []domain.ChunkID{"1"})
	if err != nil || small != nil {
		t.Errorf("small chunks: %v, error: %v", small, err)
	}
}

func TestEmptyRequestsRequireNoIndexAccess(t *testing.T) {
	t.Parallel()
	q := closed(t)
	ctx := t.Context()
	small, err := q.ListSmallChunks(ctx, vaultA, nil)
	if err != nil || small != nil {
		t.Errorf("small chunks: %v, error: %v", small, err)
	}
	keys, err := q.GetMoveKeys(ctx, vaultA, nil)
	if err != nil || keys != nil {
		t.Errorf("move keys: %v, error: %v", keys, err)
	}
	vectors, err := q.ListDocumentVectors(ctx, vaultA, searchquery.DocumentVectorQuery{})
	if err != nil || vectors != nil {
		t.Errorf("vectors: %v, error: %v", vectors, err)
	}
	scores, err := q.GetWordScores(ctx, vaultA, "river", nil)
	if err != nil || scores == nil || len(scores) != 0 {
		t.Errorf("scores: %v, error: %v", scores, err)
	}
}

func TestIndexLookupsPropagateMissingTableErrors(t *testing.T) {
	t.Parallel()
	q := broken(t, func(db *index.DB) {
		source{path: "river.md", kind: "note", large: "river", smalls: []string{"water"}}.save(t, db)
	}, "ALTER TABLE chunks RENAME TO gone")
	ctx := t.Context()
	ids := []domain.ChunkID{"1"}
	_, smallErr := q.ListSmallChunks(ctx, vaultA, ids)
	_, docsErr := q.ListDocuments(ctx, vaultA, searchquery.DocumentQuery{})
	_, vectorsErr := q.ListDocumentVectors(ctx, vaultA, searchquery.DocumentVectorQuery{Paths: []string{"river.md"}, Limit: 1})
	_, storedErr := q.ListStoredVectors(ctx, sourcedomain.StoredVectorQuery{Chunks: ids, Recipe: recipe})
	_, enclosingErr := q.GetEnclosingResults(ctx, vaultA, ids)
	for name, err := range map[string]error{
		"small chunks": smallErr, "documents": docsErr, "vectors": vectorsErr,
		"stored vectors": storedErr, "enclosing results": enclosingErr,
	} {
		if err == nil || !strings.Contains(err.Error(), "chunks") {
			t.Errorf("%s: error = %v, want a missing chunks table error", name, err)
		}
	}
}

func TestMoveKeysPropagateDatabaseErrorsWithThePathCount(t *testing.T) {
	t.Parallel()
	q := broken(t, func(*index.DB) {}, "ALTER TABLE notes RENAME TO gone")
	_, err := q.GetMoveKeys(t.Context(), vaultA, []string{"a.md", "b.md"})
	wantSQLiteError(t, err, "read the keys of 2 moved sources")
}

func TestLookupRejectsInvalidStoredSizeWithoutPartialResults(t *testing.T) {
	t.Parallel()
	q := broken(t, func(db *index.DB) {
		source{path: "a.md", kind: "note", size: 12}.save(t, db)
		source{path: "b.md", kind: "note", size: 24}.save(t, db)
	}, "UPDATE sources SET size = 'invalid' WHERE path = 'b.md'")
	ctx := t.Context()
	docs, err := q.ListDocuments(ctx, vaultA, searchquery.DocumentQuery{})
	if err == nil || docs != nil {
		t.Errorf("documents: %v, error: %v, want a size error and no partial list", docs, err)
	}
	keys, err := q.GetMoveKeys(ctx, vaultA, []string{"a.md", "b.md"})
	if err == nil || keys != nil {
		t.Errorf("move keys: %v, error: %v, want a size error and no partial list", keys, err)
	}
}

func TestWordQueriesReportInvalidExpressionsForExplicitPathsAndChunkIDs(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "river.md", kind: "note", large: "river", smalls: []string{"river bank"}}.save(t, db)
	q := db.Chunks().Search()
	const invalid = "river AND"
	_, err := q.FindWords(t.Context(), vaultA, searchquery.WordQuery{Expression: invalid, Paths: []string{"river.md"}, Limit: 1})
	if !errors.Is(err, sourcedomain.ErrInvalidWords) {
		t.Errorf("path query: error = %v, want ErrInvalidWords", err)
	}
	_, err = q.GetWordScores(t.Context(), vaultA, invalid, []domain.ChunkID{"1"})
	if !errors.Is(err, sourcedomain.ErrInvalidWords) {
		t.Errorf("score query: error = %v, want ErrInvalidWords", err)
	}
}
