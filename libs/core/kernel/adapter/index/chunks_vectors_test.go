package index

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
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

func TestAChunkTooFarFromTheQueryIsNoAnswer(t *testing.T) {
	t.Parallel()
	// A nearest-neighbor query returns k rows regardless of distance. A chunk
	// farther than the floor is not a match.
	ctx := t.Context()
	db := openDB(t)
	book(t, db, getFirstVault(), "library/first.epub", 0x00)
	queries := queriesOf(db)

	far, err := queries.FindNearest(ctx, getFirstVault().ID, sourcedomain.NearestQuery{Recipe: "model", Vector: getVectorForSeed(0xff), Limit: 10, Floor: search.DefaultFloor})
	if err != nil {
		t.Fatal(err)
	}
	if len(far) != 0 {
		t.Errorf("a vault pointing the other way answered with %v", far)
	}

	// The same vault, queried with a vector it contains.
	val, err := queries.FindNearest(ctx, getFirstVault().ID, sourcedomain.NearestQuery{Recipe: "model", Vector: getVectorForSeed(0x00), Limit: 10, Floor: search.DefaultFloor})
	if err != nil {
		t.Fatal(err)
	}
	if len(val) != 2 {
		t.Errorf("%d answers, want the book's two small chunks", len(val))
	}
}

func TestTheFullPrecisionVectorsDecideTheOrder(t *testing.T) {
	t.Parallel()
	// The two representations of a chunk are written separately here, so the bits
	// and the full-precision vectors disagree. The coarse pass keeps several
	// times the requested count, and the result is the chunk that the full
	// vectors rank first.
	ctx := t.Context()
	db := openDB(t)
	cutInto(t, db, getFirstVault(), "library/coarse.epub", "the passage the bits prefer")
	cutInto(t, db, getFirstVault(), "library/true.epub", "the passage the vectors prefer")

	unembedded := getTwoUnembedded(t, db)
	for _, p := range unembedded {
		var vec chunk.Vector
		if p.Path == "library/coarse.epub" {
			vec = chunk.Vector{
				Chunk: p.Chunk, Hash: hashOf(t, db, p.Chunk), Recipe: "model",
				Coarse: bits(0xff), Value: getPreciseBytes(getVectorForSeed(0xfe)),
			}
		} else {
			vec = chunk.Vector{
				Chunk: p.Chunk, Hash: hashOf(t, db, p.Chunk), Recipe: "model",
				Coarse: bits(0xfe), Value: getPreciseBytes(getVectorForSeed(0xff)),
			}
		}
		if err := db.Chunks().Repository().SaveVectors(ctx, []chunk.Vector{vec}); err != nil {
			t.Fatal(err)
		}
	}

	data, err := queriesOf(db).FindNearest(ctx, getFirstVault().ID, sourcedomain.NearestQuery{Recipe: "model", Vector: getVectorForSeed(0xff), Limit: 1, Floor: search.DefaultFloor})
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 1 {
		t.Fatalf("%d answers, want the one that was asked for", len(data))
	}
	if data[0].Path != "library/true.epub" {
		t.Errorf("the answer is %s, which is the one the bits put first", data[0].Path)
	}
}

