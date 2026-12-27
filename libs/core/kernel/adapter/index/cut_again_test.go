package index

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
)

func getVocabulary() []string {
	return []string{"compost", "leaves", "peelings", "turned", "rot down", ""}
}

func generateChunks(t *rapid.T, name string) []chunk.Chunk {
	word := rapid.SampledFrom(getVocabulary())
	inside := rapid.Custom(func(t *rapid.T) chunk.Chunk {
		return chunk.Chunk{Text: word.Draw(t, "small")}
	})
	large := rapid.Custom(func(t *rapid.T) chunk.Chunk {
		return chunk.Chunk{
			Text:  word.Draw(t, "large"),
			Small: rapid.SliceOfN(inside, 0, 3).Draw(t, "inside"),
		}
	})
	out := rapid.SliceOfN(large, 0, 4).Draw(t, name)

	pos := 0
	for i := range out {
		out[i].Start, out[i].Length = pos, len(out[i].Text)
		target := pos
		for j := range out[i].Small {
			out[i].Small[j].Start = target
			out[i].Small[j].Length = len(out[i].Small[j].Text)
			target += len(out[i].Small[j].Text)
		}
		pos += len(out[i].Text)
	}
	return out
}

// textOf is what a chunk has to hold to be held on a row: the same text, cut at
// the same size.
type textOf struct {
	hash    string
	isSmall bool
}

func countChunks(chunks []chunk.Chunk) map[textOf]int {
	out := map[textOf]int{}
	for _, large := range chunks {
		out[textOf{hash: hashText(large.Text)}]++
		for _, small := range large.Small {
			out[textOf{hash: hashText(small.Text), isSmall: true}]++
		}
	}
	return out
}

func hashText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func getSourceRows(t *testing.T, db *DB, source int64) map[textOf][]int64 {
	t.Helper()
	cursor, err := db.read.QueryContext(t.Context(),
		`SELECT id, hash, parent_id IS NOT NULL FROM chunks WHERE source_id = ? ORDER BY id`, source)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := cursor.Close(); err != nil {
			t.Error(err)
		}
	}()

	out := map[textOf][]int64{}
	for cursor.Next() {
		var row int64
		var key textOf
		if err := cursor.Scan(&row, &key.hash, &key.isSmall); err != nil {
			t.Fatal(err)
		}
		out[key] = append(out[key], row)
	}
	if err := cursor.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func countByText(rows map[textOf][]int64) map[textOf]int {
	out := make(map[textOf]int, len(rows))
	for key, target := range rows {
		out[key] = len(target)
	}
	return out
}

func cutSource(t *testing.T, db *DB, path string, chunks []chunk.Chunk) int64 {
	t.Helper()
	if err := db.Chunks().Repository().SaveSource(t.Context(), getFirstVault().ID, chunk.Source{
		Path: path, Kind: "book", Size: 1000, MTime: 1, ContentHash: "hash-" + path, Recipe: "epub",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.Chunks().Repository().ReplaceChunks(t.Context(), getFirstVault().ID, "book", path, chunks); err != nil {
		t.Fatal(err)
	}
	var source int64
	if err := db.read.QueryRowContext(t.Context(),
		`SELECT id FROM sources WHERE path = ?`, path).Scan(&source); err != nil {
		t.Fatal(err)
	}
	return source
}

// A chunk is identified by the hash of its text: cutting a source again keeps
// the row of a hash already on a row, adds a row for a new hash and removes a
// row whose hash is in no chunk.
// A row is claimed once, so repeated text is repeated rows, and the same text
// cut at two sizes is a row at each. A kept row keeps its vector.
func TestReplaceChunks_RetainsRowsOfRepeatedText(t *testing.T) {
	t.Parallel()
	outer := t

	var retained, twice, removed int
	rapid.Check(t, func(t *rapid.T) {
		was := generateChunks(t, "the first cut")
		now := generateChunks(t, "the second cut")

		db := openDB(outer)
		source := cutSource(outer, db, "library/a.epub", was)
		before := getSourceRows(outer, db, source)

		if err := db.Chunks().Repository().ReplaceChunks(outer.Context(), getFirstVault().ID, "book", "library/a.epub", now); err != nil {
			t.Fatal(err)
		}
		after := getSourceRows(outer, db, source)

		// The source holds exactly the chunks this cut requested.
		if want := countChunks(now); !maps.Equal(countByText(after), want) {
			t.Fatalf("previous %v cut again as %v: got %v, want %v",
				was, now, countByText(after), want)
		}

		// The text it held before, at the size it held it at, keeps its rows, as many as
		// both cuts request.
		for key, target := range after {
			survived := 0
			for _, row := range target {
				if slices.Contains(before[key], row) {
					survived++
				}
			}
			if want := min(len(before[key]), len(target)); survived != want {
				t.Fatalf("%d of the rows holding %v survived %v cut again as %v, want %d",
					survived, key, was, now, want)
			}
			retained += survived
			if len(target) > 1 {
				twice++
			}
		}
		for key, targetVal := range before {
			if len(targetVal) > len(after[key]) {
				removed++
			}
		}
	})
	// A run in which no row was ever kept, or no source ever held one text twice, or
	// nothing was ever removed, exercises none of the three rules.
	// Short mode runs 20 rapid checks; the sample-count floors apply to the full 100-check run.
	if !testing.Short() && (retained < 20 || twice < 10 || removed < 25) {
		t.Fatalf("%d rows were kept, %d texts stood twice in one source, "+
			"and %d texts were cut away", retained, twice, removed)
	}
}

// A large chunk is indexed for its words while it is a leaf, and the small chunks inside it are
// indexed instead when it has them. A large chunk whose text is unchanged follows a change of that state.
func TestAReusedLargeChunkFollowsItsLeafStateInTheWordIndex(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	text := "compost rots down"
	alone := []chunk.Chunk{{Start: 0, Length: len(text), Text: text}}
	divided := []chunk.Chunk{{Start: 0, Length: len(text), Text: text, Small: []chunk.Chunk{
		{Start: 0, Length: 7, Text: "compost"},
		{Start: 7, Length: 10, Text: " rots down"},
	}}}
	source := cutSource(t, db, "library/heap.epub", alone)
	large := getSourceRows(t, db, source)[textOf{hash: hashText(text)}]
	if len(large) != 1 {
		t.Fatalf("the large chunk is held on %v", large)
	}
	indexed := func() int {
		return countRows(t, db, `SELECT count(*) FROM chunks_fts WHERE rowid = ?`, large[0])
	}

	if err := db.Chunks().Repository().ReplaceChunks(t.Context(), getFirstVault().ID, "book", "library/heap.epub", divided); err != nil {
		t.Fatal(err)
	}
	if n := indexed(); n != 0 {
		t.Errorf("the large chunk is indexed for its words beside the small chunks inside it")
	}

	if err := db.Chunks().Repository().ReplaceChunks(t.Context(), getFirstVault().ID, "book", "library/heap.epub", alone); err != nil {
		t.Fatal(err)
	}
	if n := indexed(); n != 1 {
		t.Errorf("the large chunk is a leaf again and is indexed %d times for its words", n)
	}
}
