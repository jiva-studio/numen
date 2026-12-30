package index

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func openBreakingDB(t *testing.T) (*DB, *faults) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "index.db")
	newMigratedTemplate().CopyTo(t, path)
	pool, faults := openBreakingMigration(t, path)
	db := &DB{write: pool, read: pool}
	if err := db.Vaults().Repository().Register(t.Context(), getFirstVault().ID); err != nil {
		t.Fatal(err)
	}
	return db, faults
}

func readWidth(t *testing.T, db *DB) (int, string) {
	t.Helper()
	width, err := getVectorWidth(t.Context(), db.write)
	if err != nil {
		t.Fatal(err)
	}
	recipe, _, err := readCoarseRecipe(t.Context(), db.write)
	if err != nil {
		t.Fatal(err)
	}
	return width, recipe
}

// Fitting the vector index is all or nothing: a step that fails is reported, and
// the index keeps the width and the recipe it held.
func TestAFitThatFailsPreservesTheVectorIndexAsItWas(t *testing.T) {
	t.Parallel()
	for _, step := range []struct {
		name   string
		breaks func(string) bool
	}{
		{"reading the width", containing("name = 'chunks_vec'")},
		{"reading the recipe", containing("FROM coarse_recipe c")},
		{"beginning the transaction", func(query string) bool { return query == "BEGIN" }},
		{"dropping the old index", containing("DROP TABLE IF EXISTS chunks_vec")},
		{"reading the vectors the recipe holds", containing("FROM vectors v JOIN chunks")},
		{"filling the index", containing("INSERT INTO chunks_vec")},
		{"recording the recipe", containing("INSERT INTO coarse_recipe")},
		{"recording the name of the recipe", containing("INSERT INTO vector_recipes")},
	} {
		t.Run(step.name, func(t *testing.T) {
			ctx := t.Context()
			db, faults := openBreakingDB(t)
			if err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), "test model"); err != nil {
				t.Fatal(err)
			}
			embedAtWidth(t, db, getFirstVault(), 384)
			if err := db.Chunks().VectorIndex().FitVectors(ctx, 1024, narrowRecipe(1024), "test model"); err != nil {
				t.Fatal(err)
			}
			faults.breakWhere(t, step.breaks)

			err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), "test model")
			faults.stop()
			if !errors.Is(err, errBroken) {
				t.Fatalf("fitting answered %v", err)
			}
			width, recipe := readWidth(t, db)
			if width != 1024 || recipe != narrowRecipe(1024) {
				t.Errorf("the vector index holds width %d under %q, want 1024 under %q", width, recipe, narrowRecipe(1024))
			}
		})
	}
}

// held.
func TestAWidthOfNoDimensionsIsRefused(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	fit(t, db, testRecipe)

	for _, dims := range []int{0, -1} {
		err := db.Chunks().VectorIndex().FitVectors(t.Context(), dims, testRecipe, "test model")
		if err == nil || !strings.Contains(err.Error(), "is not a vector") {
			t.Errorf("a vector index of %d dimensions was answered %v", dims, err)
		}
	}
	if width, _ := readWidth(t, db); width != 1024 {
		t.Errorf("the vector index holds width %d, want 1024", width)
	}
}

// An index without a vector index receives one of the requested width.
func TestAnIndexWithoutAVectorIndexIsGivenOne(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	if _, err := db.write.ExecContext(t.Context(), `DROP TABLE chunks_vec`); err != nil {
		t.Fatal(err)
	}

	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), 384, narrowRecipe(384), "test model"); err != nil {
		t.Fatal(err)
	}
	if width, _ := readWidth(t, db); width != 384 {
		t.Errorf("the vector index holds width %d, want 384", width)
	}
}

// A vector index whose width cannot be read is reported and left standing.
func TestAVectorIndexOfUnreadableWidthIsReported(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := openDB(t)
	for _, statement := range []string{
		`DROP TABLE chunks_vec`,
		`CREATE VIRTUAL TABLE chunks_vec USING vec0 (chunk_id integer primary key, coarse float[8])`,
	} {
		if _, err := db.write.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), "test model"); err == nil {
		t.Fatal("a vector index of unreadable width was fitted over")
	}
	var created string
	if err := db.write.QueryRowContext(ctx,
		`SELECT sql FROM sqlite_master WHERE name = 'chunks_vec'`).Scan(&created); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(created, "float[8]") {
		t.Errorf("the vector index was replaced by %s", created)
	}
}

