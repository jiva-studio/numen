package index

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vector"
)

func getLastInstant() time.Time { return time.Unix(0, math.MaxInt64) }

func getFarFuture() time.Time { return time.Date(2250, 1, 1, 0, 0, 0, 0, time.UTC) }

func getThisYear() time.Time { return time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC) }

func getLongAgo() time.Time { return time.Date(2020, 7, 1, 8, 30, 0, 0, time.UTC) }

func saveThroughPort(t *testing.T, db *DB, vault domain.Vault, path string, pos time.Time, texts ...string) {
	t.Helper()
	small := make([]domain.Chunk, 0, len(texts))
	for i, text := range texts {
		small = append(small, domain.Chunk{Start: i * 50, Length: 50, Text: text})
	}
	if err := db.Chunks().Sources().SaveExtraction(t.Context(), vault.ID, domain.SourceChunks{
		Source: domain.Source{
			FileStat:    domain.FileStat{Path: path, Kind: domain.KindFile, Size: 1000, ModTime: pos},
			ContentHash: "hash-" + path,
			Recipe:      "epub",
		},
		Chunks: []domain.Chunk{{Start: 0, Length: 50 * len(texts), Text: strings.Join(texts, " "), Small: small}},
	}); err != nil {
		t.Fatal(err)
	}
}

func numberRowsPast2To62(t *testing.T, db *DB) {
	t.Helper()
	const past = int64(1)<<62 + 1
	for _, statement := range []string{
		`INSERT INTO sources (id, vault_id, path, kind, size, modified_at)
		 VALUES (?, (SELECT id FROM vaults WHERE identifier = ?), 'library/numbering.epub', 'book', 1, 1)`,
		`INSERT INTO chunks (id, source_id, vault_id, start, length, hash)
		 VALUES (?1, ?1, (SELECT id FROM vaults WHERE identifier = ?2), 0, 1, 'aa')`,
	} {
		if _, err := db.write.ExecContext(t.Context(), statement, past, getSecond().ID); err != nil {
			t.Fatal(err)
		}
	}
}

