package hostendpoint

import (
	"context"
	"maps"
	"slices"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexgeneration"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
	searchqueryusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type noTasks struct{}

func (noTasks) Set(work.Task) {}
func (noTasks) Remove(string) {}

type oneRerankRow struct{}

func (oneRerankRow) ListRows(string, string) ([]modelcall.Row, error) {
	return []modelcall.Row{{ConnectionID: "local"}}, nil
}

// queriedVaults is the vaults the queries of a test ran over.
type queriedVaults struct {
	vaults chan domain.VaultID
}

func newPassagesWarning() searchquery.Warning {
	return searchquery.Warning{Message: "searchQuery.tooManyPassages", Params: map[string]string{"count": "100"}}
}

func (q queriedVaults) run(_ context.Context, v domain.Vault, _ searchquery.Request) (searchquery.SearchResults, error) {
	q.vaults <- v.ID
	score := 0.75
	return searchquery.SearchResults{
		Results: []searchquery.SearchResult{
			{
				Document: searchquery.Document{Path: "books/Tides.pdf", Title: "Tides", Kind: "pdf"},
				Chunks:   []searchquery.ChunkRange{{ID: "c1", Start: 10, Length: 20}}, Start: 10, Length: 20,
				Text: "the tide turns", PlaceLabel: "p. 3", MatchLine: 4, Selector: `{"page":3}`, Score: &score,
			},
			{Document: searchquery.Document{Path: "notes/Sea.md", Title: "Sea", Kind: "note"}, Text: "# Sea"},
		},
		ScoreKind: searchquery.ScoreRerank, Floor: 0.3, Warnings: []searchquery.Warning{newPassagesWarning()},
		Reranks: []searchquery.RerankReport{{ConnectionName: "Local", SentCount: 2, ReusedCount: 1}},
	}, nil
}

func newRunCallers(t *testing.T) (*callers, queriedVaults) {
	t.Helper()
	q := queriedVaults{vaults: make(chan domain.VaultID, 8)}
	return newCallersRunning(q.run), q
}

func newCallersRunning(run searchqueryusecase.RunQuery) *callers {
	clock := testsupport.NewClock()
	runs := searchqueryusecase.NewSearchRuns(searchqueryusecase.Deps{
		Cancels: searchcancel.NewSearches(clock), Tasks: noTasks{}, Clock: clock, Entropy: testsupport.NewEntropy(),
		Policy: searchrun.DefaultPolicy(), Generations: indexgeneration.New("epoch"), Run: run, Names: func(id string) string { return id },
		GetCatalog: searchquery.GetBuiltinCatalog, MaxResults: 100, Rows: oneRerankRow{},
	})
	fakeCallers := newCallers()
	fakeCallers.vault = vaultOf(newMemoryVault(nil))
	fakeCallers.search = &SearchAccess{Runs: &runs}
	return fakeCallers
}

func TestTheSearchCallsNeedIndexRead(t *testing.T) {
	fakeCallers, _ := newRunCallers(t)
	fakeCallers.confined = true
	client := newSearchRunClient(t, fakeCallers, "token-a")
	ctx := t.Context()
	_, startErr := client.StartSearch(ctx, connect.NewRequest(&v1.StartSearchRequest{Query: `words("tide")`}))
	_, getErr := client.GetSearch(ctx, connect.NewRequest(&v1.GetSearchRequest{Id: "x"}))
	_, removeErr := client.DeleteSearch(ctx, connect.NewRequest(&v1.DeleteSearchRequest{Id: "x"}))
	_, listErr := client.ListSearchFunctions(ctx, connect.NewRequest(&v1.ListSearchFunctionsRequest{}))
	_, checkErr := client.CheckSearchQuery(ctx, connect.NewRequest(&v1.CheckSearchQueryRequest{Query: `words("tide")`}))
	_, rerankErr := client.GetRerankingRevision(ctx, connect.NewRequest(&v1.GetRerankingRevisionRequest{}))
	for name, err := range map[string]error{"start": startErr, "get": getErr, "remove": removeErr, "list": listErr, "check": checkErr, "reranking": rerankErr} {
		if readCode(t, err) != connect.CodePermissionDenied {
			t.Errorf("%s: %v, want PermissionDenied", name, err)
		}
	}
	if !slices.Contains(fakeCallers.checked, "md.numen.a "+manifest.PermissionIndexRead) {
		t.Errorf("checked %v, want index:read", fakeCallers.checked)
	}
}

func TestASearchRoundTripsItsStateAndAnotherPluginCannotReadIt(t *testing.T) {
	fakeCallers, q := newRunCallers(t)
	client := newSearchRunClient(t, fakeCallers, "token-a")
	ctx := t.Context()
	started, err := client.StartSearch(ctx, connect.NewRequest(&v1.StartSearchRequest{Query: `words("tide").rerank()`, Priority: v1.Priority_PRIORITY_INTERACTIVE}))
	if err != nil || started.Msg.GetError() != 0 || started.Msg.GetId() == "" {
		t.Fatalf("start %v (%v)", started.Msg, err)
	}
	if v := <-q.vaults; v != "v1" {
		t.Errorf("the query ran over %s, want v1", v)
	}

	got, err := client.GetSearch(ctx, connect.NewRequest(&v1.GetSearchRequest{Id: started.Msg.GetId(), WaitMs: 30000}))

	state := got.Msg.GetSearch()
	if err != nil || state.GetIsRunning() || state.GetTotalResults() != 2 || state.GetScoreKind() != "rerank" || state.GetFloor() != 0.3 ||
		state.GetIndexGeneration() != "epoch.0" || state.GetProgress().GetStep() != "done" || len(state.GetReranks()) != 1 ||
		state.GetReranks()[0].GetReusedCount() != 1 || len(state.GetWarnings()) != 1 ||
		state.GetWarnings()[0].GetMessage() != newPassagesWarning().Message || !maps.Equal(state.GetWarnings()[0].GetParams(), newPassagesWarning().Params) {
		t.Fatalf("state %v (%v)", state, err)
	}
	passage, whole := state.GetResults()[0], state.GetResults()[1]
	if passage.GetByteRange().GetEnd() != 30 || passage.GetKind() != "pdf" || passage.GetTitle() != "Tides" || passage.GetScore() != 0.75 ||
		passage.GetSelector() != `{"page":3}` || passage.GetIsWholeFile() {
		t.Errorf("passage %v", passage)
	}
	if !whole.GetIsWholeFile() || whole.GetByteRange() != nil || whole.Score != nil || whole.GetText() != "# Sea" {
		t.Errorf("whole file %v", whole)
	}
	other := newSearchRunClient(t, fakeCallers, "token-c")
	read, err := other.GetSearch(ctx, connect.NewRequest(&v1.GetSearchRequest{Id: started.Msg.GetId()}))
	if err != nil || read.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Errorf("read by another plugin %v (%v), want SEARCH_NOT_FOUND", read.Msg, err)
	}
	removed, err := client.DeleteSearch(ctx, connect.NewRequest(&v1.DeleteSearchRequest{Id: started.Msg.GetId()}))
	if err != nil || removed.Msg.GetError() != 0 {
		t.Errorf("remove %v (%v)", removed.Msg, err)
	}
}

