package index

import (
	"context"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestStaleQueries_FileRecipeAndModelKeys(t *testing.T) {
	// Three keys, because three different things go out of date and each one is
	// repaired by different work: the file, the recipe that read it, and the
	// model the vectors came from.
	ctx := t.Context()
	db := openDB(t)
	queries := queriesOf(db)

	// The file: a source the index holds and has not cut.
	if err := db.Chunks().SaveSource(ctx, getFirstVault().ID, chunk.Source{
		Path: "library/uncut.epub", Kind: "book", Size: 10, MTime: 1,
	}); err != nil {
		t.Fatal(err)
	}
	book(t, db, getFirstVault(), "library/cut.epub", 0x00)
	book(t, db, getSecond(), "library/other.epub", 0xff)

	uncut, err := queries.GetUnchunkedSources(ctx, getFirstVault().ID, "book", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(uncut) != 1 || uncut[0] != "library/uncut.epub" {
		t.Errorf("what has not been cut is %v, want the one uncut book", uncut)
	}

	// The recipe: the same books read by a reader that has since changed.
	byOther, err := queries.GetSourcesWithOtherRecipe(ctx, getFirstVault().ID, "book", []string{"epub-2"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(byOther) != 2 {
		t.Errorf("%v were extracted by a recipe other than epub-2, want both books", byOther)
	}
	for _, path := range byOther {
		if strings.Contains(path, "other") {
			t.Errorf("the first vault answered with %s, which belongs to the second", path)
		}
	}
	same, err := queries.GetSourcesWithOtherRecipe(ctx, getFirstVault().ID, "book", []string{"epub"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(same) != 1 || same[0] != "library/uncut.epub" {
		t.Errorf("%v were extracted by a recipe other than epub, want only the one with none", same)
	}

	// The model: chunks whose vectors were made by a different one.
	unembedded, err := queries.GetUnembeddedChunks(ctx, getFirstVault().ID, "another-model", chunk.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(unembedded) != 2 {
		t.Errorf("%d chunks need a vector from another model, want the two small chunks", len(unembedded))
	}
	for _, p := range unembedded {
		if !strings.HasPrefix(p.Path, "library/cut") {
			t.Errorf("the first vault answered with %s", p.Path)
		}
	}
	if isDone, err := queries.GetUnembeddedChunks(ctx, getFirstVault().ID, "model", chunk.Cursor{}, 10); err != nil {
		t.Fatal(err)
	} else if len(isDone) != 0 {
		t.Errorf("%d chunks need a vector from the model that made theirs", len(isDone))
	}
}

func TestGetUnembeddedChunks_ResumesFromLastID(t *testing.T) {
	// A vault holds more chunks than one batch; the query is repeated with the
	// last id of the previous batch.
	ctx := t.Context()
	db := openDB(t)
	book(t, db, getFirstVault(), "library/first.epub", 0x00)
	if _, err := db.write.ExecContext(ctx, `DELETE FROM vectors`); err != nil {
		t.Fatal(err)
	}

	queries := queriesOf(db)
	firstBatch, err := queries.GetUnembeddedChunks(ctx, getFirstVault().ID, "model", chunk.Cursor{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(firstBatch) != 1 {
		t.Fatalf("a batch of one gave %d", len(firstBatch))
	}
	next, err := queries.GetUnembeddedChunks(ctx, getFirstVault().ID, "model", chunk.Cursor{MTime: firstBatch[0].MTime, Source: firstBatch[0].Source, Chunk: firstBatch[0].Chunk}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(next) != 1 || next[0].Chunk == firstBatch[0].Chunk {
		t.Errorf("asking again from %d gave %+v", firstBatch[0].Chunk, next)
	}
}

func TestTheChildKeyOfAChunkIsIndexed(t *testing.T) {
	// A cascade finds children by their foreign key and scans the whole table for
	// every removed parent when that key has no index. A query plan does not show
	// this: the delete runs as a subprogram of the parent's, so the test checks
	// the schema.
	ctx := t.Context()
	db := openDB(t)

	for column, want := range map[string]string{"parent_id": "chunks_by_parent", "source_id": "chunks_by_source"} {
		if !hasLeadingColumn(ctx, t, db, "chunks", column) {
			t.Errorf("no index of chunks leads with %s, so %s is missing", column, want)
		}
	}
}

func hasLeadingColumn(ctx context.Context, t *testing.T, db *DB, table, column string) bool {
	t.Helper()
	rows, err := db.read.QueryContext(ctx,
		`SELECT i.name FROM pragma_index_list(?) i
		 JOIN pragma_index_info(i.name) c
		 WHERE c.seqno = 0 AND c.name = ?`, table, column)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Error(err)
		}
	}()
	found := rows.Next()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return found
}

// How far embedding has got, and what is left to embed, are two answers about
// one population. They have to agree on which chunks that is, or the total is
// never reached and a bar stops short of the end for ever.
func TestHowFarAndWhatIsLeftAgreeOnWhatIsCounted(t *testing.T) {
	ctx := t.Context()
	db := openDB(t)
	vault := getFirstVault()

	if err := db.Chunks().SaveSource(ctx, vault.ID, chunk.Source{
		Path: "library/one.epub", Kind: "book", Size: 1000, MTime: 1,
		ContentHash: "hash-one", Recipe: "epub",
	}); err != nil {
		t.Fatal(err)
	}
	// Two large chunks, each holding two small ones. Only the small ones ever
	// carry a vector.
	large := make([]chunk.Chunk, 0, 2)
	for _, item := range []int{0, 100} {
		large = append(large, chunk.Chunk{
			Start: item, Length: 100, Location: "chapter",
			Text: "whole",
			Small: []chunk.Chunk{
				{Start: item, Length: 50, Text: "first half"},
				{Start: item + 50, Length: 50, Text: "second half"},
			},
		})
	}
	if err := db.Chunks().ReplaceChunks(ctx, vault.ID, "book", "library/one.epub", large); err != nil {
		t.Fatal(err)
	}

	target, embedded, err := db.ChunkVectors().GetProgress(ctx, vault.ID, "model")
	if err != nil {
		t.Fatal(err)
	}
	unembedded, err := db.ChunkVectors().GetUnembeddedChunks(ctx, vault.ID, "model", chunk.Cursor{}, 1000)
	if err != nil {
		t.Fatal(err)
	}

	if embedded != 0 {
		t.Errorf("nothing is embedded yet, and %d are counted", embedded)
	}
	// Invariant: every chunk either has a vector or is awaiting one.
	if int(target) != int(embedded)+len(unembedded) {
		t.Errorf("%d held is not %d embedded and %d unembedded", target, embedded, len(unembedded))
	}

	saveSeededVectors(t, db, vault, 1)

	target, embedded, err = db.ChunkVectors().GetProgress(ctx, vault.ID, "model")
	if err != nil {
		t.Fatal(err)
	}
	unembedded, err = db.ChunkVectors().GetUnembeddedChunks(ctx, vault.ID, "model", chunk.Cursor{}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(unembedded) != 0 {
		t.Errorf("%d still need a vector", len(unembedded))
	}
	// The embedded count equals the total; a count that stays below it is the
	// defect under test.
	if target != embedded {
		t.Errorf("%d held, %d embedded", target, embedded)
	}
	if target == 0 {
		t.Error("nothing was counted at all")
	}
}

func cutInto(t *testing.T, db *DB, vault domain.Vault, path string, texts ...string) {
	t.Helper()
	ctx := t.Context()

	if err := db.Chunks().SaveSource(ctx, vault.ID, chunk.Source{
		Path: path, Kind: "book", Size: 1000, MTime: 1, ContentHash: "hash-" + path, Recipe: "epub",
	}); err != nil {
		t.Fatal(err)
	}
	cutChunks := make([]chunk.Chunk, 0, len(texts))
	for i, text := range texts {
		cutChunks = append(cutChunks, chunk.Chunk{
			Start: i * 100, Length: 100, Text: path + " " + text,
			Small: []chunk.Chunk{{Start: i * 100, Length: 50, Text: text}},
		})
	}
	if err := db.Chunks().ReplaceChunks(ctx, vault.ID, "book", path, cutChunks); err != nil {
		t.Fatal(err)
	}
}
