package chunk_test

import (
	"database/sql"
	"encoding/hex"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	vaultA  domain.VaultID = "01A"
	vaultB  domain.VaultID = "01B"
	nobody  domain.VaultID = "01NOBODY"
	recipe                 = "model"
	century                = int64(1_000_000_000_000_000_000)
)

func seedBits(seed byte) []byte {
	b := make([]byte, 128)
	for i := range b {
		b[i] = seed
	}
	return b
}

func seedVector(seed byte) []float32 {
	v := make([]float32, 1024)
	for i := range v {
		v[i] = -1
		if seed&(1<<(7-uint(i)%8)) != 0 {
			v[i] = 1
		}
	}
	return v
}

func seedBytes(seed byte) []byte {
	return vector.Pack(vector.QuantizeBytes(vector.Normalize(seedVector(seed))))
}

func openIndex(t *testing.T) *index.DB {
	t.Helper()
	db, _ := openIndexAt(t)
	return db
}

func openIndexAt(t *testing.T) (*index.DB, string) {
	t.Helper()
	path := indexfile.GetPath(t)
	db, err := index.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	for _, v := range []domain.VaultID{vaultA, vaultB} {
		if err := db.Vaults().Repository().Register(t.Context(), v); err != nil {
			t.Fatal(err)
		}
	}
	return db, path
}

// source is one file the index holds, cut into one large chunk that holds a
// small chunk for each text in `smalls`.
type source struct {
	vault    domain.VaultID
	path     string
	kind     string
	size     int64
	mtime    int64
	producer string
	hash     string
	recipe   string
	large    string
	smalls   []string
	opens    []string
	location string
}

func (s source) save(t *testing.T, db *index.DB) {
	t.Helper()
	if s.vault == "" {
		s.vault = vaultA
	}
	if s.kind == "" {
		s.kind = "book"
	}
	if s.hash == "" {
		s.hash = "hash-" + s.path
	}
	if s.recipe == "" {
		s.recipe = "epub"
	}
	if s.location == "" {
		s.location = "chapter 1"
	}
	small := make([]chunk.Chunk, 0, len(s.smalls))
	for i, text := range s.smalls {
		small = append(small, chunk.Chunk{Start: 100 + 50*i, Length: 50, Text: text})
	}
	var chunks []chunk.Chunk
	if s.large != "" {
		chunks = []chunk.Chunk{{
			Start: 100, Length: 100, Location: s.location, Text: s.large, Opens: s.opens, Small: small,
		}}
	}
	err := db.Chunks().Repository().SaveExtraction(t.Context(), s.vault, chunk.Source{
		Path: s.path, Kind: s.kind, Size: s.size, MTime: s.mtime,
		ContentHash: s.hash, Recipe: s.recipe, Producer: s.producer,
	}, chunks)
	if err != nil {
		t.Fatal(err)
	}
}