func TestAPluginReadsTheRevisionOfTheRerankingSetting(t *testing.T) {
	fakeCallers, _ := newRunCallers(t)
	client := newSearchRunClient(t, fakeCallers, "token-a")

	got, err := client.GetRerankingRevision(t.Context(), connect.NewRequest(&v1.GetRerankingRevisionRequest{}))

	if err != nil || got.Msg.GetError() != 0 || got.Msg.GetRevision() == "" {
		t.Errorf("reranking %v (%v), want a revision", got, err)
	}
}

func TestSearchPagesRejectAnInvalidTokenAndContinueFromTheReturnedToken(t *testing.T) {
	fakeCallers, _ := newRunCallers(t)
	client := newSearchRunClient(t, fakeCallers, "token-a")
	ctx := t.Context()
	started, err := client.StartSearch(ctx, connect.NewRequest(&v1.StartSearchRequest{Query: `words("tide")`}))
	if err != nil || started.Msg.GetId() == "" {
		t.Fatalf("start = %v, error = %v", started, err)
	}
	id := started.Msg.GetId()
	first, err := client.GetSearch(ctx, connect.NewRequest(&v1.GetSearchRequest{Id: id, WaitMs: 30000, PageSize: 1}))
	if err != nil {
		t.Fatal(err)
	}
	page := first.Msg.GetSearch()
	if page.GetNextPageToken() == "" || len(page.GetResults()) != 1 || page.GetResults()[0].GetPath() != "books/Tides.pdf" {
		t.Fatalf("first page = %v", page)
	}
	bad, err := client.GetSearch(ctx, connect.NewRequest(&v1.GetSearchRequest{Id: id, PageToken: "invalid"}))
	if err != nil || bad.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID || bad.Msg.GetSearch() != nil {
		t.Errorf("invalid token: response = %v, error = %v", bad, err)
	}
	next, err := client.GetSearch(ctx, connect.NewRequest(&v1.GetSearchRequest{Id: id, PageSize: 1, PageToken: page.GetNextPageToken()}))
	if err != nil {
		t.Fatal(err)
	}
	last := next.Msg.GetSearch()
	if last.GetNextPageToken() != "" || len(last.GetResults()) != 1 || last.GetResults()[0].GetPath() != "notes/Sea.md" {
		t.Errorf("last page = %v", last)
	}
}

