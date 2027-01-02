package chunk_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestDocumentPaginationAndPathSelection(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	for _, path := range []string{"a.md", "b.md", "c.md"} {
		source{path: path, kind: "note", large: "alpha beta", smalls: []string{"alpha", "beta"}}.save(t, db)
	}
	q := queriesOf(db)
	for _, c := range []struct{ limit, count int }{{-1, 3}, {0, 3}, {1, 2}, {2, 3}} {
		docs, err := q.ListDocuments(t.Context(), vaultA, searchquery.DocumentQuery{Limit: c.limit, Paths: []string{"b.md"}})
		if err != nil || len(docs) != c.count || docs[0].Path != "a.md" {
			t.Fatalf("limit %d: %v, %v", c.limit, docs, err)
		}
	}
	docs, err := q.ListDocuments(t.Context(), vaultA, searchquery.DocumentQuery{IsWithinPaths: true, Paths: []string{"b.md"}})
	if err != nil || len(docs) != 1 || docs[0].Path != "b.md" {
		t.Fatalf("path selection: %v, %v", docs, err)
	}
	embed(t, db, vaultA, "a.md", 0xff)
	query := searchquery.DocumentVectorQuery{Paths: []string{"a.md"}, Recipe: recipe, Limit: 1}
	first, err := q.ListDocumentVectors(t.Context(), vaultA, query)
	if err != nil || len(first) != 1 {
		t.Fatalf("first page: %v, %v", first, err)
	}
	query.After = first[0].Chunk
	second, err := q.ListDocumentVectors(t.Context(), vaultA, query)
	if err != nil || len(second) != 1 || second[0].Chunk == first[0].Chunk {
		t.Fatalf("second page: %v, %v", second, err)
	}
}

func TestEmptyVectorQueriesSkipDatabaseAccess(t *testing.T) {
	t.Parallel()
	q := closed(t)
	if got, err := q.ListStoredVectors(t.Context(), sourcedomain.StoredVectorQuery{Recipe: recipe}); err != nil || got != nil {
		t.Fatalf("empty IDs: %v, %v", got, err)
	}
	for _, hashes := range [][][]byte{nil, {nil, {}}} {
		if got, err := q.GetKeptVectors(t.Context(), recipe, hashes); err != nil || got != nil {
			t.Fatalf("empty hashes: %v, %v", got, err)
		}
	}
}

