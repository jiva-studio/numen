package index

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func saveRecognizedSource(t *testing.T, db *DB, vault domain.Vault, path, hash string) {
	t.Helper()

	if err := db.Chunks().Repository().SaveSource(t.Context(), vault.ID, chunk.Source{
		Path: path, Kind: "book", Size: 1000, MTime: 1, ContentHash: hash, Producer: "ocr",
	}); err != nil {
		t.Fatal(err)
	}
}

// What a scan sweeps is its own vault. A source read in another vault is that
// vault's, and this answer holds none of it.
func TestRecognizedStaysInsideItsVault(t *testing.T) {
	t.Parallel()
	db := openDB(t)

	saveRecognizedSource(t, db, getFirstVault(), "library/first.pdf", "hash-first")
	saveRecognizedSource(t, db, getSecond(), "library/second.pdf", "hash-second")
	book(t, db, getFirstVault(), "library/plain.epub", 1)

	for _, c := range []struct {
		vault domain.Vault
		want  chunk.SourceText
	}{
		{getFirstVault(), chunk.SourceText{Path: "library/first.pdf", Producer: "ocr", ContentHash: "hash-first"}},
		{getSecond(), chunk.SourceText{Path: "library/second.pdf", Producer: "ocr", ContentHash: "hash-second"}},
	} {
		found, err := db.Chunks().Files().GetRecognizedSources(t.Context(), c.vault.ID, "book")
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != 1 || found[0] != c.want {
			t.Errorf("%s answers with %v, want only %v", c.vault.Name, found, c.want)
		}
	}
}

func saveSectionedBook(t *testing.T, db *DB, vault domain.Vault, path string) {
	t.Helper()
	ctx := t.Context()
	chunks := db.Chunks().Repository()

	if err := chunks.SaveSource(ctx, vault.ID, chunk.Source{
		Path: path, Kind: "book", Size: 1000, MTime: 1, ContentHash: "hash-" + path, Recipe: "pdf",
	}); err != nil {
		t.Fatal(err)
	}
	cutChunks := []chunk.Chunk{
		{
			Start: 0, Length: 100, Location: "Madhavendra Puri",
			Opens: []string{"Madhavendra Puri"},
			Text:  "Madhavendra Puri appeared in the fourteenth century.",
			Small: []chunk.Chunk{{Start: 0, Length: 100, Text: "Madhavendra Puri appeared."}},
		},
		{
			Start: 100, Length: 100, Location: "The Disciplic Succession",
			Opens: []string{"The Disciplic Succession"},
			Text: "Madhavendra Puri was the disciple of Laksmipati. " +
				"Madhavendra Puri's disciples included Isvara Puri. " +
				"Madhavendra Puri is said to be. Madhavendra Puri again.",
			Small: []chunk.Chunk{{
				Start: 100, Length: 100,
				Text: "Madhavendra Puri was the disciple of Laksmipati. " +
					"Madhavendra Puri's disciples included Isvara Puri. " +
					"Madhavendra Puri is said to be. Madhavendra Puri again.",
			}},
		},
		{
			Start: 200, Length: 100, Location: "Alice Fenn",
			Opens: []string{"Alice Fenn"},
			Text:  "Alice Fenn met him at the far end of the site.",
			Small: []chunk.Chunk{{Start: 200, Length: 100, Text: "Alice Fenn met him."}},
		},
	}
	if err := chunks.ReplaceChunks(ctx, vault.ID, "book", path, cutChunks); err != nil {
		t.Fatal(err)
	}
}

