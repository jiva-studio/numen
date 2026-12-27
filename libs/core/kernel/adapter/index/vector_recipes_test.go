package index

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
)

// hashBytes is the length of the address a vector is kept under, the SHA-256 of its text.
const hashBytes = 32

func readRecipes(t *testing.T, db *DB) []searchsource.RecipeUsage {
	t.Helper()
	recipes, err := db.Chunks().VectorIndex().ListRecipes(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return recipes
}

func embedTwoRecipes(t *testing.T, db *DB) {
	t.Helper()
	for _, fitted := range []struct {
		dims int
		name string
	}{{1024, "Wide model"}, {384, "Small model"}} {
		if err := db.Chunks().VectorIndex().FitVectors(t.Context(), fitted.dims, narrowRecipe(fitted.dims), fitted.name); err != nil {
			t.Fatal(err)
		}
		embedAtWidth(t, db, getFirstVault(), fitted.dims)
	}
}

// Every recipe the index keeps vectors of is listed with the bytes they take. The one the coarse index
// was filled from is the current one; a recipe the index has no record of is listed by the width of
// its vectors and without a name.
func TestListingTheRecipesTheIndexKeepsVectorsOf(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	embedTwoRecipes(t, db)
	// The index of an earlier build kept vectors and recorded no names.
	if _, err := db.write.ExecContext(t.Context(), `DELETE FROM vector_recipes WHERE recipe = ?`, narrowRecipe(1024)); err != nil {
		t.Fatal(err)
	}

	want := []searchsource.RecipeUsage{
		{Recipe: narrowRecipe(1024), Width: 1024, Bytes: 1024 + hashBytes},
		{Recipe: narrowRecipe(384), Name: "Small model", Width: 384, Bytes: 384 + hashBytes, IsCurrent: true},
	}
	if got := readRecipes(t, db); !slices.Equal(got, want) {
		t.Errorf("listed %+v, want %+v", got, want)
	}
}

// A recipe the index was fitted to and holds no vector of yet is listed, as taking no space.
func TestARecipeWithoutVectorsIsListedAsTakingNoSpace(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), 1024, narrowRecipe(1024), "Wide model"); err != nil {
		t.Fatal(err)
	}

	want := []searchsource.RecipeUsage{{Recipe: narrowRecipe(1024), Name: "Wide model", Width: 1024, IsCurrent: true}}
	if got := readRecipes(t, db); !slices.Equal(got, want) {
		t.Errorf("listed %+v, want %+v", got, want)
	}
}

// An index fitted before it recorded names gets the name at the next fit to the same recipe, which
// changes nothing else.
func TestFittingTheSameRecipeAgainRecordsItsName(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := t.Context()
	for _, name := range []string{"Small model", "Small model, renamed"} {
		if err := db.Chunks().VectorIndex().FitVectors(ctx, 384, narrowRecipe(384), name); err != nil {
			t.Fatal(err)
		}
	}

	if got := readRecipes(t, db); len(got) != 1 || got[0].Name != "Small model, renamed" {
		t.Errorf("listed %+v, want the recipe under its last name", got)
	}
}

// Deleting a recipe deletes its vectors, its similarity floors and its record; the other recipe keeps
// all of its own.
func TestDeleteRecipeKeepsTheVectorsOfOtherRecipes(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := t.Context()
	floors := db.Vaults().SearchFloors()
	embedTwoRecipes(t, db)
	for _, dims := range []int{384, 1024} {
		if err := floors.WriteFloor(ctx, getFirstVault(), narrowRecipe(dims), 0.5); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.Chunks().VectorIndex().DeleteRecipe(ctx, narrowRecipe(1024)); err != nil {
		t.Fatal(err)
	}

	want := []searchsource.RecipeUsage{{Recipe: narrowRecipe(384), Name: "Small model", Width: 384, Bytes: 384 + hashBytes, IsCurrent: true}}
	if got := readRecipes(t, db); !slices.Equal(got, want) {
		t.Errorf("listed %+v, want %+v", got, want)
	}
	if _, found, err := floors.ReadFloor(ctx, getFirstVault(), narrowRecipe(1024)); err != nil || found {
		t.Errorf("the floor of the deleted recipe is still there: %v", err)
	}
	if _, found, err := floors.ReadFloor(ctx, getFirstVault(), narrowRecipe(384)); err != nil || !found {
		t.Errorf("the floor of the other recipe went: %v", err)
	}
}

// A deletion that fails deletes nothing, and a listing that fails is reported.
func TestDeletingAndListingRecipesReportTheirFailure(t *testing.T) {
	t.Parallel()
	for _, step := range []struct {
		name   string
		breaks string
		run    func(db *DB) error
	}{
		{"deleting the record", "DELETE FROM vector_recipes", func(db *DB) error {
			// The coarse index no longer records the recipe, so the deletion is not refused as current.
			if _, err := db.write.ExecContext(t.Context(), `DELETE FROM coarse_recipe`); err != nil {
				return err
			}
			return db.Chunks().VectorIndex().DeleteRecipe(t.Context(), narrowRecipe(384))
		}},
		{"listing", "WITH kept AS", func(db *DB) error {
			_, err := db.Chunks().VectorIndex().ListRecipes(t.Context())
			return err
		}},
	} {
		t.Run(step.name, func(t *testing.T) {
			db, faults := openBreakingDB(t)
			if err := db.Chunks().VectorIndex().FitVectors(t.Context(), 384, narrowRecipe(384), "Small model"); err != nil {
				t.Fatal(err)
			}
			embedAtWidth(t, db, getFirstVault(), 384)
			faults.breakOn(t, step.breaks)
			err := step.run(db)
			faults.stop()
			if !errors.Is(err, errBroken) {
				t.Errorf("answered %v", err)
			}
			if got := readRecipes(t, db); len(got) != 1 || got[0].Bytes == 0 {
				t.Errorf("a failed step changed the recipes: %+v", got)
			}
		})
	}
}

// The indexer can make a recipe current after the window listed it as not current. The deletion that
// follows is refused and deletes nothing.
func TestDeleteRecipeRefusesTheRecipeMadeCurrentAfterTheListing(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	ctx := t.Context()
	embedTwoRecipes(t, db)
	if listed := readRecipes(t, db); len(listed) != 2 || listed[1].Recipe != narrowRecipe(1024) || listed[1].IsCurrent {
		t.Fatalf("listed %+v, want the wide recipe not current", listed)
	}
	if err := db.Chunks().VectorIndex().FitVectors(ctx, 1024, narrowRecipe(1024), "Wide model"); err != nil {
		t.Fatal(err)
	}

	err := db.Chunks().VectorIndex().DeleteRecipe(ctx, narrowRecipe(1024))
	if !errors.Is(err, searchsource.ErrCurrentRecipe) {
		t.Errorf("answered %v, want %v", err, searchsource.ErrCurrentRecipe)
	}
	want := []searchsource.RecipeUsage{
		{Recipe: narrowRecipe(384), Name: "Small model", Width: 384, Bytes: 384 + hashBytes},
		{Recipe: narrowRecipe(1024), Name: "Wide model", Width: 1024, Bytes: 1024 + hashBytes, IsCurrent: true},
	}
	if got := readRecipes(t, db); !slices.Equal(got, want) {
		t.Errorf("listed %+v, want %+v", got, want)
	}
}