func TestSearchRunOperationsHandleAnUnavailableService(t *testing.T) {
	client := newSearchRunClient(t, newSearchCallers(nil), "token-a")
	ctx := t.Context()
	get, err := client.GetSearch(ctx, connect.NewRequest(&v1.GetSearchRequest{Id: "a"}))
	if err != nil || get.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("get = %v, error = %v", get, err)
	}
	remove, err := client.DeleteSearch(ctx, connect.NewRequest(&v1.DeleteSearchRequest{Id: "a"}))
	if err != nil || remove.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("delete = %v, error = %v", remove, err)
	}
	list, err := client.ListSearchFunctions(ctx, connect.NewRequest(&v1.ListSearchFunctionsRequest{}))
	if err != nil || list.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("list = %v, error = %v", list, err)
	}
}

func TestAProblemOverARangeArrivesWithItsEnd(t *testing.T) {
	problem := searchquery.Problem{
		Position: searchquery.Position{Line: 1, Column: 17}, End: searchquery.Position{Line: 1, Column: 22},
		Message: "searchQuery.outsideQuotes", Params: map[string]string{"text": "Кришна"},
	}
	fakeCallers := newCallersRunning(func(context.Context, domain.Vault, searchquery.Request) (searchquery.SearchResults, error) {
		return searchquery.SearchResults{}, &searchquery.ParseError{Problems: []searchquery.Problem{problem}}
	})
	client := newSearchRunClient(t, fakeCallers, "token-a")
	started, err := client.StartSearch(t.Context(), connect.NewRequest(&v1.StartSearchRequest{Query: `meaning("a") && Кришна`}))
	if err != nil {
		t.Fatal(err)
	}

	got, err := client.GetSearch(t.Context(), connect.NewRequest(&v1.GetSearchRequest{Id: started.Msg.GetId(), WaitMs: 30000}))

	errs := got.Msg.GetSearch().GetErrors()
	if err != nil || len(errs) != 1 || errs[0].GetLine() != 1 || errs[0].GetColumn() != 17 || errs[0].GetEndLine() != 1 ||
		errs[0].GetEndColumn() != 22 || errs[0].GetMessage() != problem.Message || errs[0].GetParams()["text"] != "Кришна" {
		t.Errorf("errors %v (%v), want the problem from 1:17 to 1:22", errs, err)
	}
}

type queryProblemParser struct{}

func (queryProblemParser) ParseQuery(string, searchquery.Catalog) (searchquery.RawNode, error) {
	return searchquery.RawNode{}, &searchquery.ParseError{Problems: []searchquery.Problem{{
		Position: searchquery.Position{Line: 2, Column: 4}, End: searchquery.Position{Line: 2, Column: 9},
		Message: "searchQuery.unknownFunction", Params: map[string]string{"name": "meanin"}, Suggestion: "meaning",
	}}}
}

func TestCheckSearchQueryReportsTheProblemWithoutAVaultOrASearch(t *testing.T) {
	fakeCallers, q := newRunCallers(t)
	fakeCallers.vault = nil
	find := searchqueryusecase.NewFindSearchResults(searchqueryusecase.FindSearchResultsDeps{
		Parser: queryProblemParser{}, Clock: testsupport.NewClock(),
	})
	fakeCallers.search.Runs.Check = searchqueryusecase.NewCheckSearchQuery(find)
	client := newSearchRunClient(t, fakeCallers, "token-a")
	got, err := client.CheckSearchQuery(t.Context(), connect.NewRequest(&v1.CheckSearchQueryRequest{Query: "words(\"a\") &&\n  (meanin(\"b\"))"}))
	if err != nil || got.Msg.GetError() != 0 || len(got.Msg.GetErrors()) != 1 {
		t.Fatalf("check: %v, %v", got, err)
	}
	p := got.Msg.GetErrors()[0]
	if p.GetLine() != 2 || p.GetColumn() != 4 || p.GetEndLine() != 2 || p.GetEndColumn() != 9 ||
		p.GetMessage() != "searchQuery.unknownFunction" || p.GetParams()["name"] != "meanin" || p.GetSuggestion() != "meaning" {
		t.Errorf("problem: %+v", p)
	}
	if len(q.vaults) != 0 {
		t.Error("checking the query started a search")
	}
}

