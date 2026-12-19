package history

import (
	"net/http"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// NewRoute returns the path HistoryService is served at and the handler that serves it.
func NewRoute(handler numenv1connect.HistoryServiceHandler, counted connect.HandlerOption) (string, http.Handler) {
	return numenv1connect.NewHistoryServiceHandler(handler, counted)
}