func getUnembeddedChunks(t *testing.T, db *DB, vault domain.Vault) []domain.SearchResult {
	t.Helper()
	unembedded, _, err := db.Chunks().Sources().GetUnembeddedChunks(t.Context(), vault.ID, getBenchModel().Recipe(), "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	return unembedded
}

func getUnembeddedChunksPaged(t *testing.T, db *DB, vault domain.Vault, limit int) []domain.SearchResult {
	t.Helper()
	var visited []domain.SearchResult
	cursor := vector.ChunkCursor("")
	for range 100 {
		page, next, err := db.Chunks().Sources().GetUnembeddedChunks(t.Context(), vault.ID, getBenchModel().Recipe(), cursor, limit)
		if err != nil {
			t.Fatalf("after cursor %q: %v", cursor, err)
		}
		if len(page) == 0 {
			return visited
		}
		visited = append(visited, page...)
		cursor = next
	}
	t.Fatalf("a walk in pages of %d did not end; it last stood at %q", limit, cursor)
	return nil
}

func getChunkIDs(results []domain.SearchResult) []domain.ChunkID {
	out := make([]domain.ChunkID, 0, len(results))
	for _, p := range results {
		out = append(out, p.ChunkID)
	}
	return out
}

func getSourcePaths(results []domain.SearchResult) []string {
	out := make([]string, 0, len(results))
	for _, p := range results {
		out = append(out, p.Path)
	}
	return out
}

// A paged walk over the chunks that need a vector visits each such chunk of its
// own vault once, newest source first, regardless of page size, source
// timestamp, or row numbering.
func TestAWalkInPagesVisitsEveryUnembeddedChunkOfItsVaultOnce(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	numberRowsPast2To62(t, db)
	saveThroughPort(t, db, getFirstVault(), "library/last.epub", getLastInstant(), "anchors weigh", "chains rattle")
	saveThroughPort(t, db, getFirstVault(), "library/far.epub", getFarFuture(), "comets return", "orbits decay")
	saveThroughPort(t, db, getFirstVault(), "library/a.epub", getThisYear(), "bread rises", "yeast ferments", "crust browns")
	saveThroughPort(t, db, getFirstVault(), "library/b.epub", getThisYear(), "rivers bend", "deltas spread", "silt settles")
	saveThroughPort(t, db, getFirstVault(), "library/old.epub", getLongAgo(), "glaciers carve", "moraines remain")
	saveThroughPort(t, db, getSecond(), "library/second.epub", getThisYear(), "violins tune", "cellos answer")

	unembedded := getUnembeddedChunks(t, db, getFirstVault())
	want := []string{
		"library/last.epub", "library/last.epub",
		"library/far.epub", "library/far.epub",
		"library/b.epub", "library/b.epub", "library/b.epub",
		"library/a.epub", "library/a.epub", "library/a.epub",
		"library/old.epub", "library/old.epub",
	}
	if got := getSourcePaths(unembedded); !slices.Equal(got, want) {
		t.Fatalf("the first vault needs chunks of %v, want %v", got, want)
	}

	for _, limit := range []int{1, 2, 5} {
		visited := getUnembeddedChunksPaged(t, db, getFirstVault(), limit)
		if got := getChunkIDs(visited); !slices.Equal(got, getChunkIDs(unembedded)) {
			t.Errorf("a walk in pages of %d visited %v, want %v", limit, got, getChunkIDs(unembedded))
		}
	}

	if got := getSourcePaths(getUnembeddedChunksPaged(t, db, getSecond(), 1)); !slices.Equal(got, []string{"library/second.epub", "library/second.epub"}) {
		t.Errorf("a walk of the second vault visited chunks of %v", got)
	}
}

// A cursor of an earlier shape carries on no later than where it points: one
// number is a chunk at the start, and two are an instant and a chunk at it.
func TestACursorOfAnEarlierShapeCarriesOnNoLaterThanItPoints(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveThroughPort(t, db, getFirstVault(), "library/last.epub", getLastInstant(), "anchors weigh", "chains rattle")
	saveThroughPort(t, db, getFirstVault(), "library/later.epub", getFarFuture().AddDate(1, 0, 0), "tides turn", "moons wane")
	saveThroughPort(t, db, getFirstVault(), "library/far.epub", getFarFuture(), "comets return", "orbits decay")

	// Every number is past 2^62.
	const row = "9000000000000000000"
	for _, item := range []struct {
		cursor vector.ChunkCursor
		want   []string
	}{
		{row, []string{
			"library/last.epub", "library/last.epub",
			"library/later.epub", "library/later.epub",
			"library/far.epub", "library/far.epub",
		}},
		{vector.ChunkCursor(strconv.FormatInt(getFarFuture().UnixNano(), 10) + ":" + row), []string{"library/far.epub", "library/far.epub"}},
	} {
		page, _, err := db.Chunks().Sources().GetUnembeddedChunks(t.Context(), getFirstVault().ID, getBenchModel().Recipe(), item.cursor, 10)
		if err != nil {
			t.Errorf("cursor %q: %v", item.cursor, err)
			continue
		}
		if got := getSourcePaths(page); !slices.Equal(got, item.want) {
			t.Errorf("cursor %q carried on with chunks of %v, want %v", item.cursor, got, item.want)
		}
	}
}

// A cursor this index did not issue is rejected, and nothing is visited.
func TestGetUnembeddedChunks_RejectsForeignCursor(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveThroughPort(t, db, getFirstVault(), "library/a.epub", getThisYear(), "bread rises", "yeast ferments")

	for _, cursor := range []vector.ChunkCursor{"x", "x:1", "1:x", "x:1:2", "1:x:2", "1:2:x", "1:2:3:4"} {
		page, _, err := db.Chunks().Sources().GetUnembeddedChunks(t.Context(), getFirstVault().ID, getBenchModel().Recipe(), cursor, 10)
		if err == nil {
			t.Errorf("cursor %q was visited from, and gave %d chunks", cursor, len(page))
		}
	}
}

// A walk over an index that cannot be read is reported.
func TestAWalkOverAClosedIndexFails(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveThroughPort(t, db, getFirstVault(), "library/a.epub", getThisYear(), "bread rises", "yeast ferments")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if _, _, err := db.Chunks().Sources().GetUnembeddedChunks(t.Context(), getFirstVault().ID, getBenchModel().Recipe(), "", 10); err == nil {
		t.Error("a walk over a closed index reported nothing unembedded")
	}
}

func TestASourceSavedThroughThePortReadsBackAsGiven(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)
	sources := db.Chunks().Sources()

	if err := sources.SaveSource(ctx, getFirstVault().ID, domain.Source{
		FileStat:    domain.FileStat{Path: "library/scan.pdf", Kind: domain.KindFile, Size: 4321, ModTime: getThisYear()},
		ContentHash: "hash-scan",
		Producer:    "ocr",
	}); err != nil {
		t.Fatal(err)
	}

	read, target, err := sources.GetSourceText(ctx, getFirstVault().ID, "library/scan.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if !target {
		t.Fatal("the source saved is not held")
	}
	if read.Size != 4321 || !read.ModTime.Equal(getThisYear()) || read.ContentHash != "hash-scan" || read.Producer != "ocr" {
		t.Errorf("the source reads back as %+v", read)
	}
	books, err := sources.GetFileStats(ctx, getFirstVault().ID, domain.KindFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := books["library/scan.pdf"]; !found || len(books) != 1 {
		t.Errorf("the vault's books are %v, want the one saved", books)
	}
}

// A path the vault holds no source at is not held.
func TestGetSourceText_UnknownPathReturnsNotFound(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveThroughPort(t, db, getSecond(), "library/a.epub", getThisYear(), "violins tune")

	read, target, err := db.Chunks().Sources().GetSourceText(t.Context(), getFirstVault().ID, "library/a.epub")
	if err != nil {
		t.Fatal(err)
	}
	if target {
		t.Errorf("the first vault holds %+v, which only the second vault was given", read)
	}
}

// Vectors saved through the port clear the chunks that needed them, and a
// vector for a chunk this index did not issue is rejected.
func TestVectorsSavedThroughThePortSettleWhatWasUnembedded(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)
	saveThroughPort(t, db, getFirstVault(), "library/a.epub", getThisYear(), "bread rises", "yeast ferments")

	unembedded := getUnembeddedChunks(t, db, getFirstVault())
	if len(unembedded) != 2 {
		t.Fatalf("%d chunks need a vector, want 2", len(unembedded))
	}
	vectors := make([]vector.StoredVector, 0, len(unembedded))
	for _, p := range unembedded {
		row, err := strconv.ParseInt(string(p.ChunkID), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		vectors = append(vectors, vector.StoredVector{
			ChunkID: p.ChunkID, Hash: hashOf(t, db, row), Recipe: getBenchModel().Recipe(),
			Value: getPreciseBytes(getVectorForSeed(0x0f)), Coarse: bits(0x0f),
		})
	}
	if err := db.Chunks().Sources().SaveVectors(ctx, vectors); err != nil {
		t.Fatal(err)
	}
	if remaining := getUnembeddedChunks(t, db, getFirstVault()); len(remaining) != 0 {
		t.Errorf("%d chunks still need a vector", len(remaining))
	}

	stranger := vector.StoredVector{ChunkID: "x", Hash: []byte{1}, Recipe: getBenchModel().Recipe(), Value: getPreciseBytes(getVectorForSeed(0x0f)), Coarse: bits(0x0f)}
	if err := db.Chunks().Sources().SaveVectors(ctx, []vector.StoredVector{stranger}); err == nil {
		t.Error("a vector for chunk \"x\" was saved")
	}
}

// The sources a producer made the text of are listed with the producer and the
// hash their recognition is kept under.
func TestRecognizedSourcesAreListedWithTheirProducer(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)
	if err := db.Chunks().Sources().SaveSource(ctx, getFirstVault().ID, domain.Source{
		FileStat:    domain.FileStat{Path: "library/scan.pdf", Kind: domain.KindFile, Size: 4321, ModTime: getThisYear()},
		ContentHash: "hash-scan",
		Producer:    "ocr",
	}); err != nil {
		t.Fatal(err)
	}

	found, err := db.Chunks().Sources().GetRecognizedSources(ctx, getFirstVault().ID, domain.KindFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Path != "library/scan.pdf" || found[0].Producer != "ocr" || found[0].ContentHash != "hash-scan" {
		t.Errorf("the recognized sources are %+v", found)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Chunks().Sources().GetRecognizedSources(ctx, getFirstVault().ID, domain.KindFile); err == nil {
		t.Error("listing over a closed index reported nothing recognized")
	}
}

// Reading a source out of an index that cannot be read is reported.
func TestReadingASourceOfAClosedIndexFails(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveThroughPort(t, db, getFirstVault(), "library/a.epub", getThisYear(), "bread rises")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if _, _, err := db.Chunks().Sources().GetSourceText(t.Context(), getFirstVault().ID, "library/a.epub"); err == nil {
		t.Error("reading a closed index reported the source as not held")
	}
}

// Removing sources from an index that cannot be written is reported.
func TestRemovingSourcesFromAClosedIndexFails(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveThroughPort(t, db, getFirstVault(), "library/a.epub", getThisYear(), "bread rises")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if err := db.Chunks().Sources().RemoveSources(t.Context(), getFirstVault().ID, domain.KindFile, []string{"library/a.epub"}); err == nil {
		t.Error("removing from a closed index reported success")
	}
}

// A cursor that fails gives no position to walk from, and one that is read
// gives the positions it names, the ones it leaves out standing at the end of
// the ordering.
func TestACursorIsReadIntoThePositionItNames(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		cursor               vector.ChunkCursor
		mtime, source, chunk int64
		wantErr              bool
	}{
		{cursor: "", mtime: math.MaxInt64, source: math.MaxInt64, chunk: 0},
		{cursor: "7", mtime: math.MaxInt64, source: math.MaxInt64, chunk: 7},
		{cursor: "5:7", mtime: 5, source: math.MaxInt64, chunk: 7},
		{cursor: "5:6:7", mtime: 5, source: 6, chunk: 7},
		{cursor: "x", wantErr: true},
		{cursor: "x:1", wantErr: true},
		{cursor: "1:x", wantErr: true},
		{cursor: "x:1:2", wantErr: true},
		{cursor: "1:x:2", wantErr: true},
		{cursor: "1:2:x", wantErr: true},
		{cursor: "1:2:3:4", wantErr: true},
	} {
		got, err := parseCursor(c.cursor)
		mtime, source, chunk := got.MTime, got.Source, got.Chunk
		if c.wantErr != (err != nil) {
			t.Errorf("cursor %q: error %v, wantErr %v", c.cursor, err, c.wantErr)
		}
		if c.wantErr {
			c.mtime, c.source, c.chunk = 0, 0, 0
		}
		if mtime != c.mtime || source != c.source || chunk != c.chunk {
			t.Errorf("cursor %q read as %d, %d, %d, want %d, %d, %d", c.cursor, mtime, source, chunk, c.mtime, c.source, c.chunk)
		}
	}
}
