package vectorrecipe

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
)

// RecipeDeleter deletes everything the index keeps under a recipe.
type RecipeDeleter interface {
	DeleteRecipe(ctx context.Context, recipe string) error
}

// DeleteVectorRecipe deletes the vectors of a recipe search does not answer by.
type DeleteVectorRecipe struct {
	recipes RecipeLister
	deleter RecipeDeleter
}

// NewDeleteVectorRecipe returns the use case over the recipes of the index.
func NewDeleteVectorRecipe(recipes RecipeLister, deleter RecipeDeleter) *DeleteVectorRecipe {
	return &DeleteVectorRecipe{recipes: recipes, deleter: deleter}
}

// Execute deletes the vectors of the recipe. The current recipe is refused with
// searchsource.ErrCurrentRecipe: search answers by its vectors. A recipe the index does not hold
// deletes nothing.
func (u *DeleteVectorRecipe) Execute(ctx context.Context, recipe string) error {
	recipes, err := u.recipes.ListRecipes(ctx)
	if err != nil {
		return err
	}
	for _, one := range recipes {
		if one.Recipe == recipe && one.IsCurrent {
			return fmt.Errorf("delete the vectors of %q: %w", one.Name, searchsource.ErrCurrentRecipe)
		}
	}
	return u.deleter.DeleteRecipe(ctx, recipe)
}
