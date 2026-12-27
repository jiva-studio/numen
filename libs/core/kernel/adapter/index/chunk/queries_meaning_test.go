package chunk_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func meaningFixture(t *testing.T) *index.DB {
	t.Helper()
	db := openIndex(t)
	for _, b := range []struct {
		vault domain.VaultID
		path  string
		kind  string
		seed  byte
	}{
		{vaultA, "lib/near.epub", "file", 0xF0},
		{vaultA, "lib/middle.epub", "file", 0xF8},
		{vaultA, "lib/far.epub", "file", 0x0F},
		{vaultA, "notes/far.md", "note", 0x0F},
		{vaultB, "lib/elsewhere.epub", "file", 0xF0},
	} {
		source{
			vault: b.vault, path: b.path, kind: b.kind, producer: "ocr", hash: "h-" + b.path,
			large: "large " + b.path, smalls: []string{"first " + b.path, "second " + b.path},
		}.save(t, db)
		embed(t, db, b.vault, b.path, b.seed)
	}
	return db
}

func TestASearchByMeaningAnswersNearestFirstWithWhereEachExists(t *testing.T) {
	t.Parallel()
	db := meaningFixture(t)

	got, err := queriesOf(db).FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: 10, Floor: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 8 {
		t.Fatalf("got %d passages, want the 8 small chunks of the vault: %v", len(got), getSources(got))
	}
	want := []string{"lib/near.epub", "lib/near.epub", "lib/middle.epub", "lib/middle.epub"}
	if !slices.Equal(getSources(got)[:4], want) {
		t.Errorf("the nearest are %v, want %v", getSources(got)[:4], want)
	}
	first := got[0]
	if first.Kind != domain.KindFile || first.VersionID != "ocr" || first.FileHash != "h-lib/near.epub" ||
		first.Start != 100 || first.Length != 100 || first.PlaceLabel != "chapter 1" {
		t.Errorf("the nearest is %+v, want the large chunk it is inside", first)
	}
	hits := []int{got[0].MatchOffset, got[1].MatchOffset}
	slices.Sort(hits)
	if !slices.Equal(hits, []int{0, 50}) {
		t.Errorf("the two small chunks of the nearest book begin at %v inside it, want 0 and 50", hits)
	}
	if got[0].ChunkID == got[1].ChunkID {
		t.Errorf("two answers name %q", got[0].ChunkID)
	}
}

func TestFindNearest_HonorsLimit(t *testing.T) {
	t.Parallel()
	db := meaningFixture(t)
	queries := queriesOf(db)

	for _, limit := range []int{1, 3} {
		got, err := queries.FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: limit, Floor: -1})
		if err != nil || len(got) != limit {
			t.Errorf("asked for %d, got %d, %v", limit, len(got), err)
		}
	}
	both, err := queries.FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: 8, Floor: -1})
	if err != nil || len(both) != 8 {
		t.Errorf("asked for exactly what there is, got %d, %v", len(both), err)
	}
}

func TestASearchByMeaningAnswersNothingBelowTheFloor(t *testing.T) {
	t.Parallel()
	db := meaningFixture(t)
	got, err := queriesOf(db).FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: 10, Floor: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range got {
		if strings.Contains(p.Path, "far") {
			t.Errorf("%s is opposite the query and answers", p.Path)
		}
	}
	if len(got) != 4 {
		t.Errorf("got %d passages, want the 4 near enough", len(got))
	}
}

func TestASearchByMeaningStaysInItsKindsRecipeAndVault(t *testing.T) {
	t.Parallel()
	db := meaningFixture(t)
	queries := queriesOf(db)

	notes, err := queries.FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0x0F), Kinds: []domain.SourceKind{domain.KindNote}, Limit: 10, Floor: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 2 || slices.ContainsFunc(notes, func(p domain.SearchResult) bool { return p.Kind != domain.KindNote }) {
		t.Errorf("a search of notes answered %v", getSources(notes))
	}
	other, err := queries.FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: "another model", Vector: seedVector(0xF0), Limit: 10, Floor: -1})
	if err != nil || len(other) != 0 {
		t.Errorf("a recipe nothing was made under answered %d, %v", len(other), err)
	}
	b, err := queries.FindNearest(t.Context(), vaultB, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: 10, Floor: -1})
	if err != nil || !slices.Equal(getSources(b), []string{"lib/elsewhere.epub", "lib/elsewhere.epub"}) {
		t.Errorf("the other vault answered %v, %v", getSources(b), err)
	}
}

