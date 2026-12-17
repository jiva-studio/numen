package vectorrecipe

import (
	"net/http"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// NewRoute returns the path VectorRecipeService is served at and the handler that serves it.
func NewRoute(handler numenv1connect.VectorRecipeServiceHandler, counted connect.HandlerOption) (string, http.Handler) {
	return numenv1connect.NewVectorRecipeServiceHandler(handler, counted)
}
