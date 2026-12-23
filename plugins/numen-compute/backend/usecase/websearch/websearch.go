// Package websearch searches the web and reads its pages on the Compute server with the session of this device.
package websearch

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/web"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

// Deps are what the search needs.
type Deps struct {
	Sessions ports.AccessSessions
	Server   ports.WebServer
}

// Web searches the web and reads pages. Each call goes to the server address its session was opened for. A call the
// server refused the token of is sent once more after a new sign-in.
type Web struct {
	deps Deps
}

// New returns the search over the dependencies.
func New(deps Deps) *Web {
	return &Web{deps: deps}
}

// Search runs one fast search of the queries and returns its results. Queries that are empty are dropped; none, or more
// than web.MaxQueries, is an error and asks no server.
func (w *Web) Search(ctx context.Context, queries []string) ([]web.Result, error) {
	search, err := web.ParseSearch(queries)
	if err != nil {
		return nil, err
	}
	return callWithSession(ctx, w.deps.Sessions, func(access session.Access) ([]web.Result, error) {
		return w.deps.Server.SearchWeb(ctx, access.Addresses.Server, access.Token, search)
	})
}

// Fetch reads the page at address, with its text cut at web.MaxPageRunes. An address that is not http or https is an
// error and asks no server.
func (w *Web) Fetch(ctx context.Context, address string) (web.Page, error) {
	address, err := web.CheckPageAddress(address)
	if err != nil {
		return web.Page{}, err
	}
	page, err := callWithSession(ctx, w.deps.Sessions, func(access session.Access) (web.Page, error) {
		return w.deps.Server.FetchPage(ctx, access.Addresses.Server, access.Token, address)
	})
	if err != nil {
		return web.Page{}, err
	}
	page.Text = web.CutText(page.Text, web.MaxPageRunes)
	return page, nil
}

func callWithSession[T any](ctx context.Context, sessions ports.AccessSessions, call func(session.Access) (T, error)) (T, error) {
	var none T
	access, err := sessions.GetAccess(ctx)
	if err != nil {
		return none, err
	}
	answer, err := call(access)
	if !errors.Is(err, session.ErrUnauthenticated) {
		return answer, err
	}
	if err := sessions.Refresh(ctx, access.Token); err != nil {
		return none, err
	}
	if access, err = sessions.GetAccess(ctx); err != nil {
		return none, err
	}
	return call(access)
}
