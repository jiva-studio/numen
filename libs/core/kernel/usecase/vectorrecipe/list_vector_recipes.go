package vectorrecipe

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
)

// RecipeLister lists the recipes the index keeps vectors of, with the bytes they take and which one is
// current.
type RecipeLister interface {
	ListRecipes(ctx context.Context) ([]searchsource.RecipeUsage, error)
}

// ListVectorRecipes lists the recipes the index keeps vectors of.
type ListVectorRecipes struct {
	recipes RecipeLister
}

// NewListVectorRecipes returns the use case over the recipes of the index.
func NewListVectorRecipes(recipes RecipeLister) *ListVectorRecipes {
	return &ListVectorRecipes{recipes: recipes}
}

// Execute returns every recipe the index keeps vectors of.
func (u *ListVectorRecipes) Execute(ctx context.Context) ([]searchsource.RecipeUsage, error) {
	return u.recipes.ListRecipes(ctx)
}
