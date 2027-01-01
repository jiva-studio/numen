package hostendpoint

import (
	"context"
	"math"
	"slices"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
)

func (s *recordingSearch) SearchText(_ context.Context, v domain.Vault, q plugin.SearchResultQuery) ([]domain.SearchResult, error) {
	s.vaults = append(s.vaults, v.ID)
	s.textQueries = append(s.textQueries, q)
	return []domain.SearchResult{
		{
			Path: "library/Birds.pdf", Text: "the gray heron", PlaceLabel: "page 12",
			Start: 400, Length: 700, Selector: domain.Selector(`{"page":12}`),
		},
		{Path: "notes/Heron.md", Text: "herons fish", Start: 20, Length: 40, MatchLine: 4},
	}, s.err
}

func (s *recordingSearch) FindNearestChunks(_ context.Context, v domain.Vault, _ sourcedomain.NearestQuery) ([]searchsource.Match, error) {
	s.vaults = append(s.vaults, v.ID)
	return nil, s.err
}

type nearestSearch struct {
	recordingSearch
	query sourcedomain.NearestQuery
}

func (s *nearestSearch) FindNearestChunks(_ context.Context, _ domain.Vault, query sourcedomain.NearestQuery) ([]searchsource.Match, error) {
	s.query = query
	return []searchsource.Match{{ChunkID: "c1", Score: 0.75}}, s.err
}

func TestHostSearchNearestChunksPreservesScopeAndMatches(t *testing.T) {
	search := &nearestSearch{}
	client := newSearchClient(t, newSearchCallers(search), "token-a")
	req := &v1.FindNearestChunksRequest{
		Place: &v1.SearchPlace{Recipe: "r"}, Vector: []float32{1, 0}, Kinds: []string{"note", "file"},
		Limit: 3, Floor: 0.5, PathPrefix: "books/", PluginPrefix: "/plugin/a/", ExcludePrefix: "/plugin/a/b/",
	}
	got, err := client.FindNearestChunks(t.Context(), connect.NewRequest(req))
	if err != nil || len(got.Msg.GetMatches()) != 1 || got.Msg.GetMatches()[0].GetChunkId() != "c1" || got.Msg.GetMatches()[0].GetScore() != 0.75 {
		t.Fatalf("matches = %v, error = %v", got, err)
	}
	q := search.query
	if q.Recipe != "r" || q.Limit != 3 || q.Floor != 0.5 || q.PathPrefix != req.GetPathPrefix() ||
		q.PluginPrefix != req.GetPluginPrefix() || q.ExcludePrefix != req.GetExcludePrefix() ||
		!slices.Equal(q.Vector, req.GetVector()) || !slices.Equal(q.Kinds, []domain.SourceKind{domain.KindNote, domain.KindFile}) {
		t.Errorf("query = %+v", q)
	}
}

func TestHostSearchNearestChunksRejectsInvalidKindsAndWithholdsFailedResults(t *testing.T) {
	search := &nearestSearch{}
	client := newSearchClient(t, newSearchCallers(search), "token-a")
	_, err := client.FindNearestChunks(t.Context(), connect.NewRequest(&v1.FindNearestChunksRequest{Kinds: []string{"unknown"}, Limit: 3}))
	if connect.CodeOf(err) != connect.CodeInvalidArgument || search.query.Limit != 0 {
		t.Errorf("invalid kind: error = %v, query = %+v", err, search.query)
	}
	search.err = plugin.ErrRecipeMismatch
	got, err := client.FindNearestChunks(t.Context(), connect.NewRequest(&v1.FindNearestChunksRequest{}))
	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_RECIPE_MISMATCH || len(got.Msg.GetMatches()) != 0 {
		t.Errorf("failed search = %v, error = %v", got, err)
	}
}

func TestHostSearchTextRejectsInvalidCollectionScopesBeforeSearching(t *testing.T) {
	search := &recordingSearch{}
	client := newTextSearchClient(t, newSearchCallers(search), "token-a")
	filter := &v1.CollectionFilter{PluginId: "md.numen.history", Collection: "chats", OnlyGroupId: "active", BeforeRunId: "run"}
	for _, msg := range []*v1.SearchTextRequest{
		{Kinds: []string{"collection"}},
		{Kinds: []string{"collection", "note"}, CollectionFilter: filter},
		{Kinds: []string{"collection"}, CollectionFilter: &v1.CollectionFilter{PluginId: "md.numen.history", Collection: "chats", BeforeRunId: "run"}},
		{Kinds: []string{"note"}, CollectionFilter: filter},
	} {
		_, err := client.SearchText(t.Context(), connect.NewRequest(msg))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("request = %v, error = %v", msg, err)
		}
	}
	got, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{Kinds: []string{"collection"}, CollectionFilter: filter}))
	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_INVALID || len(search.textQueries) != 0 {
		t.Errorf("missing collection service: response = %v, error = %v, queries = %v", got, err, search.textQueries)
	}
}

