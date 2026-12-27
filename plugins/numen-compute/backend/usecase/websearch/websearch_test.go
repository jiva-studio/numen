package websearch_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/web"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/websearch"
)

const openedServer = "https://compute.example.org"

var errSignedOut = errors.New("the device was signed out")

// sessions answers each GetAccess with the next token, the last one from then on and errSignedOut for an empty one.
type sessions struct {
	tokens     []string
	refreshErr error
	refreshed  []string
}

func (s *sessions) GetAccess(ctx context.Context) (session.Access, error) {
	if err := ctx.Err(); err != nil {
		return session.Access{}, err
	}
	token := s.tokens[0]
	if len(s.tokens) > 1 {
		s.tokens = s.tokens[1:]
	}
	if token == "" {
		return session.Access{}, errSignedOut
	}
	return session.Access{Token: token, Addresses: session.Addresses{Server: openedServer, SignInServer: ""}}, nil
}

func (s *sessions) Refresh(ctx context.Context, failed string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.refreshed = append(s.refreshed, failed)
	return s.refreshErr
}

// server records each request as "address token what" and answers it with the next error, and with its results or
// page once there is none left.
type server struct {
	answers  []error
	results  []web.Result
	page     web.Page
	requests []string
}

func (s *server) record(ctx context.Context, request ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.requests = append(s.requests, strings.Join(request, " "))
	if len(s.answers) == 0 {
		return nil
	}
	err := s.answers[0]
	s.answers = s.answers[1:]
	return err
}

func (s *server) SearchWeb(ctx context.Context, address, token string, search web.Search) ([]web.Result, error) {
	if err := s.record(ctx, address, token, strings.Join(search.Queries, "+")); err != nil {
		return nil, err
	}
	return s.results, nil
}

func (s *server) FetchPage(ctx context.Context, address, token, pageURL string) (web.Page, error) {
	if err := s.record(ctx, address, token, pageURL); err != nil {
		return web.Page{}, err
	}
	return s.page, nil
}

func TestASearchReturnsTheResultsOfTheServerTheSessionWasOpenedFor(t *testing.T) {
	remote := &server{results: []web.Result{{Title: "Green tea", URL: "https://example.org/tea"}}}
	search := websearch.New(websearch.Deps{Sessions: &sessions{tokens: []string{"session-1"}}, Server: remote})

	results, err := search.Search(t.Context(), []string{" green tea ", "", "coffee beans"})

	if err != nil || !slices.Equal(results, remote.results) {
		t.Errorf("Search = %+v, %v, want %+v", results, err, remote.results)
	}
	if want := []string{openedServer + " session-1 green tea+coffee beans"}; !slices.Equal(remote.requests, want) {
		t.Errorf("the server got %q, want %q", remote.requests, want)
	}
}

func TestAFetchShortensTheTextOfThePage(t *testing.T) {
	remote := &server{page: web.Page{URL: "https://example.org/tea", Title: "Green tea", Text: strings.Repeat("ä", web.MaxPageRunes+1)}}
	search := websearch.New(websearch.Deps{Sessions: &sessions{tokens: []string{"session-1"}}, Server: remote})

	page, err := search.Fetch(t.Context(), "https://example.org/tea")

	want := web.Page{URL: "https://example.org/tea", Title: "Green tea", Text: strings.Repeat("ä", web.MaxPageRunes) + "\n" + web.TruncatedMark}
	if err != nil || page != want {
		t.Errorf("Fetch = %q at %q with %d bytes, %v, want the page with its text cut", page.Title, page.URL, len(page.Text), err)
	}
}

func TestAnInvalidRequestAsksNoServer(t *testing.T) {
	device, remote := &sessions{tokens: []string{""}}, &server{}
	search := websearch.New(websearch.Deps{Sessions: device, Server: remote})

	if _, err := search.Search(t.Context(), []string{"a", "b", "c", "d", "e", "f"}); !errors.Is(err, web.ErrTooManyQueries) {
		t.Errorf("a search of six queries = %v, want %v", err, web.ErrTooManyQueries)
	}
	if _, err := search.Search(t.Context(), []string{" "}); !errors.Is(err, web.ErrNoQuery) {
		t.Errorf("a search of no query = %v, want %v", err, web.ErrNoQuery)
	}
	if _, err := search.Fetch(t.Context(), "file:///etc/passwd"); !errors.Is(err, web.ErrInvalidPageAddress) {
		t.Errorf("a fetch of a file = %v, want %v", err, web.ErrInvalidPageAddress)
	}

	if len(remote.requests) != 0 {
		t.Errorf("the server got %q, want nothing", remote.requests)
	}
}

func TestACallIsSentAgainOnceAfterANewSignIn(t *testing.T) {
	device := &sessions{tokens: []string{"session-1", "session-2"}}
	remote := &server{answers: []error{session.ErrUnauthenticated}, results: []web.Result{{Title: "Green tea"}}}
	search := websearch.New(websearch.Deps{Sessions: device, Server: remote})

	results, err := search.Search(t.Context(), []string{"green tea"})

	want := []string{openedServer + " session-1 green tea", openedServer + " session-2 green tea"}
	if err != nil || len(results) != 1 || !slices.Equal(remote.requests, want) || !slices.Equal(device.refreshed, []string{"session-1"}) {
		t.Errorf("Search = %+v, %v after %q and a refresh of %q, want the results after %q", results, err, remote.requests, device.refreshed, want)
	}
}

func TestACallReturnsTheFailureOfTheServerOrTheSignIn(t *testing.T) {
	for _, tc := range []struct {
		name     string
		device   *sessions
		answers  []error
		want     error
		requests int
	}{
		{"no session", &sessions{tokens: []string{""}}, nil, errSignedOut, 0},
		{"the server is unreachable", &sessions{tokens: []string{"session-1"}}, []error{session.ErrUnreachable}, session.ErrUnreachable, 1},
		{"the sign-in fails", &sessions{tokens: []string{"session-1"}, refreshErr: errSignedOut}, []error{session.ErrUnauthenticated}, errSignedOut, 1},
		{"no session after the sign-in", &sessions{tokens: []string{"session-1", ""}}, []error{session.ErrUnauthenticated}, errSignedOut, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			remote := &server{answers: tc.answers, page: web.Page{Title: "Green tea"}}
			search := websearch.New(websearch.Deps{Sessions: tc.device, Server: remote})

			page, err := search.Fetch(t.Context(), "https://example.org/tea")

			if !errors.Is(err, tc.want) || page != (web.Page{}) || len(remote.requests) != tc.requests {
				t.Errorf("Fetch = %+v, %v after %d requests, want %v after %d", page, err, len(remote.requests), tc.want, tc.requests)
			}
		})
	}
}