func TestASearchByMeaningHasNothingToSayWithoutAQueryOrAVault(t *testing.T) {
	t.Parallel()
	queries := queriesOf(meaningFixture(t))

	for _, empty := range [][]float32{nil, {}} {
		got, err := queries.FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: empty, Limit: 10, Floor: -1})
		if err != nil || got != nil {
			t.Errorf("an empty query answered %v, %v", got, err)
		}
	}
	got, err := queries.FindNearest(t.Context(), nobody, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: 10, Floor: -1})
	if err != nil || got != nil {
		t.Errorf("an unknown vault answered %v, %v", got, err)
	}
	for _, limit := range []int{0, -2} {
		got, err := queries.FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: limit, Floor: -1})
		if err == nil || got != nil || !strings.Contains(err.Error(), strconv.Itoa(limit)) {
			t.Errorf("limit %d answered %v, %v", limit, got, err)
		}
	}
}

func TestASearchByMeaningFailsOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	seed := func(db *index.DB) {
		source{path: "lib/a.epub", large: "t", smalls: []string{"t"}}.save(t, db)
		embed(t, db, vaultA, "lib/a.epub", 0xF0)
	}
	for name, queries := range map[string]chunkQueries{
		"closed":    closed(t),
		"no coarse": broken(t, seed, `DROP TABLE chunks_vec`),
		"no vector": broken(t, seed, `ALTER TABLE vectors RENAME TO gone`),
	} {
		if _, err := queries.FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: 5, Floor: -1}); err == nil {
			t.Errorf("%s: a search answered", name)
		}
	}
}

func TestAChunkWhoseVectorIsOfAnotherWidthIsACorruptRow(t *testing.T) {
	t.Parallel()
	queries := broken(t, func(db *index.DB) {
		source{path: "lib/a.epub", large: "t", smalls: []string{"t"}}.save(t, db)
		embed(t, db, vaultA, "lib/a.epub", 0xF0)
	})
	if _, err := queries.FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0)[:512], Limit: 5, Floor: -1}); err == nil {
		t.Error("a query of 512 dimensions was compared to vectors of 1024")
	}
}

func TestARecordIsWhereOneChunkIsReadFrom(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{
		path: "lib/a.epub", producer: "ocr", hash: "h-a", location: "chapter 7",
		large: "large", smalls: []string{"first", "second"},
	}.save(t, db)
	source{vault: vaultB, path: "lib/b.epub", large: "other", smalls: []string{"x"}}.save(t, db)
	queries := queriesOf(db)

	unembedded := getUnembeddedChunks(t, db, vaultA)
	if len(unembedded) != 2 {
		t.Fatalf("got %d small chunks, want 2", len(unembedded))
	}
	small := unembedded[1]
	got, found, err := queries.GetRecord(t.Context(), vaultA, small.Chunk)
	if err != nil || !found {
		t.Fatalf("the small chunk is not found: %v", err)
	}
	if got.Chunk != small.Chunk || got.Path != "lib/a.epub" || got.Producer != "ocr" || got.ContentHash != "h-a" ||
		got.Start != 150 || got.Length != 50 || got.Location != "" || got.Parent != small.Parent || got.Parent == 0 {
		t.Errorf("the small chunk is %+v, want it at 150 for 50, inside %d", got, small.Parent)
	}

	large, found, err := queries.GetRecord(t.Context(), vaultA, small.Parent)
	if err != nil || !found {
		t.Fatalf("the large chunk is not found: %v", err)
	}
	if large.Chunk != small.Parent || large.Start != 100 || large.Length != 100 || large.Location != "chapter 7" || large.Parent != 0 {
		t.Errorf("the large chunk is %+v, and is inside nothing", large)
	}

	for name, ask := range map[string]struct {
		vault domain.VaultID
		chunk int64
	}{
		"another vault": {vaultB, small.Chunk},
		"no such chunk": {vaultA, 987654},
		"unknown vault": {nobody, small.Chunk},
	} {
		got, found, err := queries.GetRecord(t.Context(), ask.vault, ask.chunk)
		if err != nil || found || got != (chunk.Record{}) {
			t.Errorf("%s: %+v, %v, %v", name, got, found, err)
		}
	}
}

func TestARecordFailsOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	if _, _, err := closed(t).GetRecord(t.Context(), vaultA, 1); err == nil {
		t.Error("a closed index answered")
	}
	seed := func(db *index.DB) {
		source{path: "lib/a.epub", large: "t", smalls: []string{"t"}}.save(t, db)
	}
	for name, queries := range map[string]chunkQueries{
		"no chunks":   broken(t, seed, `ALTER TABLE chunks RENAME TO gone`),
		"garbled row": broken(t, seed, `UPDATE chunks SET start = 'abc'`),
	} {
		if _, found, err := queries.GetRecord(t.Context(), vaultA, 1); err == nil || found {
			t.Errorf("%s: answered %v, %v", name, found, err)
		}
	}
}