func TestListSearchFunctionsListsTheLanguage(t *testing.T) {
	fakeCallers, _ := newRunCallers(t)
	client := newSearchRunClient(t, fakeCallers, "token-a")
	got, err := client.ListSearchFunctions(t.Context(), connect.NewRequest(&v1.ListSearchFunctionsRequest{}))
	if err != nil || got.Msg.GetRevision() != searchquery.GetCatalogRevision(searchquery.GetBuiltinCatalog()) {
		t.Fatalf("listing %v (%v)", got.Msg, err)
	}
	var names []string
	for _, f := range got.Msg.GetFunctions() {
		names = append(names, f.GetName())
		if f.GetSummary() == "" || f.GetDescription() == "" || f.GetExample() == "" || len(f.GetSignatures()) == 0 {
			t.Errorf("function %v lacks a summary, a description, an example or a signature", f)
		}
	}
	if !slices.Equal(names, searchquery.ListFunctionNames(searchquery.GetBuiltinCatalog())) {
		t.Errorf("names %v", names)
	}
}

func TestAHostWithoutSearchesAnswersNoModel(t *testing.T) {
	fakeCallers := newSearchCallers(&recordingSearch{})
	client := newSearchRunClient(t, fakeCallers, "token-a")
	got, err := client.StartSearch(t.Context(), connect.NewRequest(&v1.StartSearchRequest{Query: `words("tide")`}))
	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Fatalf("start %v (%v), want NO_SEARCH_SOURCE", got.Msg, err)
	}
	check, err := client.CheckSearchQuery(t.Context(), connect.NewRequest(&v1.CheckSearchQueryRequest{Query: `words("tide")`}))
	if err != nil || check.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Fatalf("check %v (%v), want NO_SEARCH_SOURCE", check, err)
	}
	page, err := client.GetSearch(t.Context(), connect.NewRequest(&v1.GetSearchRequest{}))
	if err != nil || page.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("get = %v (%v), want NO_SEARCH_SOURCE", page, err)
	}
	removed, err := client.DeleteSearch(t.Context(), connect.NewRequest(&v1.DeleteSearchRequest{}))
	if err != nil || removed.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("delete = %v (%v), want NO_SEARCH_SOURCE", removed, err)
	}
	functions, err := client.ListSearchFunctions(t.Context(), connect.NewRequest(&v1.ListSearchFunctionsRequest{}))
	if err != nil || functions.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("list = %v (%v), want NO_SEARCH_SOURCE", functions, err)
	}
}

func TestSearchCallsWithoutAVaultStillCheckThePluginToken(t *testing.T) {
	fakeCallers, _ := newRunCallers(t)
	fakeCallers.vault = nil
	client := newSearchRunClient(t, fakeCallers, "token-a")
	ctx := t.Context()
	start, err := client.StartSearch(ctx, connect.NewRequest(&v1.StartSearchRequest{Query: `words("tide")`}))
	if err != nil || start.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_VAULT {
		t.Fatalf("start %v (%v), want NO_VAULT", start, err)
	}
	unknown := newSearchRunClient(t, fakeCallers, "token-unknown")
	_, err = unknown.CheckSearchQuery(ctx, connect.NewRequest(&v1.CheckSearchQueryRequest{Query: `words("tide")`}))
	if readCode(t, err) != connect.CodeUnauthenticated {
		t.Errorf("check with an unknown token: %v", err)
	}
	_, getErr := unknown.GetSearch(ctx, connect.NewRequest(&v1.GetSearchRequest{}))
	_, deleteErr := unknown.DeleteSearch(ctx, connect.NewRequest(&v1.DeleteSearchRequest{}))
	_, listErr := unknown.ListSearchFunctions(ctx, connect.NewRequest(&v1.ListSearchFunctionsRequest{}))
	for name, err := range map[string]error{"get": getErr, "delete": deleteErr, "list": listErr} {
		if connect.CodeOf(err) != connect.CodeUnauthenticated {
			t.Errorf("%s: error = %v, want unauthenticated", name, err)
		}
	}
}