func TestQueryErrorsOnClosedIndex(t *testing.T) {
	t.Parallel()
	q := closed(t)
	ctx := t.Context()
	ids := []domain.ChunkID{chunk.FormatID(1)}
	_, docs := q.ListDocuments(ctx, vaultA, searchquery.DocumentQuery{})
	_, vectors := q.ListDocumentVectors(ctx, vaultA, searchquery.DocumentVectorQuery{Paths: []string{"a.md"}})
	_, small := q.ListSmallChunks(ctx, vaultA, ids)
	_, enclosing := q.GetEnclosingResults(ctx, vaultA, ids)
	_, words := q.FindWords(ctx, vaultA, searchquery.WordQuery{Expression: "alpha", Limit: 1})
	_, counts := q.GetIndexCounts(ctx, vaultA, recipe)
	_, other := q.GetSourcesWithOtherRecipe(ctx, vaultA, "note", []string{recipe}, 1)
	_, moves := q.GetMoveKeys(ctx, vaultA, []string{"a.md"})
	for name, err := range map[string]error{
		"documents": docs, "vectors": vectors, "small": small, "enclosing": enclosing,
		"words": words, "counts": counts, "other recipe": other, "moves": moves,
	} {
		if err == nil || !strings.Contains(err.Error(), "database is closed") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestQueriesRejectInvalidStoredSizes(t *testing.T) {
	t.Parallel()
	q := broken(t, func(db *index.DB) {
		source{path: "a.md", kind: "note"}.save(t, db)
	}, "UPDATE sources SET size = 'invalid'")
	ctx := t.Context()
	_, docs := q.ListDocuments(ctx, vaultA, searchquery.DocumentQuery{})
	_, stats := q.GetFileStats(ctx, vaultA, "note")
	_, paths := q.GetSourcesUnder(ctx, vaultA, "a.md")
	_, _, text := q.GetSourceText(ctx, vaultA, "a.md")
	for name, err := range map[string]error{"documents": docs, "stats": stats, "paths": paths, "text": text} {
		if err == nil || !strings.Contains(err.Error(), "invalid") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestQueriesPreserveDatabaseErrors(t *testing.T) {
	t.Parallel()
	q := broken(t, func(db *index.DB) {}, "ALTER TABLE sources RENAME COLUMN producer TO maker", "ALTER TABLE chunks RENAME COLUMN parent_id TO parent")
	ctx := t.Context()
	_, _, err := q.GetSourceText(ctx, vaultA, "a.md")
	wantSQLiteError(t, err, "producer")
	_, err = q.GetRecognizedSources(ctx, vaultA, "note")
	wantSQLiteError(t, err, "producer")
	_, err = q.ListSmallChunks(ctx, vaultA, []domain.ChunkID{chunk.FormatID(1)})
	wantSQLiteError(t, err, "parent_id")
	_, err = q.ListDocumentVectors(ctx, vaultA, searchquery.DocumentVectorQuery{Paths: []string{"a.md"}})
	wantSQLiteError(t, err, "parent_id")
	_, err = q.GetIndexCounts(ctx, vaultA, recipe)
	wantSQLiteError(t, err, "parent_id")
}

func TestInvalidWordExpressionsPreserveTheDatabaseCause(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "a.md", kind: "note", large: "alpha", smalls: []string{"alpha"}}.save(t, db)
	id := chunk.FormatID(getUnembeddedChunks(t, db, vaultA)[0].Chunk)
	q := queriesOf(db)
	const expression = `"unterminated`
	_, lexical := q.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: expression, IsRaw: true, Limit: 1})
	_, paths := q.FindWords(t.Context(), vaultA, searchquery.WordQuery{Expression: expression, Paths: []string{"a.md"}, Limit: 1})
	_, words := q.FindWords(t.Context(), vaultA, searchquery.WordQuery{Expression: expression, Limit: 1})
	_, scores := q.GetWordScores(t.Context(), vaultA, expression, []domain.ChunkID{id})
	for _, err := range []error{lexical, paths, words, scores} {
		if !errors.Is(err, sourcedomain.ErrInvalidWords) {
			t.Fatalf("invalid expression: %v", err)
		}
		wantSQLiteError(t, err, "unterminated")
	}
}

func TestEnclosingResultsSkipUnknownIDs(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "a.md", kind: "note", large: "alpha", smalls: []string{"alpha"}}.save(t, db)
	id := chunk.FormatID(getUnembeddedChunks(t, db, vaultA)[0].Chunk)
	got, err := queriesOf(db).GetEnclosingResults(t.Context(), vaultA, []domain.ChunkID{chunk.FormatID(9999), id})
	if err != nil || len(got) != 1 || got[0].ChunkID != id || got[0].Path != "a.md" {
		t.Fatalf("enclosing passages: %v, %v", got, err)
	}
}

