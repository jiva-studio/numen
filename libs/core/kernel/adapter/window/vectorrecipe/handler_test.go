package vectorrecipe_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	windowvectorrecipe "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/vectorrecipe"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/vectorrecipe"
)

// index keeps the vectors of the recipes it lists.
type index struct {
	kept []searchsource.RecipeUsage
	err  error
}

func (x *index) ListRecipes(context.Context) ([]searchsource.RecipeUsage, error) {
	return x.kept, x.err
}

func (x *index) DeleteRecipe(_ context.Context, recipe string) error {
	if x.err != nil {
		return x.err
	}
	for _, one := range x.kept {
		if one.Recipe == recipe && one.IsCurrent {
			return searchsource.ErrCurrentRecipe
		}
	}
	x.kept = slices.DeleteFunc(x.kept, func(one searchsource.RecipeUsage) bool { return one.Recipe == recipe })
	return nil
}

func newIndex() *index {
	return &index{kept: []searchsource.RecipeUsage{
		{Recipe: "small|int8@0.4", Name: "Small model", Width: 384, Bytes: 41_600_000, IsCurrent: true},
		{Recipe: "wide|int8@0.4", Name: "Wide model", Width: 1024, Bytes: 105_600_000},
	}}
}

func newClient(t *testing.T, kept *index) numenv1connect.VectorRecipeServiceClient {
	t.Helper()
	handler := windowvectorrecipe.NewHandler(vectorrecipe.NewListVectorRecipes(kept), vectorrecipe.NewDeleteVectorRecipe(kept))
	mux := http.NewServeMux()
	mux.Handle(windowvectorrecipe.NewRoute(handler, connect.WithInterceptors()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewVectorRecipeServiceClient(server.Client(), server.URL)
}

func readRecipes(t *testing.T, client numenv1connect.VectorRecipeServiceClient) []string {
	t.Helper()
	answer, err := client.ListVectorRecipes(t.Context(), connect.NewRequest(&v1.ListVectorRecipesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, one := range answer.Msg.GetRecipes() {
		names = append(names, one.GetName())
	}
	return names
}

func TestTheRecipesAreListedWithTheirWidthSizeAndWhichIsCurrent(t *testing.T) {
	client := newClient(t, newIndex())

	answer, err := client.ListVectorRecipes(t.Context(), connect.NewRequest(&v1.ListVectorRecipesRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := answer.Msg.GetRecipes()
	if len(got) != 2 {
		t.Fatalf("listed %d recipes, want 2", len(got))
	}
	small := got[0]
	if small.GetRecipe() != "small|int8@0.4" || small.GetName() != "Small model" || small.GetWidth() != 384 ||
		small.GetSize() != 41_600_000 || !small.GetIsCurrent() {
		t.Errorf("listed %v", small)
	}
	if got[1].GetIsCurrent() {
		t.Errorf("the wide recipe is listed as current: %v", got[1])
	}
}

func TestDeleteVectorRecipeRemovesItFromTheList(t *testing.T) {
	client := newClient(t, newIndex())

	answer, err := client.DeleteVectorRecipe(t.Context(), connect.NewRequest(&v1.DeleteVectorRecipeRequest{Recipe: "wide|int8@0.4"}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Errorf("answered %v", answer.Msg.GetError())
	}
	if got := readRecipes(t, client); !slices.Equal(got, []string{"Small model"}) {
		t.Errorf("listed %v after the deletion", got)
	}
}

func TestDeletingTheCurrentRecipeAnswersRecipeInUse(t *testing.T) {
	client := newClient(t, newIndex())

	answer, err := client.DeleteVectorRecipe(t.Context(), connect.NewRequest(&v1.DeleteVectorRecipeRequest{Recipe: "small|int8@0.4"}))
	if err != nil {
		t.Fatal(err)
	}
	if answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_RECIPE_IN_USE {
		t.Errorf("answered %v, want RECIPE_IN_USE", answer.Msg.GetError())
	}
	if got := readRecipes(t, client); len(got) != 2 {
		t.Errorf("listed %v after the refusal", got)
	}
}

func TestAnIndexThatFailsAnswersInternal(t *testing.T) {
	failing := newIndex()
	failing.err = errors.New("disk full")
	client := newClient(t, failing)

	if _, err := client.ListVectorRecipes(t.Context(), connect.NewRequest(&v1.ListVectorRecipesRequest{})); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("listing answered %v", err)
	}
	if _, err := client.DeleteVectorRecipe(t.Context(), connect.NewRequest(&v1.DeleteVectorRecipeRequest{Recipe: "wide|int8@0.4"})); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("deleting answered %v", err)
	}
}
