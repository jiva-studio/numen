package chunk_test

import (
	"encoding/hex"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/chunk"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestUnembeddedChunksAreSmallOnesNewestSourceFirst(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/old.epub", mtime: century + 1, producer: "ocr", hash: "h-old", large: "l", smalls: []string{"o1", "o2"}}.save(t, db)
	source{path: "lib/new.epub", mtime: century + 5, large: "l", smalls: []string{"n1", "n2"}}.save(t, db)
	source{path: "lib/done.epub", mtime: century + 3, large: "l", smalls: []string{"d1"}}.save(t, db)
	source{vault: vaultB, path: "lib/b.epub", mtime: century + 9, large: "l", smalls: []string{"b1"}}.save(t, db)
	embed(t, db, vaultA, "lib/done.epub", 0xF0)

	got := getUnembeddedChunks(t, db, vaultA)
	var paths []string
	for _, p := range got {
		paths = append(paths, p.Path)
	}
	if want := []string{"lib/new.epub", "lib/new.epub", "lib/old.epub", "lib/old.epub"}; !slices.Equal(paths, want) {
		t.Fatalf("unembedded %v, want %v", paths, want)
	}
	first, last := got[0], got[3]
	if first.Start != 100 || first.Length != 50 || first.Location != "" || first.Parent == 0 || first.MTime != century+5 ||
		first.Source == 0 || first.ChunkHash == "" || first.ContentHash == "" || first.Chunk == 0 {
		t.Errorf("the first unembedded chunk is %+v", first)
	}
	if got[1].Start != 150 || got[1].Chunk <= first.Chunk {
		t.Errorf("the second chunk of a source follows the first: %+v after %+v", got[1], first)
	}
	if last.Producer != "ocr" || last.ContentHash != "h-old" || last.MTime != century+1 || last.Source >= first.Source {
		t.Errorf("the last unembedded chunk is %+v", last)
	}
}

func TestGetUnembeddedChunks_OtherRecipeReturnsAllChunks(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/a.epub", large: "l", smalls: []string{"s1", "s2"}}.save(t, db)
	embed(t, db, vaultA, "lib/a.epub", 0xF0)

	same, err := db.Chunks().Vectors().GetUnembeddedChunks(t.Context(), vaultA, recipe, chunk.Cursor{}, 10)
	if err != nil || len(same) != 0 {
		t.Errorf("the recipe the vectors were made under still needs %d, %v", len(same), err)
	}
	other, err := db.Chunks().Vectors().GetUnembeddedChunks(t.Context(), vaultA, "another model", chunk.Cursor{}, 10)
	if err != nil || len(other) != 2 {
		t.Errorf("another recipe needs %d, %v", len(other), err)
	}
}

func TestAWalkOfUnembeddedChunksInPagesVisitsGetDistinctPaths(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/a.epub", mtime: century + 1, large: "l", smalls: []string{"a1", "a2", "a3"}}.save(t, db)
	source{path: "lib/b.epub", mtime: century + 2, large: "l", smalls: []string{"b1", "b2"}}.save(t, db)
	source{path: "lib/c.epub", mtime: century + 2, large: "l", smalls: []string{"c1", "c2"}}.save(t, db)
	queries := queriesOf(db)
	all := getUnembeddedChunks(t, db, vaultA)

	for _, limit := range []int{1, 2, 3} {
		var visited []int64
		var after chunk.Cursor
		for range 20 {
			page, err := queries.GetUnembeddedChunks(t.Context(), vaultA, recipe, after, limit)
			if err != nil {
				t.Fatal(err)
			}
			if len(page) == 0 {
				break
			}
			if len(page) > limit {
				t.Fatalf("a page of %d holds %d", limit, len(page))
			}
			for _, p := range page {
				visited = append(visited, p.Chunk)
			}
			last := page[len(page)-1]
			after = chunk.Cursor{MTime: last.MTime, Source: last.Source, Chunk: last.Chunk}
		}
		var want []int64
		for _, p := range all {
			want = append(want, p.Chunk)
		}
		if !slices.Equal(visited, want) {
			t.Errorf("pages of %d visited %v, want %v", limit, visited, want)
		}
	}
}