func getUnembeddedChunks(t *testing.T, db *index.DB, vault domain.VaultID) []chunk.Record {
	t.Helper()
	unembedded, err := db.Chunks().Vectors().GetUnembeddedChunks(t.Context(), vault, recipe, chunk.Cursor{}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return unembedded
}

func embed(t *testing.T, db *index.DB, vault domain.VaultID, path string, seed byte) {
	t.Helper()
	var vectors []chunk.Vector
	for _, p := range getUnembeddedChunks(t, db, vault) {
		if p.Path != path {
			continue
		}
		hash, err := hex.DecodeString(p.ChunkHash)
		if err != nil {
			t.Fatal(err)
		}
		vectors = append(vectors, chunk.Vector{
			Chunk: p.Chunk, Hash: hash, Recipe: recipe, Value: seedBytes(seed), Coarse: seedBits(seed),
		})
	}
	if err := db.Chunks().Repository().SaveVectors(t.Context(), vectors); err != nil {
		t.Fatal(err)
	}
}

func getPaths(found []domain.FileStat) []string {
	out := make([]string, 0, len(found))
	for _, f := range found {
		out = append(out, f.Path)
	}
	return out
}

func getSources(found []domain.SearchResult) []string {
	out := make([]string, 0, len(found))
	for _, p := range found {
		out = append(out, p.Path)
	}
	return out
}

func broken(t *testing.T, seed func(db *index.DB), statements ...string) chunkQueries {
	t.Helper()
	db, path := openIndexAt(t)
	seed(db)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, raw)
	for _, statement := range statements {
		if _, err := raw.ExecContext(t.Context(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	return queriesOfRaw(raw)
}

func closed(t *testing.T) chunkQueries {
	t.Helper()
	db := openIndex(t)
	queries := queriesOf(db)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return queries
}

func TestAChunkIdentifierIsTheDecimalOfItsRow(t *testing.T) {
	t.Parallel()
	for _, row := range []int64{0, 7, 10, 19, 4611686018427387905, math.MaxInt64} {
		id := chunk.FormatID(row)
		if string(id) != strconv.FormatInt(row, 10) {
			t.Errorf("row %d is spelled %q", row, id)
		}
		back, err := chunk.ParseRow(id)
		if err != nil || back != row {
			t.Errorf("%q names row %d, %v; want %d", id, back, err, row)
		}
	}
}

func TestAnIdentifierThatIsNotDecimalNamesNoChunk(t *testing.T) {
	t.Parallel()
	for _, id := range []domain.ChunkID{"", "seven", "1a", "0x10", "9223372036854775808", "1 2"} {
		row, err := chunk.ParseRow(id)
		if err == nil {
			t.Errorf("%q names row %d", id, row)
			continue
		}
		if row != 0 {
			t.Errorf("%q fails with row %d", id, row)
		}
		if !strings.Contains(err.Error(), strconv.Quote(string(id))) {
			t.Errorf("the rejection does not say which identifier: %v", err)
		}
	}
}

func TestFingerprintsAreTheFilesOfOneKindInOneVault(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	pos := time.Date(2024, 3, 1, 12, 0, 0, 123, time.UTC)
	source{path: "n/one.md", kind: "note", size: 11, mtime: pos.UnixNano()}.save(t, db)
	source{path: "n/two.md", kind: "note", size: 22}.save(t, db)
	source{path: "b/x.epub", kind: "book", size: 5, mtime: 9}.save(t, db)
	source{vault: vaultB, path: "n/other.md", kind: "note", size: 3, mtime: 9}.save(t, db)

	got, err := db.Chunks().Files().GetFileStats(t.Context(), vaultA, "note")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d fingerprints, want the 2 notes of the vault: %v", len(got), got)
	}
	one := got["n/one.md"]
	if one.Path != "n/one.md" || one.Size != 11 || !one.ModTime.Equal(pos) {
		t.Errorf("the first note is %+v, want size 11 at %v", one, pos)
	}
	two := got["n/two.md"]
	if two.Path != "n/two.md" || two.Size != 22 || !two.ModTime.IsZero() {
		t.Errorf("the second note is %+v, want size 22 and no time", two)
	}
	if one.Kind != "" {
		t.Errorf("a fingerprint says its kind %q, and the kind is what was asked for", one.Kind)
	}
}

func TestFingerprintsOfAVaultTheIndexHasNeverReceivedAreAnEmptyMap(t *testing.T) {
	t.Parallel()
	got, err := openIndex(t).Chunks().Files().GetFileStats(t.Context(), nobody, "note")
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || len(got) != 0 {
		t.Errorf("got %v, want an empty map that can be written to", got)
	}
}

func TestAFingerprintReadFromAClosedOrBrokenIndexFails(t *testing.T) {
	t.Parallel()
	if _, err := closed(t).GetFileStats(t.Context(), vaultA, "note"); err == nil {
		t.Error("a closed index answered")
	}
	removed := broken(t, func(*index.DB) {}, `ALTER TABLE sources RENAME TO gone`)
	if _, err := removed.GetFileStats(t.Context(), vaultA, "note"); err == nil {
		t.Error("an index with no sources table answered")
	}
	garbled := broken(t, func(db *index.DB) {
		source{path: "n/one.md", kind: "note", size: 1}.save(t, db)
	}, `UPDATE sources SET size = 'abc'`)
	if _, err := garbled.GetFileStats(t.Context(), vaultA, "note"); err == nil {
		t.Error("a size that is no number was read")
	}
}

func TestWhatIsBelowAPathIsTheFileOrEverythingTheFolderContains(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	pos := time.Date(2022, 5, 6, 7, 8, 9, 10, time.UTC)
	source{path: "physics/Entropy.md", kind: "note", size: 40, mtime: pos.UnixNano()}.save(t, db)
	source{path: "physics/heat/Heat.md", kind: "note", size: 41}.save(t, db)
	source{path: "physics/A Book.epub", kind: "file", size: 42}.save(t, db)
	source{path: "physics-old/Stray.md", kind: "note", size: 43}.save(t, db)
	source{path: "physics/Entropy.md.bak.md", kind: "note", size: 45}.save(t, db)
	source{vault: vaultB, path: "physics/Other.md", kind: "note", size: 44}.save(t, db)
	queries := queriesOf(db)

	folder, err := queries.GetSourcesUnder(t.Context(), vaultA, "physics")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"physics/A Book.epub", "physics/Entropy.md", "physics/Entropy.md.bak.md", "physics/heat/Heat.md"}
	if !slices.Equal(getPaths(folder), want) {
		t.Fatalf("the folder holds %v, want %v", getPaths(folder), want)
	}
	if folder[0].Kind != domain.KindFile || folder[0].Size != 42 || !folder[0].ModTime.IsZero() {
		t.Errorf("the book is %+v", folder[0])
	}
	if folder[1].Kind != domain.KindNote || folder[1].Size != 40 || !folder[1].ModTime.Equal(pos) {
		t.Errorf("the note is %+v, want size 40 at %v", folder[1], pos)
	}

	file, err := queries.GetSourcesUnder(t.Context(), vaultA, "physics/Entropy.md")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(getPaths(file), []string{"physics/Entropy.md"}) {
		t.Errorf("the file holds %v", getPaths(file))
	}

	none, err := queries.GetSourcesUnder(t.Context(), nobody, "physics")
	if err != nil || len(none) != 0 {
		t.Errorf("an unknown vault holds %v, %v", none, err)
	}
}

func TestWhatIsBelowAPathFailsOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	if _, err := closed(t).GetSourcesUnder(t.Context(), vaultA, "p"); err == nil {
		t.Error("a closed index answered")
	}
	removed := broken(t, func(*index.DB) {}, `ALTER TABLE sources RENAME TO gone`)
	_, err := removed.GetSourcesUnder(t.Context(), vaultA, "p")
	if err == nil || !strings.Contains(err.Error(), "p") {
		t.Errorf("an index with no sources table answered, or did not say the path: %v", err)
	}
	garbled := broken(t, func(db *index.DB) {
		source{path: "p/a.md", kind: "note", size: 1}.save(t, db)
	}, `UPDATE sources SET size = 'abc'`)
	if _, err := garbled.GetSourcesUnder(t.Context(), vaultA, "p"); err == nil {
		t.Error("a size that is no number was read")
	}
}

