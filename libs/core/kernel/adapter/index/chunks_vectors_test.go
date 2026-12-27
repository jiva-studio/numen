package index

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
)

// TestAChunkThatWentIsSavedNoVectorAndStopsNothing checks that a save re-splitting
// a note while a pass is embedding chunks that were pending does not stop the pass.
func TestAChunkThatWentIsSavedNoVectorAndStopsNothing(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)

	cutInto(t, db, getFirstVault(), "library/kept.epub", "kept passage")
	cutInto(t, db, getFirstVault(), "library/recut.epub", "the passage as it was")

	// What a pass is given, before anything moves under it.
	unembedded, err := db.Chunks().Vectors().GetUnembeddedChunks(ctx, getFirstVault().ID, "model", chunk.Cursor{}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(unembedded) != 2 {
		t.Fatalf("%d chunks need a vector, want the two that were cut", len(unembedded))
	}

	cutInto(t, db, getFirstVault(), "library/recut.epub", "the passage as it is now")

	vectors := make([]chunk.Vector, 0, len(unembedded))
	for _, p := range unembedded {
		vectors = append(vectors, chunk.Vector{
			Chunk: p.Chunk, Hash: hashOf(t, db, p.Chunk), Recipe: "model",
			Value: bits(1), Coarse: bits(1),
		})
	}
	if err := db.Chunks().Repository().SaveVectors(ctx, vectors); err != nil {
		t.Fatalf("a chunk that went stopped the pass: %v", err)
	}

	// Both halves of a vector follow the chunk: the one still held carries
	// both, the one that went carries neither.
	var removed int
	for _, p := range unembedded {
		target := countRows(t, db, `SELECT count(*) FROM chunks WHERE id = ?`, p.Chunk)
		if target == 0 {
			removed++
		}
		if got := countRows(t, db,
			`SELECT count(*) FROM chunks_vec WHERE chunk_id = ?`, p.Chunk); got != target {
			t.Errorf("chunk %d has count %d in %d coarse index rows",
				p.Chunk, target, got)
		}
		if got := countRows(t, db, `SELECT count(*) FROM chunks c
		                            JOIN vectors v ON v.hash = unhex(c.hash) AND v.recipe = ?
		                            WHERE c.id = ?`, testRecipe, p.Chunk); got != target {
			t.Errorf("chunk %d has count %d in %d vector rows",
				p.Chunk, target, got)
		}
	}
	if removed != 1 {
		t.Fatalf("%d of the chunks the pass was given went, want the one that was cut again", removed)
	}
}

// Vectors carried in under an older name of the same model are taken up.
//
// A migration that carries vectors forward has only the model and the
// dimension recorded in the rows it reads. The recipe in use adds more
// information: when the model and dimension match, the migrated vectors were
// created by the model currently in use and are not recomputed.