// Every positive width is a vector, down to a single dimension.
func TestTheNarrowestWidthIsFitted(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), 1, testRecipe, "test model"); err != nil {
		t.Fatal(err)
	}
	if width, _ := readWidth(t, db); width != 8 {
		t.Errorf("the coarse index holds %d bits, want 8", width)
	}
	if _, width, err := readCoarseRecipe(t.Context(), db.write); err != nil || width != 1 {
		t.Errorf("the recipe holds width %d, error %v, want 1", width, err)
	}
}

func TestFittingWidthsThatShareTheSameByteCount(t *testing.T) {
	t.Parallel()
	db, faults := openBreakingDB(t)
	index := db.Chunks().VectorIndex()
	const dims = 300
	recipe := narrowRecipe(dims)
	if err := index.FitVectors(t.Context(), dims, recipe, "test model"); err != nil {
		t.Fatal(err)
	}
	embedAtWidth(t, db, getFirstVault(), dims)

	faults.breakOn(t, "DROP TABLE IF EXISTS chunks_vec")
	err := index.FitVectors(t.Context(), dims, recipe, "renamed model")
	faults.stop()
	if err != nil {
		t.Fatalf("refitting the same width rebuilt the index: %v", err)
	}
	if err := index.FitVectors(t.Context(), 304, recipe, "wider model"); err != nil {
		t.Fatal(err)
	}
	if rows := countRows(t, db, `SELECT count(*) FROM chunks_vec`); rows != 0 {
		t.Errorf("got %d rows for the wider model, want 0", rows)
	}
}

// The width of an index holding no vector index is nothing.
func TestAnIndexWithoutAVectorIndexContainsNoWidth(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	if _, err := db.write.ExecContext(t.Context(), `DROP TABLE chunks_vec`); err != nil {
		t.Fatal(err)
	}
	width, err := getVectorWidth(t.Context(), db.write)
	if width != 0 || err != nil {
		t.Errorf("got %d, %v", width, err)
	}
}

// A width that cannot be read is absent, and the report states why.
func TestAWidthThatCannotBeReadIsNothing(t *testing.T) {
	t.Parallel()
	t.Run("the catalog cannot be read", func(t *testing.T) {
		db, faults := openBreakingDB(t)
		faults.breakOn(t, "name = 'chunks_vec'")
		width, err := getVectorWidth(t.Context(), db.write)
		faults.stop()
		if width != 0 || !errors.Is(err, errBroken) {
			t.Errorf("got %d, %v", width, err)
		}
	})
	t.Run("the table says nothing of its width", func(t *testing.T) {
		db := openDB(t)
		for _, statement := range []string{
			`DROP TABLE chunks_vec`,
			`CREATE VIRTUAL TABLE chunks_vec USING vec0 (chunk_id integer primary key, coarse float[8])`,
		} {
			if _, err := db.write.ExecContext(t.Context(), statement); err != nil {
				t.Fatal(err)
			}
		}
		width, err := getVectorWidth(t.Context(), db.write)
		if width != 0 || err == nil {
			t.Errorf("got %d, %v", width, err)
		}
	})
}

// A recipe that cannot be read is reported, with the recipe nothing and none
// recorded.
func TestARecipeThatCannotBeReadIsReported(t *testing.T) {
	t.Parallel()
	db, faults := openBreakingDB(t)
	faults.breakOn(t, "FROM coarse_recipe c")
	recipe, width, err := readCoarseRecipe(t.Context(), db.write)
	faults.stop()
	if !errors.Is(err, errBroken) || recipe != "" || width != 0 {
		t.Errorf("got %q, %d, %v", recipe, width, err)
	}
}

// Fitting reports the vectors it could not read, and leaves the index as it was.
func TestFitVectors_PreservesIndexOnReadFailure(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name       string
		unreadable bool
	}{
		{"a vector that cannot be taken", true},
		{"a read that ends in an error", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			db, faults := openBreakingDB(t)
			if err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), "test model"); err != nil {
				t.Fatal(err)
			}
			embedAtWidth(t, db, getFirstVault(), 384)
			if err := db.Chunks().VectorIndex().FitVectors(ctx, 1024, narrowRecipe(1024), "test model"); err != nil {
				t.Fatal(err)
			}
			faults.breakRows(t, "FROM vectors v JOIN chunks", c.unreadable)

			err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), "test model")
			if err == nil || !strings.Contains(err.Error(), "the vectors the recipe holds") {
				t.Fatalf("fitting answered %v", err)
			}
			if errors.Unwrap(err) == nil || (!c.unreadable && !errors.Is(err, errBroken)) {
				t.Errorf("the cause was lost: %v", err)
			}
			width, recipe := readWidth(t, db)
			if width != 1024 || recipe != narrowRecipe(1024) {
				t.Errorf("the vector index holds width %d under %q", width, recipe)
			}
		})
	}
}