func searchFixture(t *testing.T) *index.DB {
	t.Helper()
	db := openIndex(t)
	source{
		path: "lib/zebra.epub", kind: "file", producer: "ocr", hash: "h-zebra", location: "chapter 4",
		large: "umbrella zebra stripes at dawn", smalls: []string{"zebra", "zebra stripes at dawn and padding words around them"},
	}.save(t, db)
	source{
		path: "notes/zebra.md", kind: "note",
		large: "zebra note", smalls: []string{"zebra note"},
	}.save(t, db)
	source{
		vault: vaultB, path: "lib/other.epub", kind: "file",
		large: "zebra elsewhere", smalls: []string{"zebra elsewhere"},
	}.save(t, db)
	return db
}

func TestASearchByWordsAnswersWithWhereEachHitExists(t *testing.T) {
	t.Parallel()
	db := searchFixture(t)

	// Each of the two is answered by a statement of its own.
	for name, kinds := range map[string][]domain.SourceKind{"every kind": nil, "one kind": {domain.KindFile}} {
		got, err := db.Chunks().Search().FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "stripes", Kinds: kinds, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Fatalf("%s: got %d hits, want the one small chunk", name, len(got))
		}
		p := got[0]
		if p.Path != "lib/zebra.epub" || p.Kind != domain.KindFile || p.VersionID != "ocr" ||
			p.FileHash != "h-zebra" || p.Start != 100 || p.Length != 100 || p.PlaceLabel != "chapter 4" {
			t.Errorf("%s: a hit is %+v, want the large chunk of the book at 100 for 100 in chapter 4", name, p)
		}
		if row, err := chunk.ParseRow(p.ChunkID); err != nil || row <= 0 {
			t.Errorf("%s: a hit is named %q: %d, %v", name, p.ChunkID, row, err)
		}
		if p.MatchOffset != 50 {
			t.Errorf("%s: the hit begins at %d inside the passage, want the small chunk's 50", name, p.MatchOffset)
		}
	}
}

