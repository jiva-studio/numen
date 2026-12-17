// Package vectorrecipe serves a window's VectorRecipeService: the recipes the index keeps vectors of, and
// the deletion of the vectors of one.
package vectorrecipe

import (
	"context"
	"errors"
	"math"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vectorrecipe"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// Handler serves VectorRecipeService over the recipe use cases.
type Handler struct {
	list   *vectorrecipe.ListVectorRecipes
	delete *vectorrecipe.DeleteVectorRecipe
}

// NewHandler returns the handler over the recipe use cases of this installation.
func NewHandler(list *vectorrecipe.ListVectorRecipes, deletion *vectorrecipe.DeleteVectorRecipe) *Handler {
	return &Handler{list: list, delete: deletion}
}

// ListVectorRecipes answers every recipe the index keeps vectors of.
func (h *Handler) ListVectorRecipes(
	ctx context.Context,
	_ *connect.Request[v1.ListVectorRecipesRequest],
) (*connect.Response[v1.ListVectorRecipesResponse], error) {
	recipes, err := h.list.Execute(ctx)
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	listed := make([]*v1.VectorRecipe, 0, len(recipes))
	for _, one := range recipes {
		listed = append(listed, &v1.VectorRecipe{
			Recipe:    one.Recipe,
			Name:      one.Name,
			Width:     clampToInt32(one.Width),
			Size:      one.Bytes,
			IsCurrent: one.IsCurrent,
		})
	}
	return connect.NewResponse(&v1.ListVectorRecipesResponse{Recipes: listed}), nil
}

// DeleteVectorRecipe deletes the vectors of the recipe the request names. The current recipe is refused
// with ERROR_CODE_RECIPE_IN_USE.
func (h *Handler) DeleteVectorRecipe(
	ctx context.Context,
	r *connect.Request[v1.DeleteVectorRecipeRequest],
) (*connect.Response[v1.DeleteVectorRecipeResponse], error) {
	err := h.delete.Execute(ctx, r.Msg.GetRecipe())
	if errors.Is(err, searchsource.ErrCurrentRecipe) {
		return connect.NewResponse(&v1.DeleteVectorRecipeResponse{Error: v1.ErrorCode_ERROR_CODE_RECIPE_IN_USE}), nil
	}
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(&v1.DeleteVectorRecipeResponse{}), nil
}

func clampToInt32(value int) int32 {
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < 0 {
		return 0
	}
	return int32(value)
}