func TestMixedSearchScopes(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	repo := s.db.Chunks().Repository()
	const prefix = "/plugin/example/records/"
	var vectors []chunk.Vector
	for _, src := range []chunk.Source{
		{Path: "a.md", Kind: "note"}, {Path: "b.txt", Kind: "file"},
		{Path: prefix + "one", Kind: "plugin"}, {Path: "/plugin/other/one", Kind: "plugin"},
	} {
		if err := repo.SaveExtraction(t.Context(), repoVaultA, src, []chunk.Chunk{{Text: "wolf", Length: 4}}); err != nil {
			t.Fatal(err)
		}
		v := s.vectorFor(s.rowsOf(repoVaultA, src.Path)[0], recipe, 0xff)
		v.Path = src.Path
		vectors = append(vectors, v)
	}
	if err := repo.SaveVectors(t.Context(), vectors); err != nil {
		t.Fatal(err)
	}
	q := queriesOf(s.db)
	for _, c := range []struct {
		kinds  []domain.SourceKind
		prefix string
		want   []int
	}{
		{[]domain.SourceKind{domain.KindNote}, "", []int{0}},
		{[]domain.SourceKind{domain.KindNote, domain.KindPlugin}, "", []int{0, 2}},
		{[]domain.SourceKind{domain.KindNote, domain.KindFile, domain.KindPlugin}, "", []int{0, 1, 2}},
		{[]domain.SourceKind{domain.KindNote, domain.KindFile, domain.KindPlugin}, "a", []int{0}},
		{[]domain.SourceKind{domain.KindPlugin}, prefix, []int{2}},
	} {
		ids, err := q.FindCoarseCandidates(t.Context(), repoVaultA, sourcedomain.CoarseQuery{
			Recipe: recipe, Vector: seedVector(0xff), Limit: 4, Kinds: c.kinds, PathPrefix: c.prefix, PluginPrefix: prefix,
		})
		if err != nil || len(ids) != len(c.want) {
			t.Fatalf("%v, %q: %v, %v", c.kinds, c.prefix, ids, err)
		}
		for _, i := range c.want {
			if !slices.Contains(ids, chunk.FormatID(vectors[i].Chunk)) {
				t.Fatalf("missing %s in %v", vectors[i].Path, ids)
			}
		}
	}
	hits, err := q.FindLexical(t.Context(), repoVaultA, sourcedomain.LexicalQuery{
		Text: "wolf", Kinds: []domain.SourceKind{domain.KindNote, domain.KindPlugin}, PluginPrefix: prefix, Limit: 2,
	})
	if err != nil || len(hits) != 2 || hits[0].WordScore == nil || hits[1].WordScore == nil || hits[0].Path == hits[1].Path {
		t.Fatalf("mixed results: %v, %v", hits, err)
	}
}

func TestWordIndexTracksLeafTransitions(t *testing.T) {
	t.Parallel()
	leaf := []chunk.Chunk{{Text: "alpha", Length: 5}}
	parent := []chunk.Chunk{{Text: "alpha", Length: 5, Small: []chunk.Chunk{{Text: "beta", Length: 4}}}}
	for _, c := range []struct {
		event, message string
		before, after  []chunk.Chunk
	}{
		{"DELETE", "take a chunk", leaf, parent},
		{"INSERT", "index a chunk", parent, leaf},
	} {
		t.Run(c.event, func(t *testing.T) {
			s := newStore(t)
			s.cut(repoVaultA, "book", "a.epub", c.before)
			s.failOn("chunks_fts", c.event)
			err := s.db.Chunks().Repository().ReplaceChunks(t.Context(), repoVaultA, "book", "a.epub", c.after)
			wantSQLiteError(t, err, c.message)
			if got := s.count("SELECT count(*) FROM chunks_fts"); got != 1 {
				t.Fatalf("word index after rollback: %d", got)
			}
		})
	}
}

func TestPluginWriteFailuresRollBackSourceAndIndex(t *testing.T) {
	t.Parallel()
	src := chunk.Source{Path: "/plugin/example/records/one", Kind: "plugin"}
	for _, table := range []string{"sources", "titles_fts"} {
		t.Run(table, func(t *testing.T) {
			s := newStore(t)
			s.failOn(table, "INSERT")
			err := s.db.Chunks().Repository().SaveName(t.Context(), repoVaultA, src, "Title")
			wantSQLiteError(t, err, "boom")
			if got := s.count("SELECT count(*) FROM sources WHERE path = ?", src.Path); got != 0 {
				t.Errorf("sources after rollback = %d", got)
			}
		})
	}
	for _, table := range []string{"chunks_fts", "titles_fts"} {
		t.Run("delete "+table, func(t *testing.T) {
			s := newStore(t)
			repo := s.db.Chunks().Repository()
			if err := repo.SaveName(t.Context(), repoVaultA, src, "Title"); err != nil {
				t.Fatal(err)
			}
			if err := repo.ReplaceChunks(t.Context(), repoVaultA, src.Kind, src.Path, []chunk.Chunk{{Text: "wolf", Length: 4}}); err != nil {
				t.Fatal(err)
			}
			s.failOn(table, "DELETE")
			err := repo.RemoveSources(t.Context(), repoVaultA, src.Kind, []string{src.Path})
			wantSQLiteError(t, err, "boom")
			if s.count("SELECT count(*) FROM chunks_fts") != 1 || s.count("SELECT count(*) FROM titles_fts") != 1 {
				t.Error("the failed removal changed the word or title index")
			}
		})
	}
}
