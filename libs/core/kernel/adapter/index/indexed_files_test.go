package index

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/filechange"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func listIndexedFiles(t *testing.T, db *DB, after int64) []filechange.Change {
	t.Helper()
	v := getFirstVault()
	head := getFeedHead(t, db, v)
	changes, err := db.Feed().Files().ListFileChanges(t.Context(), v.ID, []string{manifest.EventFileIndexed}, after, head.Cursor.Seq, 100)
	if err != nil {
		t.Fatal(err)
	}
	return changes
}

func TestAFileIsIndexedAfterItsLastRequiredVector(t *testing.T) {
	db := openDB(t)
	ctx := t.Context()
	v := getFirstVault()
	fit(t, db, otherRecipe)
	if _, err := db.Chunks().VectorIndex().ApplyMinChunkLength(ctx, 40, otherRecipe); err != nil {
		t.Fatal(err)
	}
	cutPieces(t, db)
	pending, err := db.Chunks().Vectors().GetUnembeddedChunks(ctx, v.ID, otherRecipe, chunk.Cursor{}, 100)
	if err != nil || len(pending) != 2 {
		t.Fatalf("pending chunks: %v, %v", pending, err)
	}
	for i, piece := range pending {
		if got := listIndexedFiles(t, db, 0); len(got) != 0 {
			t.Fatalf("before vector %d the feed holds %v", i+1, got)
		}
		err := db.Chunks().Repository().SaveVectors(ctx, []chunk.Vector{{
			Chunk: piece.Chunk, Path: piece.Path, Hash: hashOf(t, db, piece.Chunk),
			Recipe: otherRecipe, Value: getPreciseBytes(getVectorForSeed(9)), Coarse: bits(9),
		}})
		if err != nil {
			t.Fatal(err)
		}
	}
	got := listIndexedFiles(t, db, 0)
	if len(got) != 1 || got[0].SourceID != getSourceID(t, db, v, "library/pages.epub") {
		t.Fatalf("indexed files: %v", got)
	}
}

func TestAFileIsIndexedByWordsWithoutAModel(t *testing.T) {
	db := openDB(t)
	saveNoteWithFrontmatter(t, db, getFirstVault(), "river.md", nil, "River")
	if got := listIndexedFiles(t, db, 0); len(got) != 1 || got[0].Path != "river.md" {
		t.Fatalf("indexed files: %v", got)
	}
}

func TestAFileWithStoredVectorsIsIndexedAgainWhenItsModelReturns(t *testing.T) {
	db := openDB(t)
	ctx := t.Context()
	index := db.Chunks().VectorIndex()
	fit(t, db, otherRecipe)
	if _, err := index.ApplyMinChunkLength(ctx, 0, otherRecipe); err != nil {
		t.Fatal(err)
	}
	embedPieces(t, db, otherRecipe)
	fit(t, db, "new-model")
	if _, err := index.ApplyMinChunkLength(ctx, 0, "new-model"); err != nil {
		t.Fatal(err)
	}
	before := getFeedHead(t, db, getFirstVault()).Cursor.Seq
	fit(t, db, otherRecipe)
	if _, err := index.ApplyMinChunkLength(ctx, 0, otherRecipe); err != nil {
		t.Fatal(err)
	}
	if got := listIndexedFiles(t, db, before); len(got) != 1 || got[0].Path != "library/pages.epub" {
		t.Fatalf("indexed files after restoring the model: %v", got)
	}
}
