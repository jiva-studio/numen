package host_test

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// textSearchHost returns SearchText with fixed search results and records the requests.
type textSearchHost struct {
	numenv1connect.UnimplementedSearchServiceHandler
	code       v1.ErrorCode
	status     *connect.Error
	vault      string
	request    *v1.SearchTextRequest
	collection *v1.PluginSearchTarget
}

func (h *textSearchHost) SearchText(_ context.Context, req *connect.Request[v1.SearchTextRequest]) (*connect.Response[v1.SearchTextResponse], error) {
	h.vault, h.request = req.Header().Get("Numen-Vault"), req.Msg
	if h.status != nil {
		return nil, h.status
	}
	if h.collection != nil {
		return connect.NewResponse(&v1.SearchTextResponse{
			Results: []*v1.SearchResult{{Target: h.collection, Text: "a pack", Title: "Wolves"}},
		}), nil
	}
	return connect.NewResponse(&v1.SearchTextResponse{
		Error: h.code,
		Results: []*v1.SearchResult{{
			Path: "library/Birds.pdf", Text: "the heron stands in the reeds", PlaceLabel: "page 12",
			ByteRange: &v1.Range{Start: 400, End: 1100}, MatchLine: 0, Selector: `{"page":12}`,
		}, {
			Path: "notes/Heron.md", Text: "herons fish at dusk", ByteRange: &v1.Range{Start: 20, End: 60}, MatchLine: 4,
		}},
	}), nil
}

func dialTextSearch(t *testing.T, h *textSearchHost) *host.SearchClient {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewSearchServiceHandler(h))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return host.NewSearchClient(hostcall.Endpoint{BaseURL: server.URL, Token: "tok"})
}

func TestASearchClientReadsTheResultsTheHostFinds(t *testing.T) {
	h := &textSearchHost{}
	c := dialTextSearch(t, h)

	got, err := c.With("v2").SearchText(t.Context(), host.SearchResultQuery{
		Query: "heron", Limit: 5, Kinds: []domain.SourceKind{domain.KindFile}, PathPrefix: "library/",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []host.SearchResult{
		{Path: "library/Birds.pdf", Text: "the heron stands in the reeds", PlaceLabel: "page 12", Start: 400, Length: 700, Selector: `{"page":12}`},
		{Path: "notes/Heron.md", Text: "herons fish at dusk", Start: 20, Length: 40, MatchLine: 4},
	}
	if !slices.Equal(got, want) {
		t.Errorf("the passages are %+v, want %+v", got, want)
	}
	r := h.request
	if r.GetQuery() != "heron" || r.GetLimit() != 5 || !slices.Equal(r.GetKinds(), []string{"file"}) || r.GetPathPrefix() != "library/" || h.vault != "v2" {
		t.Errorf("the host received %v for vault %q", r, h.vault)
	}
}

func TestSearchClientPreservesCollectionScopeAndPassageIdentity(t *testing.T) {
	h := &textSearchHost{collection: &v1.PluginSearchTarget{PluginId: "owner", Collection: "chats",
		GroupId: "active", SourceId: "reply", At: "2026-12-24T09:00:00Z", Author: "agent"}}
	got, err := dialTextSearch(t, h).SearchText(t.Context(), host.SearchResultQuery{
		Query: "wolves", Kinds: []domain.SourceKind{"collection"},
		CollectionFilter: &host.CollectionFilter{Collection: "chats", OnlyGroupID: "active", BeforeRunID: "run"},
	})
	if err != nil || len(got) != 1 || got[0].Collection == nil || got[0].Collection.SourceID != "reply" ||
		got[0].Collection.Author != "agent" || got[0].Path != "" || got[0].Title != "Wolves" {
		t.Fatalf("collection: %+v, %v", got, err)
	}
	filter := h.request.GetCollectionFilter()
	if filter.GetCollection() != "chats" || filter.GetOnlyGroupId() != "active" || filter.GetBeforeRunId() != "run" {
		t.Fatalf("request: %+v", h.request)
	}
}

func TestSearchClientReturnsErrorsOfTextSearch(t *testing.T) {
	for name, tc := range map[string]struct {
		h    *textSearchHost
		want error
	}{
		"no vault":          {&textSearchHost{code: v1.ErrorCode_ERROR_CODE_NO_VAULT}, host.ErrNoVault},
		"no search index":   {&textSearchHost{code: v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE}, host.ErrNoSearchSource},
		"unpublished run":   {&textSearchHost{code: v1.ErrorCode_ERROR_CODE_NOT_FOUND}, host.ErrRunUnpublished},
		"collection off":    {&textSearchHost{code: v1.ErrorCode_ERROR_CODE_DISABLED}, host.ErrCollectionDisabled},
		"permission denied": {&textSearchHost{status: connect.NewError(connect.CodePermissionDenied, errors.New("no"))}, host.ErrPermissionDenied},
		"invalid scope":     {&textSearchHost{status: connect.NewError(connect.CodeInvalidArgument, errors.New("unknown kind"))}, host.ErrInvalidQuery},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := dialTextSearch(t, tc.h).SearchText(t.Context(), host.SearchResultQuery{Query: "heron"}); !errors.Is(err, tc.want) {
				t.Errorf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestASearchClientSendsTheLimitUnchangedOrAsTheNearestInt32(t *testing.T) {
	h := &textSearchHost{}
	c := dialTextSearch(t, h)
	for limit, want := range map[int]int32{1 << 40: math.MaxInt32, -(1 << 40): math.MinInt32, 500: 500, 7: 7, 0: 0} {
		if _, err := c.SearchText(t.Context(), host.SearchResultQuery{Query: "heron", Limit: limit}); err != nil {
			t.Fatal(err)
		}
		if got := h.request.GetLimit(); got != want {
			t.Errorf("a limit of %d was sent as %d, want %d", limit, got, want)
		}
	}
}

func TestASearchClientSendsAnUnknownKindAndReturnsTheHostError(t *testing.T) {
	const rejection = `invalid source kind "recording": use "note" or "file"`
	h := &textSearchHost{status: connect.NewError(connect.CodeInvalidArgument, errors.New(rejection))}

	_, err := dialTextSearch(t, h).SearchText(t.Context(), host.SearchResultQuery{
		Query: "heron", Kinds: []domain.SourceKind{"recording", domain.KindNote},
	})

	if got := h.request.GetKinds(); !slices.Equal(got, []string{"recording", "note"}) {
		t.Errorf("the host received the kinds %v, want [recording note]", got)
	}
	if err == nil || !strings.Contains(err.Error(), rejection) {
		t.Errorf("the search returned %v, want the host's rejection %q", err, rejection)
	}
}
