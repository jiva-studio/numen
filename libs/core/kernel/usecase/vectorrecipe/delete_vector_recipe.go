package vectorrecipe

import (
	"context"
)

// RecipeDeleter deletes everything the index keeps under a recipe. The current recipe is refused with
// searchsource.ErrCurrentRecipe, checked in the deletion itself so the indexer cannot make the recipe
// current between the check and the deletion.
type RecipeDeleter interface {
	DeleteRecipe(ctx context.Context, recipe string) error
}

// DeleteVectorRecipe deletes the vectors of a recipe search does not answer by.
type DeleteVectorRecipe struct {
	deleter RecipeDeleter
}

// NewDeleteVectorRecipe returns the use case over the recipes of the index.
func NewDeleteVectorRecipe(deleter RecipeDeleter) *DeleteVectorRecipe {
	return &DeleteVectorRecipe{deleter: deleter}
}

// Execute deletes the vectors of the recipe. The current recipe is refused with
// searchsource.ErrCurrentRecipe: search answers by its vectors. A recipe the index does not hold
// deletes nothing.
func (u *DeleteVectorRecipe) Execute(ctx context.Context, recipe string) error {
	return u.deleter.DeleteRecipe(ctx, recipe)
}