func TestSourcesWithNoSmallChunkOweTheSplit(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/c-cut.epub", large: "l", smalls: []string{"s"}}.save(t, db)
	source{path: "lib/b-large-only.epub", large: "l"}.save(t, db)
	source{path: "lib/a-nothing.epub"}.save(t, db)
	source{path: "lib/d-nothing.epub"}.save(t, db)
	source{path: "notes/e.md", kind: "note"}.save(t, db)
	source{vault: vaultB, path: "lib/f.epub"}.save(t, db)
	queries := queriesOf(db)

	got, err := queries.GetUnchunkedSources(t.Context(), vaultA, "book", 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"lib/a-nothing.epub", "lib/b-large-only.epub", "lib/d-nothing.epub"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	page, err := queries.GetUnchunkedSources(t.Context(), vaultA, "book", 2)
	if err != nil || len(page) != 2 {
		t.Errorf("a page of 2 holds %v, %v", page, err)
	}
	none, err := queries.GetUnchunkedSources(t.Context(), nobody, "book", 10)
	if err != nil || none != nil {
		t.Errorf("an unknown vault needs %v, %v", none, err)
	}
	for _, limit := range []int{0, -1} {
		if _, err := queries.GetUnchunkedSources(t.Context(), vaultA, "book", limit); err == nil || !strings.Contains(err.Error(), "unchunked") {
			t.Errorf("limit %d: %v", limit, err)
		}
	}
}

func TestSourcesOfAnotherRecipeOweTheExtractionAgain(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/a-old.epub", recipe: "epub-1"}.save(t, db)
	source{path: "lib/b-current.epub", recipe: "epub-2"}.save(t, db)
	source{path: "lib/c-other.epub", recipe: "pdf-1"}.save(t, db)
	source{path: "lib/d-none.epub"}.save(t, db)
	source{path: "notes/e.md", kind: "note", recipe: "old"}.save(t, db)
	source{vault: vaultB, path: "lib/f.epub", recipe: "old"}.save(t, db)
	queries := queriesOf(db)

	got, err := queries.GetSourcesWithOtherRecipe(t.Context(), vaultA, "book", []string{"epub-2", "pdf-1"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"lib/a-old.epub", "lib/d-none.epub"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	page, err := queries.GetSourcesWithOtherRecipe(t.Context(), vaultA, "book", []string{"x"}, 1)
	if err != nil || len(page) != 1 {
		t.Errorf("a page of 1 holds %v, %v", page, err)
	}
	for _, limit := range []int{0, -1} {
		if _, err := queries.GetSourcesWithOtherRecipe(t.Context(), vaultA, "book", nil, limit); err == nil || !strings.Contains(err.Error(), "stale_recipe") {
			t.Errorf("limit %d: %v", limit, err)
		}
	}
}

func TestListsOfPathsFailOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	if _, err := closed(t).GetUnchunkedSources(t.Context(), vaultA, "book", 5); err == nil {
		t.Error("a closed index answered")
	}
	seed := func(db *index.DB) { source{path: "lib/a.epub"}.save(t, db) }
	removed := broken(t, seed, `ALTER TABLE sources RENAME TO gone`)
	if _, err := removed.GetUnchunkedSources(t.Context(), vaultA, "book", 5); err == nil {
		t.Error("an index with no sources answered")
	}
}

func TestGetBestSimilarity_IsOfTheNearestChunkOfTheVault(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/one.epub", large: "one", smalls: []string{"one"}}.save(t, db)
	source{vault: vaultB, path: "lib/two.epub", large: "two", smalls: []string{"two"}}.save(t, db)
	embed(t, db, vaultA, "lib/one.epub", 0x00)
	embed(t, db, vaultB, "lib/two.epub", 0xff)

	for _, one := range []struct {
		name     string
		recipe   string
		query    []float32
		min, max float64
	}{
		{"the vector of a chunk", recipe, seedVector(0x00), 0.99, 1.01},
		{"the opposite vector", recipe, seedVector(0xff), -1.01, -0.9},
		{"another recipe", "another", seedVector(0x00), 0, 0},
		{"no vector", recipe, nil, 0, 0},
	} {
		got, err := queriesOf(db).GetBestSimilarity(t.Context(), vaultA, one.recipe, one.query)
		if err != nil || got < one.min || got > one.max {
			t.Errorf("%s: similarity %v, %v, want %v to %v", one.name, got, err, one.min, one.max)
		}
	}
}
