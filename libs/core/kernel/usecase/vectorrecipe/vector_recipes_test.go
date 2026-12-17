package vectorrecipe_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vectorrecipe"
)

// recipes is an index that keeps the vectors of the recipes it lists.
type recipes struct {
	kept    []searchsource.RecipeUsage
	listErr error
	deleted []string
}

func (r *recipes) ListRecipes(context.Context) ([]searchsource.RecipeUsage, error) {
	return r.kept, r.listErr
}

func (r *recipes) DeleteRecipe(_ context.Context, recipe string) error {
	r.deleted = append(r.deleted, recipe)
	r.kept = slices.DeleteFunc(r.kept, func(one searchsource.RecipeUsage) bool { return one.Recipe == recipe })
	return nil
}

func newRecipes() *recipes {
	return &recipes{kept: []searchsource.RecipeUsage{
		{Recipe: "small|int8", Name: "Small model", Width: 384, Bytes: 4_160_000, IsCurrent: true},
		{Recipe: "wide|int8", Name: "Wide model", Width: 1024, Bytes: 10_560_000},
	}}
}

func TestListingReturnsEveryRecipeTheIndexKeeps(t *testing.T) {
	index := newRecipes()
	want := slices.Clone(index.kept)

	got, err := vectorrecipe.NewListVectorRecipes(index).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("listed %+v, want %+v", got, want)
	}
}

func TestDeletingARecipeSearchDoesNotAnswerByDeletesItsVectors(t *testing.T) {
	index := newRecipes()

	if err := vectorrecipe.NewDeleteVectorRecipe(index, index).Execute(t.Context(), "wide|int8"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(index.deleted, []string{"wide|int8"}) {
		t.Errorf("deleted %v, want the wide recipe", index.deleted)
	}
}

func TestDeletingTheCurrentRecipeIsRefused(t *testing.T) {
	index := newRecipes()

	err := vectorrecipe.NewDeleteVectorRecipe(index, index).Execute(t.Context(), "small|int8")
	if !errors.Is(err, searchsource.ErrCurrentRecipe) {
		t.Errorf("answered %v, want %v", err, searchsource.ErrCurrentRecipe)
	}
	if len(index.deleted) != 0 {
		t.Errorf("deleted %v", index.deleted)
	}
}

func TestADeletionTheIndexCannotListForDeletesNothing(t *testing.T) {
	index := newRecipes()
	index.listErr = errors.New("disk full")

	err := vectorrecipe.NewDeleteVectorRecipe(index, index).Execute(t.Context(), "wide|int8")
	if !errors.Is(err, index.listErr) {
		t.Errorf("answered %v, want %v", err, index.listErr)
	}
	if len(index.deleted) != 0 {
		t.Errorf("deleted %v", index.deleted)
	}
}