func TestGetUnembeddedChunks_CursorPastEndReturnsNone(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/a.epub", mtime: century, large: "l", smalls: []string{"a1"}}.save(t, db)
	queries := queriesOf(db)

	for _, cursor := range [][3]int64{{0, 0, 5}, {0, 5, 0}, {0, 5, 5}, {5, 0, 0}, {5, 0, 5}, {5, 5, 0}} {
		got, err := queries.GetUnembeddedChunks(t.Context(), vaultA, recipe, chunk.Cursor{MTime: cursor[0], Source: cursor[1], Chunk: cursor[2]}, 10)
		if err != nil || len(got) != 0 {
			t.Errorf("cursor %v needs %d, %v", cursor, len(got), err)
		}
	}
	start, err := queries.GetUnembeddedChunks(t.Context(), vaultA, recipe, chunk.Cursor{}, 10)
	if err != nil || len(start) != 1 {
		t.Errorf("a walk from the start needs %d, %v", len(start), err)
	}
}

func TestUnembeddedChunksNeedAPositiveLimitAndAKnownVault(t *testing.T) {
	t.Parallel()
	queries := queriesOf(openIndex(t))
	for _, limit := range []int{0, -1} {
		got, err := queries.GetUnembeddedChunks(t.Context(), vaultA, recipe, chunk.Cursor{}, limit)
		if err == nil || got != nil || !strings.Contains(err.Error(), strconv.Itoa(limit)) {
			t.Errorf("limit %d answered %v, %v", limit, got, err)
		}
	}
	got, err := queries.GetUnembeddedChunks(t.Context(), nobody, recipe, chunk.Cursor{}, 10)
	if err != nil || got != nil {
		t.Errorf("an unknown vault needs %v, %v", got, err)
	}
}

func TestUnembeddedChunksFailOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	if _, err := closed(t).GetUnembeddedChunks(t.Context(), vaultA, recipe, chunk.Cursor{}, 5); err == nil {
		t.Error("a closed index answered")
	}
	seed := func(db *index.DB) { source{path: "lib/a.epub", large: "l", smalls: []string{"s"}}.save(t, db) }
	for name, queries := range map[string]chunkQueries{
		"no vectors":  broken(t, seed, `ALTER TABLE vectors RENAME TO gone`),
		"garbled row": broken(t, seed, `UPDATE chunks SET start = 'abc'`),
	} {
		if _, err := queries.GetUnembeddedChunks(t.Context(), vaultA, recipe, chunk.Cursor{}, 5); err == nil {
			t.Errorf("%s: answered", name)
		}
	}
}

func TestGetProgress_CountsSmallChunksAndEmbeddedByRecipe(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/a.epub", large: "l", smalls: []string{"a1", "a2", "a3"}}.save(t, db)
	source{path: "lib/b.epub", large: "l", smalls: []string{"b1", "b2"}}.save(t, db)
	source{vault: vaultB, path: "lib/c.epub", large: "l", smalls: []string{"c1"}}.save(t, db)
	embed(t, db, vaultA, "lib/a.epub", 0xF0)
	queries := queriesOf(db)

	target, embedded, err := queries.GetProgress(t.Context(), vaultA, recipe)
	if err != nil || target != 5 || embedded != 3 {
		t.Errorf("held %d, embedded %d, %v; want 5 and 3", target, embedded, err)
	}
	target, embedded, err = queries.GetProgress(t.Context(), vaultA, "another model")
	if err != nil || target != 5 || embedded != 0 {
		t.Errorf("under another model held %d, embedded %d, %v; want 5 and 0", target, embedded, err)
	}
	target, embedded, err = queries.GetProgress(t.Context(), nobody, recipe)
	if err != nil || target != 0 || embedded != 0 {
		t.Errorf("an unknown vault held %d, embedded %d, %v", target, embedded, err)
	}
}

func TestProgressFailsOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	target, embedded, err := closed(t).GetProgress(t.Context(), vaultA, recipe)
	if err == nil || target != 0 || embedded != 0 {
		t.Errorf("a closed index answered %d, %d, %v", target, embedded, err)
	}
	removed := broken(t, func(*index.DB) {}, `ALTER TABLE chunks RENAME TO gone`)
	if _, _, err := removed.GetProgress(t.Context(), vaultA, recipe); err == nil {
		t.Error("an index with no chunks answered")
	}
}

func TestCachedVectorsAreFoundByTheHashOfTheirTextBelowTheRecipe(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/a.epub", large: "l", smalls: []string{"a1", "a2"}}.save(t, db)
	chunks := getUnembeddedChunks(t, db, vaultA)
	embed(t, db, vaultA, "lib/a.epub", 0xF0)
	var hashes [][]byte
	for _, p := range chunks {
		raw, err := hex.DecodeString(p.ChunkHash)
		if err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, raw)
	}

	got, err := db.Chunks().Vectors().GetKeptVectors(t.Context(), recipe, append([][]byte{nil, {}}, hashes...))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d vectors, want 2: %v", len(got), got)
	}
	for _, p := range chunks {
		if !slices.Equal(got[p.ChunkHash], seedBytes(0xF0)) {
			t.Errorf("the vector kept under %s is not the one saved", p.ChunkHash)
		}
	}
	elsewhere, err := db.Chunks().Vectors().GetKeptVectors(t.Context(), "another model", hashes)
	if err != nil || len(elsewhere) != 0 {
		t.Errorf("another recipe found %d, %v", len(elsewhere), err)
	}
	one, err := db.Chunks().Vectors().GetKeptVectors(t.Context(), recipe, hashes[:1])
	if err != nil || len(one) != 1 {
		t.Errorf("one hash found %d, %v", len(one), err)
	}
}

func TestCachedVectorsOfNoHashAreNone(t *testing.T) {
	t.Parallel()
	queries := queriesOf(openIndex(t))
	for _, of := range [][][]byte{nil, {}, {nil}, {{}, nil}} {
		got, err := queries.GetKeptVectors(t.Context(), recipe, of)
		if err != nil || got != nil {
			t.Errorf("%v answered %v, %v", of, got, err)
		}
	}
	got, err := queries.GetKeptVectors(t.Context(), recipe, [][]byte{{1, 2, 3}})
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("a hash nothing was made for answered %v, %v", got, err)
	}
}

func TestCachedVectorsFailOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	hashes := [][]byte{{1, 2, 3}}
	if _, err := closed(t).GetKeptVectors(t.Context(), recipe, hashes); err == nil {
		t.Error("a closed index answered")
	}
	removed := broken(t, func(*index.DB) {}, `ALTER TABLE vectors RENAME TO gone`)
	if _, err := removed.GetKeptVectors(t.Context(), recipe, hashes); err == nil {
		t.Error("an index with no vectors answered")
	}
}

func TestASourceTextReturnsWhatMadeItAndTheFileItWasMadeFrom(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/scan.pdf", kind: "book", size: 321, mtime: century + 7, producer: "ocr", hash: "h-scan"}.save(t, db)
	source{path: "lib/plain.epub", size: 12}.save(t, db)
	source{vault: vaultB, path: "lib/theirs.pdf", producer: "ocr"}.save(t, db)
	queries := queriesOf(db)

	got, found, err := queries.GetSourceText(t.Context(), vaultA, "lib/scan.pdf")
	want := chunk.SourceText{Path: "lib/scan.pdf", Producer: "ocr", ContentHash: "h-scan", Recipe: "epub", Size: 321, MTime: century + 7}
	if err != nil || !found || got != want {
		t.Errorf("got %+v, %v, %v; want %+v", got, found, err, want)
	}
	plain, found, err := queries.GetSourceText(t.Context(), vaultA, "lib/plain.epub")
	if err != nil || !found || plain.Producer != "" || plain.Size != 12 || plain.Path != "lib/plain.epub" {
		t.Errorf("a source made of its own bytes is %+v, %v, %v", plain, found, err)
	}
	for name, ask := range map[string]struct {
		vault domain.VaultID
		path  string
	}{
		"no such path":  {vaultA, "lib/none.pdf"},
		"other vault":   {vaultA, "lib/theirs.pdf"},
		"unknown vault": {nobody, "lib/scan.pdf"},
	} {
		got, found, err := queries.GetSourceText(t.Context(), ask.vault, ask.path)
		if err != nil || found || got != (chunk.SourceText{}) {
			t.Errorf("%s: %+v, %v, %v", name, got, found, err)
		}
	}
}

func TestASourceTextFailsOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	if _, found, err := closed(t).GetSourceText(t.Context(), vaultA, "lib/a.pdf"); err == nil || found {
		t.Errorf("a closed index answered %v, %v", found, err)
	}
	for name, statement := range map[string]string{
		"no sources":  `ALTER TABLE sources RENAME TO gone`,
		"garbled row": `UPDATE sources SET size = 'abc'`,
	} {
		queries := broken(t, func(db *index.DB) { source{path: "lib/a.pdf"}.save(t, db) }, statement)
		_, found, err := queries.GetSourceText(t.Context(), vaultA, "lib/a.pdf")
		if err == nil || found || !strings.Contains(err.Error(), "lib/a.pdf") {
			t.Errorf("%s: answered %v, %v", name, found, err)
		}
	}
}

func TestRecognizedSourcesAreTheOnesAProducerMadeTheTextOf(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/b.pdf", producer: "ocr", hash: "h-b"}.save(t, db)
	source{path: "lib/a.pdf", producer: "asr", hash: "h-a"}.save(t, db)
	source{path: "lib/c.pdf", producer: "ocr"}.save(t, db)
	source{path: "lib/plain.epub"}.save(t, db)
	source{path: "notes/n.md", kind: "note", producer: "ocr"}.save(t, db)
	source{vault: vaultB, path: "lib/theirs.pdf", producer: "ocr"}.save(t, db)
	queries := queriesOf(db)

	got, err := queries.GetRecognizedSources(t.Context(), vaultA, "book")
	if err != nil {
		t.Fatal(err)
	}
	want := []chunk.SourceText{
		{Path: "lib/a.pdf", Producer: "asr", ContentHash: "h-a"},
		{Path: "lib/b.pdf", Producer: "ocr", ContentHash: "h-b"},
		{Path: "lib/c.pdf", Producer: "ocr", ContentHash: "hash-lib/c.pdf"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	none, err := queries.GetRecognizedSources(t.Context(), nobody, "book")
	if err != nil || none != nil {
		t.Errorf("an unknown vault answered %v, %v", none, err)
	}
}

func TestRecognizedSourcesFailOnAClosedOrBrokenIndex(t *testing.T) {
	t.Parallel()
	if _, err := closed(t).GetRecognizedSources(t.Context(), vaultA, "book"); err == nil {
		t.Error("a closed index answered")
	}
	removed := broken(t, func(*index.DB) {}, `ALTER TABLE sources RENAME TO gone`)
	if _, err := removed.GetRecognizedSources(t.Context(), vaultA, "book"); err == nil {
		t.Error("an index with no sources answered")
	}
}

func TestEveryQueryFailsWhenTheVaultCannotBeLooked(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	q := broken(t, func(*index.DB) {}, `ALTER TABLE vaults RENAME TO gone`)
	kinds := []domain.SourceKind{domain.KindFile}

	checks := map[string]func() error{
		"GetFingerprints": func() error { _, err := q.GetFileStats(ctx, vaultA, "book"); return err },
		"GetSourcesUnder": func() error { _, err := q.GetSourcesUnder(ctx, vaultA, "p"); return err },
		"FindLexical": func() error {
			_, err := q.FindLexical(ctx, vaultA, sourcedomain.LexicalQuery{Text: "w", Kinds: kinds, Limit: 5})
			return err
		},
		"GetNamedSections": func() error {
			_, err := q.GetNamedSections(ctx, vaultA, sourcedomain.LexicalQuery{Text: "w", Kinds: kinds, Limit: 5})
			return err
		},
		"FindNearest": func() error {
			_, err := q.FindNearest(ctx, vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: 5, Floor: -1})
			return err
		},
		"GetUnchunkedSources": func() error { _, err := q.GetUnchunkedSources(ctx, vaultA, "book", 5); return err },
		"GetSourcesWithOtherRecipe": func() error {
			_, err := q.GetSourcesWithOtherRecipe(ctx, vaultA, "book", []string{"r"}, 5)
			return err
		},
		"GetUnembeddedChunks": func() error { _, err := q.GetUnembeddedChunks(ctx, vaultA, recipe, chunk.Cursor{}, 5); return err },
		"GetProgress":         func() error { _, _, err := q.GetProgress(ctx, vaultA, recipe); return err },
		"GetRecognizedSources": func() error {
			_, err := q.GetRecognizedSources(ctx, vaultA, "book")
			return err
		},
	}
	for name, check := range checks {
		if err := check(); err == nil {
			t.Errorf("%s answered although the vault could not be looked up", name)
		}
	}

	p, found, err := q.GetRecord(ctx, vaultA, 1)
	if err == nil || found || p != (chunk.Record{}) {
		t.Errorf("GetRecord answered %+v, %v, %v", p, found, err)
	}
	text, found, err := q.GetSourceText(ctx, vaultA, "p")
	if err == nil || found || text != (chunk.SourceText{}) {
		t.Errorf("GetSourceText answered %+v, %v, %v", text, found, err)
	}
	target, embedded, err := q.GetProgress(ctx, vaultA, recipe)
	if err == nil || target != 0 || embedded != 0 {
		t.Errorf("GetProgress answered %d, %d, %v", target, embedded, err)
	}
}

func TestACursorOfOneIsAPositionAndNotTheStart(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/a.epub", mtime: century, large: "l", smalls: []string{"a1"}}.save(t, db)
	for _, cursor := range [][3]int64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}} {
		got, err := db.Chunks().Vectors().GetUnembeddedChunks(t.Context(), vaultA, recipe, chunk.Cursor{MTime: cursor[0], Source: cursor[1], Chunk: cursor[2]}, 10)
		if err != nil || len(got) != 0 {
			t.Errorf("cursor %v needs %d, %v", cursor, len(got), err)
		}
	}
}