// A vector outlives the chunk it was created for.
//
// Chunk ids are renumbered by every split and every index rebuild. Vectors are
// keyed by the text they were made from, so a vault whose rows are all deleted
// and recreated does not recompute them.
func TestAVectorIsCachedByTheTextItWasMadeFrom(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)
	cutInto(t, db, getFirstVault(), "library/kept.epub", "the passage that was paid for")

	unembedded, err := db.Chunks().Vectors().GetUnembeddedChunks(ctx, getFirstVault().ID, "model", chunk.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(unembedded) == 0 {
		t.Fatal("nothing needs a vector")
	}

	text := "the passage that was paid for"
	sum := sha256.Sum256([]byte(text))
	value := getPreciseBytes(getVectorForSeed(0x11))
	if err := db.Chunks().Repository().SaveVectors(ctx, []chunk.Vector{{
		Chunk: unembedded[0].Chunk, Hash: sum[:], Recipe: "a recipe",
		Coarse: bits(0x11), Value: value,
	}}); err != nil {
		t.Fatal(err)
	}

	// Everything a rebuild affects: the chunks, their vectors, the coarse index.
	for _, statement := range []string{`DELETE FROM sources`, `DELETE FROM chunks_vec`} {
		if _, err := db.write.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks_vec`); got != 0 {
		t.Fatalf("%d vectors survived a rebuild of the chunks, want none", got)
	}

	retained, err := db.Chunks().Vectors().GetKeptVectors(ctx, "a recipe", [][]byte{sum[:]})
	if err != nil {
		t.Fatal(err)
	}
	if len(retained) != 1 {
		t.Fatalf("the index kept %d vectors for text it paid for, want 1", len(retained))
	}
	if got := retained[hex.EncodeToString(sum[:])]; !bytes.Equal(got, value) {
		t.Errorf("what was kept is %d bytes, want the %d that were paid for", len(got), len(value))
	}

	// Another recipe is another vector, and this one was never made.
	other, err := db.Chunks().Vectors().GetKeptVectors(ctx, "another recipe", [][]byte{sum[:]})
	if err != nil {
		t.Fatal(err)
	}
	if len(other) != 0 {
		t.Errorf("a vector made under one recipe answered for another: %v", other)
	}
}

// One model's vectors are not answers to another model's question.
//
// Two models of the same width write blobs of the same size, and a rerank that
// reads both is comparing directions two models chose for themselves. The
// similarity means nothing and the floor lets it through.
func TestAVectorOfAnotherModelIsNoAnswer(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)
	cutInto(t, db, getFirstVault(), "library/first.epub", "a passage two models read")
	queries := queriesOf(db)

	unembedded, err := queries.GetUnembeddedChunks(ctx, getFirstVault().ID, "another-model", chunk.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(unembedded) == 0 {
		t.Fatal("nothing needs a vector from the other model")
	}
	made := make([]chunk.Vector, 0, len(unembedded))
	for _, p := range unembedded {
		made = append(made, chunk.Vector{
			Chunk: p.Chunk, Hash: hashOf(t, db, p.Chunk), Recipe: "another-model",
			Coarse: bits(0x00), Value: getPreciseBytes(getVectorForSeed(0x00)),
		})
	}
	if err := db.Chunks().Repository().SaveVectors(ctx, made); err != nil {
		t.Fatal(err)
	}

	// The coarse pass matches because the bits are present. The follow-up
	// full-precision query is model-specific, and this vector belongs to another model.
	itemVal, err := queries.FindNearest(ctx, getFirstVault().ID, sourcedomain.NearestQuery{Recipe: "model", Vector: getVectorForSeed(0x00), Limit: 10, Floor: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if len(itemVal) != 0 {
		t.Errorf("a query of one model was answered by another model's vectors: %v", itemVal)
	}

	// Queried with the model that created them, the same rows match.
	its, err := queries.FindNearest(ctx, getFirstVault().ID, sourcedomain.NearestQuery{Recipe: "another-model", Vector: getVectorForSeed(0x00), Limit: 10, Floor: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if len(its) == 0 {
		t.Error("a model's own vectors did not answer its own question")
	}
}

// Text a source stopped containing removes its vector; a removed source removes nothing.
// A split knows which text the source held before and not now. A source the
// vault does not list is ambiguous: an unreadable folder looks like deleted
// files, and recomputing the vector is costly.
// files were deleted, and recomputing the vector is costly.
func TestTextThatWentConsumesItsVectorAndASourceThatWentDoesNot(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)
	cutInto(t, db, getFirstVault(), "library/edited.epub", "a passage that will be rewritten")
	cutInto(t, db, getFirstVault(), "library/gone.epub", "a passage in a book that goes")

	saveVectorPerChunk(t, db)
	if got := countRows(t, db, `SELECT COUNT(*) FROM vectors`); got != 2 {
		t.Fatalf("%d vectors were kept, want 2", got)
	}

	// The book that went from the vault.
	if err := db.Chunks().Repository().RemoveSources(ctx, getFirstVault().ID, "book", []string{"library/gone.epub"}); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM vectors`); got != 2 {
		t.Errorf("%d vectors are left after a source went, want both kept", got)
	}

	// The book that was rewritten.
	cutInto(t, db, getFirstVault(), "library/edited.epub", "a passage as it is written now")
	if got := countRows(t, db, `SELECT COUNT(*) FROM vectors`); got != 1 {
		t.Errorf("%d vectors are left after the text was replaced, want 1", got)
	}
}

// One vector serves every chunk containing that text.
//
// Two sources can contain the same passage, and a vector is created once per
// text. A source that stops containing it does not affect the others.
func TestAVectorStaysWhileAnyChunkStillContainsItsText(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)
	shared := "the same passage, standing in two books"
	cutInto(t, db, getFirstVault(), "library/one.epub", shared)
	cutInto(t, db, getFirstVault(), "library/two.epub", shared)

	saveVectorPerChunk(t, db)
	// One text, one vector, regardless of which chunk requested it.
	if got := countRows(t, db, `SELECT COUNT(*) FROM vectors`); got != 1 {
		t.Fatalf("%d vectors were kept for one text, want 1", got)
	}

	// One book rewritten; the other still holds the passage.
	cutInto(t, db, getFirstVault(), "library/one.epub", "something else entirely")

	sum := sha256.Sum256([]byte(shared))
	retained, err := db.Chunks().Vectors().GetKeptVectors(ctx, "model", [][]byte{sum[:]})
	if err != nil {
		t.Fatal(err)
	}
	if len(retained) != 1 {
		t.Error("the vector for text a book still holds was taken out")
	}
}

// Vectors carried in under an older name of the same model are taken up.
//
// A migration that carries vectors forward has only the model and the
// dimension recorded in the rows it reads. The recipe in use adds more
// information: when the model and dimension match, the migrated vectors were
// created by the model currently in use and are not recomputed.
