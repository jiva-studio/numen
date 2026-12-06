package index

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func getFirstVault() domain.Vault { return domain.Vault{ID: "01FIRST", Name: "first", Path: "/first"} }

func getSecond() domain.Vault { return domain.Vault{ID: "01SECOND", Name: "second", Path: "/second"} }

func bits(seed byte) []byte {
	b := make([]byte, 128)
	for i := range b {
		b[i] = seed
	}
	return b
}

func getVectorForSeed(seed byte) []float32 {
	v := make([]float32, 1024)
	for i := range v {
		v[i] = -1
		if seed&(1<<(7-uint(i)%8)) != 0 {
			v[i] = 1
		}
	}
	return v
}

func getPreciseBytes(v []float32) []byte {
	q := vector.QuantizeBytes(vector.Normalize(v))
	out := make([]byte, len(q))
	for i, x := range q {
		out[i] = checkedint.ReinterpretByte(x)
	}
	return out
}

func newMigratedTemplate() *vaulttest.Template {
	return vaulttest.NewTemplate(func(ctx context.Context, path string) error {
		db, err := Open(ctx, path)
		if err != nil {
			return err
		}
		return db.Close()
	})
}

func openDB(t *testing.T) *DB {
	t.Helper()
	return openDBAt(t, filepath.Join(t.TempDir(), "index.db"))
}