func TestASectionIsFoundByItsName(t *testing.T) {
	t.Parallel()
	// The word-search half returns the paragraph that mentions the name most often,
	// not the section about it.
	ctx := t.Context()
	db := openDB(t)
	saveSectionedBook(t, db, getFirstVault(), "library/chaitanya.pdf")
	queries := queriesOf(db)

	lexical, err := queries.FindLexical(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "Madhavendra Puri", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(lexical) == 0 {
		t.Fatal("the words half found nothing")
	}
	if lexical[0].Start == 0 {
		t.Fatal("the words half already answers with the section, and this proves nothing")
	}

	named, err := queries.GetNamedSections(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "Madhavendra Puri", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(named) == 0 {
		t.Fatal("the names half found no section")
	}
	if named[0].Start != 0 {
		t.Errorf("the section came back at %d, and it begins at 0", named[0].Start)
	}
	if named[0].PlaceLabel != "Madhavendra Puri" {
		t.Errorf("the section came back as %q", named[0].PlaceLabel)
	}
	if named[0].ChunkID == "" {
		t.Error("the section names no chunk, so nothing can be merged on it")
	}
}

func TestOnlyTheChunkThatOpensASectionCarriesItsName(t *testing.T) {
	t.Parallel()
	// A small chunk positioned where a section begins is inside the chunk that
	// opens it. One section named twice produces two answers, and the second answer
	// is the same location.
	ctx := t.Context()
	db := openDB(t)
	saveSectionedBook(t, db, getFirstVault(), "library/chaitanya.pdf")

	named, err := db.Chunks().Search().GetNamedSections(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "Madhavendra Puri", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(named) != 1 {
		t.Fatalf("%d sections came back, want the one", len(named))
	}
}

func TestASectionNamePreservesWithTheSourceItCameFrom(t *testing.T) {
	t.Parallel()
	// A chunk id is reused by the next chunk that needs one, so a name
	ctx := t.Context()
	db := openDB(t)
	chunks := db.Chunks().Repository()

	if err := chunks.SaveSource(ctx, getFirstVault().ID, chunk.Source{
		Path: "library/gone.pdf", Kind: "book", Size: 1000, MTime: 1, ContentHash: "hash-gone", Recipe: "pdf",
	}); err != nil {
		t.Fatal(err)
	}
	if err := chunks.ReplaceChunks(ctx, getFirstVault().ID, "book", "library/gone.pdf", []chunk.Chunk{{
		Start: 0, Length: 100, Location: "Thermodynamics",
		Opens: []string{"Thermodynamics"},
		Text:  "Heat moves one way.",
		Small: []chunk.Chunk{{Start: 0, Length: 100, Text: "Heat moves one way."}},
	}}); err != nil {
		t.Fatal(err)
	}
	if err := chunks.RemoveSources(ctx, getFirstVault().ID, "book", []string{"library/gone.pdf"}); err != nil {
		t.Fatal(err)
	}

	// The next book's chunks take the numbers the first one left, and this book
	// names no section of its own to write over them.
	if err := chunks.SaveSource(ctx, getFirstVault().ID, chunk.Source{
		Path: "library/next.pdf", Kind: "book", Size: 1000, MTime: 1, ContentHash: "hash-next", Recipe: "pdf",
	}); err != nil {
		t.Fatal(err)
	}
	if err := chunks.ReplaceChunks(ctx, getFirstVault().ID, "book", "library/next.pdf", []chunk.Chunk{{
		Start: 0, Length: 100, Location: "Whales",
		Text:  "A whale breathes air.",
		Small: []chunk.Chunk{{Start: 0, Length: 100, Text: "A whale breathes air."}},
	}}); err != nil {
		t.Fatal(err)
	}

	named, err := db.Chunks().Search().GetNamedSections(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "Thermodynamics", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(named) != 0 {
		t.Errorf("a name of a source that is gone answers with %+v", named)
	}
}

func TestASectionSplitAwayIsNotFoundByItsName(t *testing.T) {
	t.Parallel()
	// A chunk keeps its row through a split when its content is unchanged, so a
	// name is not removed with the chunk. A section that was removed but still
	// matches by name returns a passage opening where nothing begins.
	ctx := t.Context()
	db := openDB(t)
	saveSectionedBook(t, db, getFirstVault(), "library/chaitanya.pdf")

	// Cut again, and this time nothing opens a section.
	if err := db.Chunks().Repository().ReplaceChunks(ctx, getFirstVault().ID, "book", "library/chaitanya.pdf",
		[]chunk.Chunk{{
			Start: 0, Length: 100, Location: "Madhavendra Puri",
			Text:  "Madhavendra Puri appeared in the fourteenth century.",
			Small: []chunk.Chunk{{Start: 0, Length: 100, Text: "Madhavendra Puri appeared."}},
		}}); err != nil {
		t.Fatal(err)
	}

	named, err := db.Chunks().Search().GetNamedSections(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "Madhavendra Puri", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(named) != 0 {
		t.Errorf("%d sections came back from a source that names none", len(named))
	}
}

func TestASectionSurvivesTheWayASourceIsHandedOver(t *testing.T) {
	t.Parallel()
	// A source is written through the port, which is a second shape of a chunk
	// and a place a field is dropped in silence. Everything below here can be
	// right and a section still be unfindable.
	ctx := t.Context()
	db := openDB(t)

	if err := db.Chunks().Sources().SaveExtraction(ctx, getFirstVault().ID, domain.SourceChunks{
		Source: domain.Source{
			FileStat: domain.FileStat{
				Path: "library/chaitanya.pdf", Kind: domain.KindFile, Size: 1000, ModTime: getWalkedTime(),
			},
			ContentHash: "hash",
			Recipe:      "pdf",
		},
		Chunks: []domain.Chunk{{
			Start: 0, Length: 60, Location: "Madhavendra Puri",
			Opens: []string{"Madhavendra Puri"},
			Text:  "Madhavendra Puri appeared in the fourteenth century.",
			Small: []domain.Chunk{{Start: 0, Length: 60, Text: "Madhavendra Puri appeared."}},
		}},
	}); err != nil {
		t.Fatal(err)
	}

	named, err := db.Chunks().Search().GetNamedSections(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "Madhavendra Puri", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(named) != 1 {
		t.Fatalf("%d sections came back, want the one the source names", len(named))
	}
	if named[0].Start != 0 {
		t.Errorf("the section came back at %d, and it begins at 0", named[0].Start)
	}
}

func getTwoUnembedded(t *testing.T, db *DB) []chunk.Record {
	t.Helper()
	unembedded, err := db.Chunks().Vectors().GetUnembeddedChunks(t.Context(), getFirstVault().ID, "model", chunk.Cursor{}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(unembedded) != 2 {
		t.Fatalf("%d chunks need a vector, want two", len(unembedded))
	}
	return unembedded
}

func saveVectorPerChunk(t *testing.T, db *DB) {
	t.Helper()
	unembedded := getTwoUnembedded(t, db)
	made := make([]chunk.Vector, 0, len(unembedded))
	for _, p := range unembedded {
		made = append(made, chunk.Vector{
			Chunk: p.Chunk, Hash: hashOf(t, db, p.Chunk), Recipe: "model",
			Coarse: bits(0x00), Value: getPreciseBytes(getVectorForSeed(0x00)),
		})
	}
	if err := db.Chunks().Repository().SaveVectors(t.Context(), made); err != nil {
		t.Fatal(err)
	}
}
