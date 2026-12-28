package account_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
)

// dialHost returns the client of a host that answers the procedure alone, with the response, and stores the request in received.
func dialHost[Req, Res any](t *testing.T, procedure string, response *Res, received **Req) *account.Client {
	t.Helper()
	return dialHandler(t, procedure, connect.NewUnaryHandler(procedure, func(_ context.Context, request *connect.Request[Req]) (*connect.Response[Res], error) {
		*received = request.Msg
		return connect.NewResponse(response), nil
	}))
}

func dialHandler(t *testing.T, procedure string, handler http.Handler) *account.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(procedure, handler)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return account.NewClient(hostcall.Endpoint{BaseURL: server.URL, Token: "token-of-the-plugin"})
}