func TestHostSearchTextWritesCollectionTargetsWithoutFilePaths(t *testing.T) {
	found, err := writeSearchResults([]domain.SearchResult{{Path: "/plugin/md.numen.history/chats/active/question", Author: "Alice"}})
	if err != nil || len(found) != 1 {
		t.Fatalf("results = %v, error = %v", found, err)
	}
	target := found[0].GetTarget()
	if found[0].GetPath() != "" || target.GetPluginId() != "md.numen.history" || target.GetCollection() != "chats" ||
		target.GetGroupId() != "active" || target.GetSourceId() != "question" || target.GetAuthor() != "Alice" {
		t.Errorf("result = %v", found[0])
	}
}

func TestHostSearchTextReturnPlacesAndCheckPermission(t *testing.T) {
	search := &recordingSearch{}
	fakeCallers := newSearchCallers(search)
	client := newTextSearchClient(t, fakeCallers, "token-a")

	got, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{
		Query: "heron", Limit: 5, Kinds: []string{"file"}, PathPrefix: "library/",
	}))
	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || len(got.Msg.GetResults()) != 2 {
		t.Fatalf("returned %v (%v)", got.Msg, err)
	}
	first, second := got.Msg.GetResults()[0], got.Msg.GetResults()[1]
	if first.GetPath() != "library/Birds.pdf" || first.GetText() != "the gray heron" || first.GetPlaceLabel() != "page 12" ||
		first.GetByteRange().GetStart() != 400 || first.GetByteRange().GetEnd() != 1100 || first.GetSelector() != `{"page":12}` {
		t.Errorf("the first passage is %v", first)
	}
	if second.GetPath() != "notes/Heron.md" || second.GetMatchLine() != 4 || second.GetByteRange().GetEnd() != 60 {
		t.Errorf("the second passage is %v", second)
	}
	received := search.textQueries
	if len(received) != 1 || received[0].Query != "heron" || received[0].Limit != 5 || received[0].PathPrefix != "library/" ||
		!slices.Equal(received[0].Kinds, []domain.SourceKind{domain.KindFile}) {
		t.Errorf("the search was received %+v", received)
	}
	if !slices.Equal(fakeCallers.checked, []string{"md.numen.a index:read", "md.numen.a index:read"}) {
		t.Errorf("checked %v, want index:read before and after search", fakeCallers.checked)
	}
}

type revokingSearch struct {
	recordingSearch
	host *callers
}

func (s *revokingSearch) SearchText(context.Context, domain.Vault, plugin.SearchResultQuery) ([]domain.SearchResult, error) {
	s.host.granted = nil
	return []domain.SearchResult{{Text: "private excerpt"}}, nil
}

func TestHostSearchTextWithholdsResultsAfterPermissionRevocation(t *testing.T) {
	host := newSearchCallers(nil)
	host.confined = true
	host.granted = []string{"index:read"}
	host.search = searchOf(&revokingSearch{host: host})
	client := newTextSearchClient(t, host, "token-a")
	got, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{Query: "heron"}))
	if got != nil || readCode(t, err) != connect.CodePermissionDenied {
		t.Fatalf("search returned %v (%v), want permission denied without results", got, err)
	}
}

func TestHostSearchTextDenyPluginWithoutPermission(t *testing.T) {
	fakeCallers := newSearchCallers(&recordingSearch{})
	denied := newTextSearchClient(t, fakeCallers, "token-b")
	if _, err := denied.SearchText(
		t.Context(),
		connect.NewRequest(&v1.SearchTextRequest{Query: "heron"}),
	); readCode(
		t,
		err,
	) != connect.CodePermissionDenied {
		t.Errorf("a plugin without the permission got %v", err)
	}
}

func TestHostSearchTextRejectsAnUnknownVault(t *testing.T) {
	search := &recordingSearch{}
	fakeCallers := newSearchCallers(search)
	client := newTextSearchClient(t, fakeCallers, "token-a")

	unknown := connect.NewRequest(&v1.SearchTextRequest{Query: "heron"})
	unknown.Header().Set("Numen-Vault", "v9")
	if _, err := client.SearchText(t.Context(), unknown); readCode(t, err) != connect.CodeNotFound {
		t.Errorf("an unknown vault got %v, want not found", err)
	}
	if len(search.textQueries) != 0 {
		t.Errorf("the search ran for a call that was rejected: %+v", search.textQueries)
	}
}

func TestHostSearchWithoutIndexReportsNoIndex(t *testing.T) {
	fakeCallers := newSearchCallers(nil)
	client := newTextSearchClient(t, fakeCallers, "token-a")
	got, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{Query: "heron"}))
	if err != nil || got.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("returned %v (%v), want the no-index error", got.Msg, err)
	}
}

// farSearch returns a passage of a text longer than a range on the wire can address.
type farSearch struct {
	recordingSearch
}

func (s *farSearch) SearchText(context.Context, domain.Vault, plugin.SearchResultQuery) ([]domain.SearchResult, error) {
	return []domain.SearchResult{{Path: "library/Atlas.pdf", Text: "heron", Start: math.MaxInt32 - 5, Length: 10}}, nil
}

func TestHostSearchTextRejectsResultBeyondWireRange(t *testing.T) {
	client := newTextSearchClient(t, newSearchCallers(&farSearch{}), "token-a")
	got, err := client.SearchText(t.Context(), connect.NewRequest(&v1.SearchTextRequest{Query: "heron"}))
	if readCode(t, err) != connect.CodeOutOfRange {
		t.Errorf("a passage ending past the largest range returned %v (%v), want out of range", got, err)
	}
}