func TestASourceModifiedAtTheLatestInstantIsStillWalked(t *testing.T) {
	t.Parallel()
	db := openIndex(t)
	source{path: "lib/last.epub", mtime: math.MaxInt64, large: "l", smalls: []string{"x"}}.save(t, db)
	got, err := db.Chunks().Vectors().GetUnembeddedChunks(t.Context(), vaultA, recipe, chunk.Cursor{}, 10)
	if err != nil || len(got) != 1 {
		t.Errorf("a walk from the start needs %d, %v", len(got), err)
	}
}

func TestASearchByMeaningThatNothingReachesAnswersWithNoChunks(t *testing.T) {
	t.Parallel()
	got, err := queriesOf(meaningFixture(t)).FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: 5, Floor: 2})
	if err != nil || got != nil {
		t.Errorf("a floor nothing reaches answered %v, %v", got, err)
	}
}

func TestAChunkWhoseOffsetIsNoNumberIsACorruptRow(t *testing.T) {
	t.Parallel()
	queries := broken(t, func(db *index.DB) {
		source{path: "lib/a.epub", large: "t", smalls: []string{"t"}}.save(t, db)
		embed(t, db, vaultA, "lib/a.epub", 0xF0)
	}, `UPDATE chunks SET start = 'abc'`)
	got, err := queries.FindNearest(t.Context(), vaultA, sourcedomain.NearestQuery{Recipe: recipe, Vector: seedVector(0xF0), Limit: 5, Floor: -1})
	if err == nil || got != nil {
		t.Errorf("answered %v, %v", got, err)
	}
}