func openDBAt(t *testing.T, path string) *DB {
	t.Helper()
	newMigratedTemplate().CopyTo(t, path)
	db, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)

	for _, v := range []domain.Vault{getFirstVault(), getSecond()} {
		if err := db.Vaults().Register(t.Context(), v.ID); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func book(t *testing.T, db *DB, vault domain.Vault, path string, seed byte) {
	t.Helper()
	cutBook(t, db, vault, path)
	saveSeededVectors(t, db, vault, seed)
}

func cutBook(t *testing.T, db *DB, vault domain.Vault, path string) {
	t.Helper()
	ctx := t.Context()
	chunks := db.Chunks()

	stem := strings.TrimSuffix(filepath.Base(path), ".epub")
	if err := chunks.SaveSource(ctx, vault.ID, chunk.Source{
		Path: path, Kind: "book", Size: 1000, MTime: 1, ContentHash: "hash-" + path, Recipe: "epub",
	}); err != nil {
		t.Fatal(err)
	}
	if err := chunks.ReplaceChunks(ctx, vault.ID, "book", path, []chunk.Chunk{{
		Start: 0, Length: 100, Location: "chapter 1",
		Text: stem + " opening " + stem + " middle",
		Small: []chunk.Chunk{
			{Start: 0, Length: 50, Text: stem + " opening"},
			{Start: 50, Length: 50, Text: stem + " middle"},
		},
	}}); err != nil {
		t.Fatal(err)
	}
}

// testRecipe is the one recipe these tests embed under. A vector is kept under
// the recipe that made it, so a question about one names it.
const testRecipe = "model"

func saveSeededVectors(t *testing.T, db *DB, vault domain.Vault, seed byte) {
	t.Helper()
	ctx := t.Context()

	unembedded, err := db.ChunkVectors().GetUnembeddedChunks(ctx, vault.ID, "model", chunk.Cursor{}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	vectors := make([]chunk.Vector, 0, len(unembedded))
	for _, p := range unembedded {
		vectors = append(vectors, chunk.Vector{
			Chunk: p.Chunk, Hash: hashOf(t, db, p.Chunk), Recipe: "model",
			Value: getPreciseBytes(getVectorForSeed(seed)), Coarse: bits(seed),
		})
	}
	if err := db.Chunks().SaveVectors(ctx, vectors); err != nil {
		t.Fatal(err)
	}
}

func hashOf(t *testing.T, db *DB, chunk int64) []byte {
	t.Helper()

	var target string
	if err := db.write.QueryRowContext(t.Context(),
		`SELECT hash FROM chunks WHERE id = ?`, chunk).Scan(&target); err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(target)
	if err != nil || len(raw) == 0 {
		// A fixture that stored no text still needs a key of its own.
		sum := sha256.Sum256([]byte(strconv.FormatInt(chunk, 10)))
		return sum[:]
	}
	return raw
}

func countRows(t *testing.T, db *DB, statement string, args ...any) int {
	t.Helper()
	var n int
	if err := db.read.QueryRowContext(t.Context(), statement, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestTheCoarsePassStaysInsideItsVault(t *testing.T) {
	// A nearest-neighbor search answers with the whole table's best k. Both
	// vaults are seeded near enough to either query to be an answer, and each
	// query is the other vault's own vector, so the wrong vault's rows are the
	// nearer ones and a lost filter puts them first.
	ctx := t.Context()
	db := openDB(t)
	book(t, db, getFirstVault(), "library/first.epub", 0xfe)
	book(t, db, getSecond(), "library/second.epub", 0xff)

	queries := queriesOf(db)

	nearVal := func(vault domain.Vault, seed byte) []domain.SearchResult {
		matches, err := queries.FindNearest(ctx, vault.ID, sourcedomain.NearestQuery{Recipe: "model", Vector: getVectorForSeed(seed), Limit: 10, Floor: search.DefaultFloor})
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) == 0 {
			t.Fatalf("%s answered nothing at all", vault.Name)
		}
		return matches
	}

	// Queried with the second vault's vector, the first vault must still
	// return its own passages.
	for _, m := range nearVal(getFirstVault(), 0xff) {
		if !strings.HasPrefix(m.Path, "library/first") {
			t.Errorf("the first vault answered with %s, which belongs to the second", m.Path)
		}
	}
	for _, m := range nearVal(getSecond(), 0xfe) {
		if !strings.HasPrefix(m.Path, "library/second") {
			t.Errorf("the second vault answered with %s, which belongs to the first", m.Path)
		}
	}
}

func TestASearchByWordsStaysInsideItsVault(t *testing.T) {
	// One database holds every vault, and a full-text match runs across the
	// whole table: the vault is a filter on the match, and a query that forgets
	// it answers with another vault's passages.
	ctx := t.Context()
	db := openDB(t)
	book(t, db, getFirstVault(), "library/first.epub", 0x00)
	book(t, db, getSecond(), "library/second.epub", 0xff)

	queries := queriesOf(db)

	// "opening" is in both vaults, so what separates them is the filter.
	shared, err := queries.FindLexical(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "opening", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(shared) == 0 {
		t.Fatal("the first vault answered nothing at all")
	}
	for _, p := range shared {
		if !strings.HasPrefix(p.Path, "library/first") {
			t.Errorf("the first vault answered with %s, which belongs to the second", p.Path)
		}
	}

	// A word only the other vault holds is not in this one.
	leaked, err := queries.FindLexical(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "second", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(leaked) != 0 {
		t.Errorf("the first vault answered with %+v, which is the second's word", leaked)
	}
}

func TestAHitReachesBackAsTheChunkThatIsRead(t *testing.T) {
	// A small chunk is searched and the large chunk enclosing it is read, so a
	// result arrives with enough text around it to be understood.
	ctx := t.Context()
	db := openDB(t)
	book(t, db, getFirstVault(), "library/first.epub", 0x00)

	queries := queriesOf(db)
	dense, err := queries.FindNearest(ctx, getFirstVault().ID, sourcedomain.NearestQuery{Recipe: "model", Vector: getVectorForSeed(0x00), Limit: 10, Floor: search.DefaultFloor})
	if err != nil {
		t.Fatal(err)
	}
	if len(dense) != 2 {
		t.Fatalf("%d matches, want the two small chunks", len(dense))
	}
	// The words half finds the small chunks, which is one row per small chunk
	// of the book.
	lexical, err := queries.FindLexical(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "first", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(lexical) != 2 {
		t.Fatalf("%d matches, want the two small chunks of the one book", len(lexical))
	}

	for _, p := range append(dense, lexical...) {
		if p.Path != "library/first.epub" || p.Start != 0 || p.Length != 100 {
			t.Errorf("%+v does not read the whole of the chunk enclosing it", p)
		}
		// The large chunk carries the human location, and a hit inside it is
		// read at that place.
		if p.PlaceLabel != "chapter 1" {
			t.Errorf("a hit came back at the location %q", p.PlaceLabel)
		}
		if p.ChunkID == "" {
			t.Error("a hit came back naming no chunk, so nothing can be merged on it")
		}
	}
}

// TestAResultReturnsWhatItWasReadOutOf checks that every ranking reports the
// source kind (book or recording) of each passage.
func TestAResultReturnsWhatItWasReadOutOf(t *testing.T) {
	ctx := t.Context()
	db := openDB(t)
	source(t, db, getFirstVault(), "library/talk.epub", domain.KindFile, "opening words")
	source(t, db, getFirstVault(), "talks/lecture.mp3", domain.KindFile, "opening words")
	source(t, db, getFirstVault(), "Entropy.md", domain.KindNote, "opening words")
	saveSeededVectors(t, db, getFirstVault(), 0x00)

	queries := queriesOf(db)
	want := map[string]domain.SourceKind{
		"library/talk.epub": domain.KindFile,
		"talks/lecture.mp3": domain.KindFile,
		"Entropy.md":        domain.KindNote,
	}

	lexical, err := queries.FindLexical(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "opening", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	named, err := queries.GetNamedSections(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "opening", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	dense, err := queries.FindNearest(ctx, getFirstVault().ID, sourcedomain.NearestQuery{Recipe: "model", Vector: getVectorForSeed(0x00), Limit: 10, Floor: search.DefaultFloor})
	if err != nil {
		t.Fatal(err)
	}
	for _, half := range []struct {
		requested string
		found     []domain.SearchResult
	}{{"words", lexical}, {"names", named}, {"meaning", dense}} {
		if len(half.found) == 0 {
			t.Errorf("the %s half answered with nothing, so it says nothing about a kind", half.requested)
		}
		for _, p := range half.found {
			if p.Kind != want[p.Path] {
				t.Errorf("%s came back as %q, want %q", p.Path, p.Kind, want[p.Path])
			}
		}
	}
}

func source(t *testing.T, db *DB, vault domain.Vault, path string, kind domain.SourceKind, text string) {
	t.Helper()
	ctx := t.Context()
	chunks := db.Chunks()
	if err := chunks.SaveSource(ctx, vault.ID, chunk.Source{
		Path: path, Kind: string(kind), Size: 1000, MTime: 1, ContentHash: "hash-" + path, Recipe: "any",
	}); err != nil {
		t.Fatal(err)
	}
	if err := chunks.ReplaceChunks(ctx, vault.ID, string(kind), path, []chunk.Chunk{{
		Start: 0, Length: 100, Location: "opening", Opens: []string{"opening"}, Text: text,
		Small: []chunk.Chunk{{Start: 0, Length: 50, Text: text}},
	}}); err != nil {
		t.Fatal(err)
	}
}

func TestSplittingASourceTwiceDoesNotDoubleIt(t *testing.T) {
	// Writing a source again does not cascade: the row survives, so its
	// chunks and the rows in both virtual tables are cleared explicitly.

	db := openDB(t)
	book(t, db, getFirstVault(), "library/first.epub", 0x00)

	chunks := countRows(t, db, `SELECT COUNT(*) FROM chunks`)
	vectors := countRows(t, db, `SELECT COUNT(*) FROM vectors`)
	vec := countRows(t, db, `SELECT COUNT(*) FROM chunks_vec`)
	fts := countRows(t, db, `SELECT COUNT(*) FROM chunks_fts`)
	if chunks != 3 || vectors != 2 || vec != 2 || fts != 2 {
		t.Fatalf("cutting once gave %d chunks, %d vectors, %d rows in the vector index, %d in the full-text index",
			chunks, vectors, vec, fts)
	}

	book(t, db, getFirstVault(), "library/first.epub", 0x00)

	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks`); got != chunks {
		t.Errorf("%d chunks after cutting the same source twice, want %d", got, chunks)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM vectors`); got != vectors {
		t.Errorf("%d vectors after cutting the same source twice, want %d", got, vectors)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks_vec`); got != vec {
		t.Errorf("%d rows in the vector index after cutting the same source twice, want %d", got, vec)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks_fts`); got != fts {
		t.Errorf("%d rows in the full-text index after cutting the same source twice, want %d", got, fts)
	}
}

func TestResavingANoteConsumesItsChunksWithIt(t *testing.T) {
	// A note is saved with ON CONFLICT DO UPDATE, so its source row survives and
	// nothing cascades. Its chunks describe changed text, and an outdated chunk
	// points to an offset the file does not have.
	ctx := t.Context()
	db := openDB(t)

	note := domain.Note{
		FileStat: domain.FileStat{Path: "notes/Entropy.md", Size: 14, ModTime: getWalkedTime()},
		Title:    "Entropy",
		Body:     "the first body",
	}
	if err := saveCut(ctx, db, getFirstVault().ID, []domain.Note{note}); err != nil {
		t.Fatal(err)
	}

	// A note is cut the way a book is: one large chunk over the whole of it, and
	// the small chunks inside it that carry the vectors.
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks WHERE parent_id IS NULL`); got != 1 {
		t.Errorf("%d large chunks for one note", got)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks WHERE parent_id IS NOT NULL`); got == 0 {
		t.Fatal("a note has no small chunks, so nothing about it can be embedded")
	}
	saveSeededVectors(t, db, getFirstVault(), 0x00)
	was := countRows(t, db, `SELECT COUNT(*) FROM chunks_vec`)
	if was == 0 {
		t.Fatal("the note was not embedded, so this test would pass either way")
	}

	note.FileStat.Size = 23
	note.Body = "the second body, longer"
	if err := saveCut(ctx, db, getFirstVault().ID, []domain.Note{note}); err != nil {
		t.Fatal(err)
	}

	// What is left is the note currently now, cut once.
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks WHERE parent_id IS NULL`); got != 1 {
		t.Errorf("%d large chunks after a note was rewritten", got)
	}
	if got := countRows(t, db,
		`SELECT COUNT(*) FROM chunks c WHERE c.parent_id IS NOT NULL
		   AND c.parent_id NOT IN (SELECT id FROM chunks WHERE parent_id IS NULL)`); got != 0 {
		t.Errorf("%d small chunks sit inside a large one that is gone", got)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks_vec`); got != 0 {
		t.Errorf("%d vectors describe a note that has been rewritten", got)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks_vec`); got != 0 {
		t.Errorf("%d rows in the vector index describe a note that has been rewritten", got)
	}
	// The words of the note currently now are what the full-text index holds.
	found, err := db.ChunkSearch().FindLexical(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "longer", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 || found[0].Path != note.FileStat.Path {
		t.Errorf("the rewritten note is not findable by its new words: %+v", found)
	}
	if stale, err := db.ChunkSearch().FindLexical(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "first", Kinds: nil, Limit: 10}); err != nil {
		t.Fatal(err)
	} else if len(stale) != 0 {
		t.Errorf("the words of the note before it was rewritten still answer: %+v", stale)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM notes`); got != 1 {
		t.Errorf("%d notes, want the one that was saved twice", got)
	}
}

// A note is searchable by its meaning, which needs the chunks that carry
// vectors. One large chunk and nothing inside it is a note the dense half can
// never return.
func TestANoteIsSplitIntoChunksThatCanCarryAVector(t *testing.T) {
	ctx := t.Context()
	db := openDB(t)

	body := strings.Repeat("entropy is the measure of disorder in a closed system. ", 8)
	note := domain.Note{
		FileStat: domain.FileStat{Path: "notes/Entropy.md", Size: int64(len(body)), ModTime: getWalkedTime()},
		Title:    "Entropy",
		Body:     body,
	}
	if err := saveCut(ctx, db, getFirstVault().ID, []domain.Note{note}); err != nil {
		t.Fatal(err)
	}

	unembedded, err := db.ChunkVectors().GetUnembeddedChunks(ctx, getFirstVault().ID, "model", chunk.Cursor{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(unembedded) < 2 {
		t.Fatalf("%d chunks of a note need a vector, so its text is one chunk", len(unembedded))
	}
	// Every offset is into the file, so the text of a passage can be read back.
	for _, p := range unembedded {
		if p.Start < 0 || p.Start+p.Length > int(note.FileStat.Size) {
			t.Errorf("a chunk lies outside the file: %+v", p)
		}
	}
}

func TestRemovingASourcePreservesNothingSearchable(t *testing.T) {
	// The text is not stored, so a passage that outlives its source sends the
	// reader to a file that is gone.
	ctx := t.Context()
	db := openDB(t)
	book(t, db, getFirstVault(), "library/first.epub", 0x00)
	book(t, db, getSecond(), "library/second.epub", 0xff)

	if err := db.Chunks().RemoveSources(ctx, getFirstVault().ID, "book", []string{"library/first.epub"}); err != nil {
		t.Fatal(err)
	}

	matches, err := queriesOf(db).FindNearest(ctx, getFirstVault().ID, sourcedomain.NearestQuery{Recipe: "model", Vector: getVectorForSeed(0x00), Limit: 10, Floor: search.DefaultFloor})
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Errorf("a removed book still answers a search: %+v", matches)
	}
	words, err := db.ChunkSearch().FindLexical(ctx, getFirstVault().ID, sourcedomain.LexicalQuery{Text: "first", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(words) != 0 {
		t.Errorf("a removed book still answers by its words: %+v", words)
	}
	// The second vault is untouched: a removal names a vault as well as a path.
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks_vec`); got != 2 {
		t.Errorf("%d rows in the vector index, want the second vault's two", got)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks_fts`); got != 2 {
		t.Errorf("%d rows in the full-text index, want the second vault's two", got)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM sources`); got != 1 {
		t.Errorf("%d sources, want the second vault's one", got)
	}
}

func TestRemovingANoteConsumesItsIndexedRows(t *testing.T) {
	ctx := t.Context()
	db := openDB(t)

	note := domain.Note{
		FileStat: domain.FileStat{Path: "notes/Entropy.md", Size: 6, ModTime: getWalkedTime()},
		Title:    "Entropy",
		Body:     "a body",
	}
	if err := saveCut(ctx, db, getFirstVault().ID, []domain.Note{note}); err != nil {
		t.Fatal(err)
	}
	if err := db.Chunks().ReplaceChunks(ctx, getFirstVault().ID, "note", note.FileStat.Path, []chunk.Chunk{{
		Start: 0, Length: 6, Text: note.Body,
		Small: []chunk.Chunk{{Start: 0, Length: 6, Text: note.Body}},
	}}); err != nil {
		t.Fatal(err)
	}
	saveSeededVectors(t, db, getFirstVault(), 0x00)

	if err := db.Notes().Remove(ctx, getFirstVault().ID, []string{note.FileStat.Path}); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks_vec`); got != 0 {
		t.Errorf("%d rows in the vector index outlived the note they describe", got)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM chunks_fts`); got != 0 {
		t.Errorf("%d rows in the full-text index outlived the note they describe", got)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM sources`); got != 0 {
		t.Errorf("%d sources outlived the note", got)
	}
}

func TestANoteScanDoesNotSeeABook(t *testing.T) {
	// Notes and books are rows of one table, and a scan decides what vanished by
	// comparing what the index holds against what is on disk. Every question about
	// sources names a kind.
	ctx := t.Context()
	db := openDB(t)
	book(t, db, getFirstVault(), "library/first.epub", 0x00)

	note := domain.Note{
		FileStat: domain.FileStat{Path: "notes/Entropy.md", Size: 20, ModTime: getWalkedTime()},
		Title:    "Entropy",
		Body:     "a body",
	}
	if err := saveCut(ctx, db, getFirstVault().ID, []domain.Note{note}); err != nil {
		t.Fatal(err)
	}

	recognized, err := db.NoteQueries().GetFileStats(ctx, getFirstVault().ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(recognized) != 1 {
		t.Errorf("a note scan sees %v, want only the note", recognized)
	}
	books, err := db.ChunkFiles().GetFileStats(ctx, getFirstVault().ID, "book")
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 1 || books["library/first.epub"].Size != 1000 {
		t.Errorf("a book scan sees %v, want only the book", books)
	}

	// A name resolves to a note, and a book is not one.
	if paths, err := db.NoteQueries().ListNamedPaths(ctx, getFirstVault().ID, "first"); err != nil {
		t.Fatal(err)
	} else if len(paths) != 0 {
		t.Errorf("the name of a book resolves to %v", paths)
	}

	// Nothing computes a hash for a note, and the column is null.
	var hashed int
	if err := db.read.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM sources WHERE kind = 'note' AND content_hash IS NOT NULL`).Scan(&hashed); err != nil {
		t.Fatal(err)
	}
	if hashed != 0 {
		t.Errorf("%d notes carry a content hash", hashed)
	}
	if got := countRows(t, db, `SELECT COUNT(*) FROM sources WHERE content_hash IS NOT NULL`); got != 1 {
		t.Errorf("%d sources carry a content hash, want the book", got)
	}
}

func TestAChunkCannotClaimAnotherVault(t *testing.T) {
	// The vault a chunk carries is what a search constrains on. If it could
	// The vault a chunk carries is what a search constrains on, and the foreign
	// key ties it to its source's vault.
	ctx := t.Context()
	db := openDB(t)
	book(t, db, getFirstVault(), "library/first.epub", 0x00)

	var source, mine, theirs int64
	if err := db.read.QueryRowContext(ctx,
		`SELECT s.id, s.vault_id, (SELECT id FROM vaults WHERE id <> s.vault_id)
		 FROM sources s WHERE s.path = 'library/first.epub'`).Scan(&source, &mine, &theirs); err != nil {
		t.Fatal(err)
	}
	_, err := db.write.ExecContext(ctx,
		`INSERT INTO chunks (source_id, vault_id, start, length, parent_id, location)
		 VALUES (?, ?, 0, 10, NULL, NULL)`, source, theirs)
	if err == nil {
		t.Error("a chunk was written into a vault its source does not belong to")
	}
}