func TestASearchByWordsStaysInItsVaultAndItsKinds(t *testing.T) {
	t.Parallel()
	db := searchFixture(t)
	queries := queriesOf(db)

	all, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "zebra", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	sources := getSources(all)
	if len(all) != 3 || slices.Contains(sources, "lib/other.epub") {
		t.Errorf("a search of every kind answered %v, want the 2 chunks of the book and the note, none of the other vault", sources)
	}

	notes, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "zebra", Kinds: []domain.SourceKind{domain.KindNote}, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || notes[0].Kind != domain.KindNote {
		t.Errorf("a search of notes answered %v", getSources(notes))
	}

	both, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "zebra", Kinds: []domain.SourceKind{domain.KindNote, domain.KindFile}, Limit: 10})
	if err != nil || len(both) != 3 {
		t.Errorf("a search of two kinds answered %d, %v", len(both), err)
	}

	otherVaultWord, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "elsewhere", Kinds: nil, Limit: 10})
	if err != nil || len(otherVaultWord) != 0 {
		t.Errorf("word from another vault answered %v, %v", getSources(otherVaultWord), err)
	}
}

func TestFindLexical_HonorsLimit(t *testing.T) {
	t.Parallel()
	db := searchFixture(t)
	queries := queriesOf(db)
	for _, kinds := range [][]domain.SourceKind{nil, {domain.KindFile}} {
		got, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "zebra", Kinds: kinds, Limit: 2})
		if err != nil || len(got) != 2 {
			t.Errorf("kinds %v: asked for 2, got %d, %v", kinds, len(got), err)
		}
	}
}

func TestASearchByWordsAnswersBestFirst(t *testing.T) {
	t.Parallel()
	db := searchFixture(t)
	got, err := db.Chunks().Search().FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "zebra", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Path != "lib/zebra.epub" || got[0].MatchOffset != 0 || got[2].MatchOffset != 50 {
		t.Errorf("the shortest text with the word comes first and the longest last: %+v", got)
	}
}

func TestAWordStillBeingTypedMatchesByItsPrefix(t *testing.T) {
	t.Parallel()
	db := searchFixture(t)
	queries := queriesOf(db)

	growing, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "strip", Kinds: nil, Limit: 10, IsGrowing: true})
	if err != nil || len(growing) == 0 {
		t.Errorf("a prefix still being typed found %d, %v", len(growing), err)
	}
	finished, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "strip", Kinds: nil, Limit: 10})
	if err != nil || len(finished) != 0 {
		t.Errorf("a finished prefix found %d, %v", len(finished), err)
	}
}

func TestASearchByWordsHasNothingToSayWithoutWordsOrVault(t *testing.T) {
	t.Parallel()
	db := searchFixture(t)
	queries := queriesOf(db)

	for _, input := range []string{"", "   "} {
		got, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: input, Kinds: nil, Limit: 10})
		if err != nil || got != nil {
			t.Errorf("%q answered %v, %v", input, got, err)
		}
	}
	got, err := queries.FindLexical(t.Context(), nobody, sourcedomain.LexicalQuery{Text: "zebra", Kinds: nil, Limit: 10})
	if err != nil || got != nil {
		t.Errorf("an unknown vault answered %v, %v", got, err)
	}
}

func TestASearchByWordsNeedsAPositiveLimit(t *testing.T) {
	t.Parallel()
	db := searchFixture(t)
	for _, limit := range []int{0, -1} {
		got, err := db.Chunks().Search().FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "zebra", Kinds: nil, Limit: limit})
		if err == nil || got != nil || !strings.Contains(err.Error(), strconv.Itoa(limit)) {
			t.Errorf("limit %d answered %v, %v", limit, got, err)
		}
	}
	got, err := db.Chunks().Search().FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "zebra", Kinds: nil, Limit: 1})
	if err != nil || len(got) != 1 {
		t.Errorf("a limit of 1 answered %d, %v", len(got), err)
	}
}

func TestASearchByWordsFailsOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	seed := func(db *index.DB) {
		source{path: "lib/a.epub", kind: "file", large: "zebra", smalls: []string{"zebra"}}.save(t, db)
	}
	for name, queries := range map[string]chunkQueries{
		"closed":      closed(t),
		"no search":   broken(t, seed, `DROP TABLE chunks_fts`),
		"garbled row": broken(t, seed, `UPDATE chunks SET start = 'abc'`),
	} {
		if _, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "zebra", Kinds: nil, Limit: 5}); err == nil {
			t.Errorf("%s: a search of every kind answered", name)
		}
		if _, err := queries.FindLexical(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "zebra", Kinds: []domain.SourceKind{domain.KindFile}, Limit: 5}); err == nil {
			t.Errorf("%s: a search of one kind answered", name)
		}
	}
}

