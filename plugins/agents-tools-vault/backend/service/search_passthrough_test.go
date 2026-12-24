package service_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest/searchtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/service"
)

// errInvalidArgument is how the client of the host reports a call the host rejected as invalid.
var errInvalidArgument = errors.New("invalid_argument")

// searchCalls is the queries the host's search received.
type searchCalls struct {
	mu      sync.Mutex
	queries []host.SearchResultQuery
}

func (s *searchCalls) getQueries() []host.SearchResultQuery {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.queries)
}

// resultStatements is the search the fake passes the queries on to.
type resultStatements interface {
	SearchText(ctx context.Context, query host.SearchResultQuery) ([]host.SearchResult, error)
}

// recordingSearch is the fake search that records every query and rejects a kind it does not know as
// the host does.
type recordingSearch struct {
	search resultStatements
	calls  *searchCalls
}

func (r recordingSearch) SearchText(ctx context.Context, query host.SearchResultQuery) ([]host.SearchResult, error) {
	r.calls.mu.Lock()
	r.calls.queries = append(r.calls.queries, query)
	r.calls.mu.Unlock()
	for _, kind := range query.Kinds {
		if kind != domain.KindNote && kind != domain.KindFile && kind != "collection" {
			return nil, fmt.Errorf("%w: %q is not a searchable source kind: use \"note\" or \"file\"", errInvalidArgument, kind)
		}
	}
	return r.search.SearchText(ctx, query)
}

func TestLibrarySearchPassesChatContextBeforeRanking(t *testing.T) {
	calls, registry := newRecordedSearch(t, hosttest.New(testVault), nil)
	result, err := registry.InvokeTool(t.Context(), tools.Call{
		Name: "library_search", VaultID: testVault,
		Arguments: []byte(`{"query":"wolves","kinds":["chat"],"limit":1,"includeCurrentChat":true}`),
		Context:   map[string]string{"app/chatId": "active", "app/run": "run"},
	})
	if err != nil || result.GetResult() == nil || result.GetResult().GetIsError() {
		t.Fatalf("chat search: %+v, %v", result, err)
	}
	queries := calls.getQueries()
	if len(queries) != 1 || queries[0].CollectionFilter == nil || queries[0].CollectionFilter.OnlySourceID != "active" ||
		queries[0].CollectionFilter.BeforeGroupID != "run" || queries[0].Limit != 1 {
		t.Fatalf("queries: %+v", queries)
	}
}

func TestLibrarySearchExcludesTheCurrentChatBeforeTheLimit(t *testing.T) {
	const old = "00000000-0000-4000-8000-000000000001"
	const reply = "00000000-0000-4000-8000-000000000002"
	target := host.CollectionTarget{PluginID: "md.numen.agents.chat.history", Collection: "chats",
		SourceID: old, Selector: reply, At: "2026-12-24T10:00:00Z", Author: "agent", Revision: 2}
	current := target
	current.SourceID = "active"
	_, registry := newRecordedSearch(t, hosttest.New(testVault), []host.SearchResult{
		{Collection: &current, Text: "wolves"}, {Collection: &target, Text: "wolves in the forest", Title: "Atlas"},
	})
	result, err := registry.InvokeTool(t.Context(), tools.Call{
		Name: "library_search", VaultID: testVault, Arguments: []byte(`{"query":"wolves","limit":1}`),
		Context: map[string]string{"app/chatId": "active", "app/run": "run"},
	})
	if err != nil || result.GetResult() == nil || result.GetResult().GetIsError() {
		t.Fatalf("chat search: %+v, %v", result, err)
	}
	body := string(result.GetResult().GetStructured())
	if !strings.Contains(body, "numen://chat/"+old+"/"+reply) || strings.Contains(body, `"path"`) {
		t.Fatalf("response: %s", body)
	}
}

func newRecordedSearch(t *testing.T, vault *hosttest.Vault, results []host.SearchResult) (*searchCalls, *tools.Registry) {
	t.Helper()
	search := searchtest.NewSearch(testVault)
	search.SetIndexedResults(results)
	texts := hosttest.NewTexts(testVault, readerID)
	calls := &searchCalls{}
	registry, err := service.New(vaultsOf(vault)).
		WithLibrary(func(id domain.VaultID) service.Library {
			on := texts.With(id)
			return service.Library{Versions: on, Texts: on, Search: recordingSearch{search: search.With(id), calls: calls}}
		}, host.SearchFunctions{}).
		BuildRegistry()
	if err != nil {
		t.Fatal(err)
	}
	return calls, registry
}

func TestLibrarySearchPassesUnknownKindToHostAndReturnsItsError(t *testing.T) {
	calls, registry := newRecordedSearch(t, hosttest.New(testVault), []host.SearchResult{
		{Path: "library/Tea.pdf", Text: "green tea leaves", Start: 0, Length: 16},
	})

	failure := callFailure(t, registry, testVault, "library_search", `{"query":"tea","kinds":["book"]}`, nil)
	want := `"book" is not a searchable source kind: use "note" or "file"`
	if !strings.Contains(failure, want) {
		t.Errorf("library_search of the kind book gave %q, want the host's error %q", failure, want)
	}
	queries := calls.getQueries()
	if len(queries) != 1 || !slices.Equal(queries[0].Kinds, []domain.SourceKind{"book"}) {
		t.Errorf("the host received %+v, want one query with the kind book", queries)
	}
}

func TestLibrarySearchPassesTheLimitToTheHostUnchanged(t *testing.T) {
	calls, registry := newRecordedSearch(t, hosttest.New(testVault), []host.SearchResult{
		{Path: "library/Tea.pdf", Text: "green tea leaves", Start: 0, Length: 16},
	})

	for _, arguments := range []string{`{"query":"tea","limit":500}`, `{"query":"tea"}`, `{"query":"tea","limit":0}`} {
		if failure := callFailure(t, registry, testVault, "library_search", arguments, nil); failure != "" {
			t.Fatalf("library_search %s rejected: %s", arguments, failure)
		}
	}
	queries := calls.getQueries()
	if len(queries) != 3 {
		t.Fatalf("the host received %d queries, want 3", len(queries))
	}
	for i, want := range []int{500, 0, 0} {
		if queries[i].Limit != want {
			t.Errorf("query %d was sent to the host with the limit %d, want %d", i, queries[i].Limit, want)
		}
	}
}