func TestASectionIsFoundByItsNameAndAnswersWithTheChunkItOpens(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{
		path: "lib/guide.epub", kind: "file", producer: "ocr", hash: "h-guide", location: "chapter 9",
		large: "text of the chapter", opens: []string{"Gardening"},
		smalls: []string{"first words of it"},
	}.save(t, db)
	source{
		path: "notes/Gardening.md", kind: "note", large: "text", opens: []string{"Gardening notes"}, smalls: []string{"x"},
	}.save(t, db)
	source{vault: vaultB, path: "lib/other.epub", kind: "file", large: "t", opens: []string{"Gardening"}, smalls: []string{"x"}}.save(t, db)
	queries := queriesOf(db)

	got, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "gardening", Kinds: nil, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || slices.Contains(getSources(got), "lib/other.epub") {
		t.Fatalf("got %d sections, want 2 from vaultA only: %v", len(got), getSources(got))
	}
	var book domain.SearchResult
	for _, p := range got {
		if p.Path == "lib/guide.epub" {
			book = p
		}
	}
	if book.Kind != domain.KindFile || book.VersionID != "ocr" || book.FileHash != "h-guide" ||
		book.Start != 100 || book.Length != 100 || book.PlaceLabel != "chapter 9" || book.MatchOffset != 0 || book.ChunkID == "" {
		t.Errorf("the section is %+v, want the chunk it opens in chapter 9", book)
	}

	notes, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "gardening", Kinds: []domain.SourceKind{domain.KindNote}, Limit: 10})
	if err != nil || !slices.Equal(getSources(notes), []string{"notes/Gardening.md"}) {
		t.Errorf("sections of notes: %v, %v", getSources(notes), err)
	}

	one, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "gardening", Kinds: nil, Limit: 1})
	if err != nil || len(one) != 1 {
		t.Errorf("asked for 1, got %d, %v", len(one), err)
	}
	oneOfKind, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "gardening", Kinds: []domain.SourceKind{domain.KindFile, domain.KindNote}, Limit: 1})
	if err != nil || len(oneOfKind) != 1 {
		t.Errorf("asked for 1 of two kinds, got %d, %v", len(oneOfKind), err)
	}

	typing, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "garden", Kinds: nil, Limit: 10, IsGrowing: true})
	if err != nil || len(typing) != 2 {
		t.Errorf("a name still being typed found %d, %v", len(typing), err)
	}
	typed, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "garden", Kinds: nil, Limit: 10})
	if err != nil || len(typed) != 0 {
		t.Errorf("a finished prefix found %d, %v", len(typed), err)
	}
}

func TestASearchByNameHasNothingToSayWithoutWordsOrVault(t *testing.T) {
	t.Parallel()
	queries := queriesOf(openIndex(t))
	for _, input := range []string{"", "  "} {
		got, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: input, Kinds: nil, Limit: 10})
		if err != nil || got != nil {
			t.Errorf("%q answered %v, %v", input, got, err)
		}
	}
	got, err := queries.GetNamedSections(t.Context(), nobody, sourcedomain.LexicalQuery{Text: "word", Kinds: nil, Limit: 10})
	if err != nil || got != nil {
		t.Errorf("an unknown vault answered %v, %v", got, err)
	}
	for _, limit := range []int{0, -3} {
		got, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "word", Kinds: nil, Limit: limit})
		if err == nil || got != nil || !strings.Contains(err.Error(), strconv.Itoa(limit)) {
			t.Errorf("limit %d answered %v, %v", limit, got, err)
		}
	}
}

func TestASearchByNameFailsOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	seed := func(db *index.DB) {
		source{path: "lib/a.epub", kind: "file", large: "t", opens: []string{"Name"}, smalls: []string{"t"}}.save(t, db)
	}
	for name, queries := range map[string]chunkQueries{
		"closed":      closed(t),
		"no sections": broken(t, seed, `DROP TABLE sections_fts`),
		"garbled row": broken(t, seed, `UPDATE chunks SET start = 'abc'`),
	} {
		if _, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "name", Kinds: nil, Limit: 5}); err == nil {
			t.Errorf("%s: a search of every kind answered", name)
		}
		if _, err := queries.GetNamedSections(t.Context(), vaultA, sourcedomain.LexicalQuery{Text: "name", Kinds: []domain.SourceKind{domain.KindFile}, Limit: 5}); err == nil {
			t.Errorf("%s: a search of one kind answered", name)
		}
	}
}
