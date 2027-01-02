package hostendpoint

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

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
)

// recordingSearch answers the search calls with fixed values and records the vault and the arguments
// of each. A call answers err when it is set.
type recordingSearch struct {
	err     error
	vaults  []domain.VaultID
	recipes []string
	queries []plugin.SimilarityQuery
	floors  []float64

	textQueries []plugin.SearchResultQuery
}

func (s *recordingSearch) GetEmbeddingState(_ context.Context, v domain.Vault) (plugin.EmbeddingState, error) {
	s.vaults = append(s.vaults, v.ID)
	return plugin.EmbeddingState{Recipe: "r", Model: "m", FloorHint: 0.4, ChunkCount: 5, EmbeddedCount: 5}, s.err
}

func (s *recordingSearch) GetIndexStats(_ context.Context, v domain.Vault) (plugin.IndexStats, error) {
	s.vaults = append(s.vaults, v.ID)
	return plugin.IndexStats{
		Recipe: "r", Model: "m", Dimensions: 1024, Chunks: 12, Vectors: 9, Sources: 3,
		Extensions:    []plugin.ExtensionStats{{Extension: "md", Sources: 2, Chunks: 7}, {Extension: "pdf", Sources: 1, Chunks: 5}},
		DatabaseBytes: 4096, VectorBytes: 2048,
	}, s.err
}

func (s *recordingSearch) EmbedTexts(_ context.Context, texts []string) (plugin.EmbeddedTexts, error) {
	vectors := make([][]float32, len(texts))
	for i := range texts {
		vectors[i] = []float32{float32(i), 1}
	}
	return plugin.EmbeddedTexts{Recipe: "r", Vectors: vectors}, s.err
}

func (s *recordingSearch) SampleSimilarities(_ context.Context, v domain.Vault, recipe string, queries []plugin.SimilarityQuery) (plugin.SimilaritySample, error) {
	s.vaults = append(s.vaults, v.ID)
	s.recipes = append(s.recipes, recipe)
	s.queries = append(s.queries, queries...)
	return plugin.SimilaritySample{ChunkCount: 3, SourceCount: 2, Rows: [][]float64{{0.25, 0.5}, nil}}, s.err
}

func (s *recordingSearch) GetBestSimilarity(context.Context, domain.Vault, string, []float32) (float64, error) {
	return 0.75, s.err
}

func (s *recordingSearch) GetSearchFloor(context.Context, domain.Vault, string) (plugin.SearchFloor, error) {
	return plugin.SearchFloor{
		Floor: 0.5, Source: plugin.FloorStored, Stored: 0.5, Hint: 0.4, Default: 0.3,
	}, s.err
}

func (s *recordingSearch) SetSearchFloor(_ context.Context, v domain.Vault, _ string, floor float64) error {
	s.vaults = append(s.vaults, v.ID)
	s.floors = append(s.floors, floor)
	return s.err
}

func newSearchClient(t *testing.T, fakeCallers *callers, token string) numenv1connect.HostSearchServiceClient {
	t.Helper()
	endpoint := &Endpoint{callers: fakeCallers.asCallers()}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostSearchServiceHandler(&searchEndpoint{endpoint: endpoint}, endpoint.newPermissionOption()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewHostSearchServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

func newSearchRunClient(t *testing.T, fakeCallers *callers, token string) numenv1connect.HostSearchRunServiceClient {
	t.Helper()
	endpoint := &Endpoint{callers: fakeCallers.asCallers()}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewHostSearchRunServiceHandler(&searchRunEndpoint{searchEndpoint: searchEndpoint{endpoint: endpoint}}, endpoint.newPermissionOption()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewHostSearchRunServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

func newTextSearchClient(t *testing.T, fakeCallers *callers, token string) numenv1connect.SearchServiceClient {
	t.Helper()
	endpoint := &Endpoint{callers: fakeCallers.asCallers()}
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewSearchServiceHandler(&searchTextEndpoint{searchEndpoint: searchEndpoint{endpoint: endpoint}}, endpoint.newPermissionOption()))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return numenv1connect.NewSearchServiceClient(server.Client(), server.URL, connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

func newSearchCallers(search any) *callers {
	fakeCallers := newCallers()
	fakeCallers.vault = vaultOf(newMemoryVault(nil))
	fakeCallers.search = searchOf(search)
	return fakeCallers
}

func TestHostSearchAnswersEveryCallAndChecksItsPermission(t *testing.T) {
	ctx := t.Context()
	search := &recordingSearch{}
	fakeCallers := newSearchCallers(search)
	client := newSearchClient(t, fakeCallers, "token-a")

	state, err := client.GetEmbeddingState(ctx, connect.NewRequest(&v1.GetEmbeddingStateRequest{}))
	if err != nil || state.Msg.GetRecipe() != "r" || state.Msg.GetModel() != "m" || state.Msg.GetFloorHint() != 0.4 ||
		state.Msg.GetChunkCount() != 5 || state.Msg.GetEmbeddedCount() != 5 || !state.Msg.GetIsReady() {
		t.Fatalf("state %v (%v)", state.Msg, err)
	}
	embedded, err := client.EmbedTexts(ctx, connect.NewRequest(&v1.EmbedTextsRequest{Texts: []string{"a", "b"}}))
	if err != nil || embedded.Msg.GetRecipe() != "r" || len(embedded.Msg.GetVectors()) != 2 || embedded.Msg.GetVectors()[1].GetValues()[0] != 1 {
		t.Fatalf("embedded %v (%v)", embedded.Msg, err)
	}
	sample, err := client.SampleSimilarities(ctx, connect.NewRequest(&v1.SampleSimilaritiesRequest{
		Recipe: "r",
		Queries: []*v1.SimilarityQuery{
			{Vector: &v1.FloatVector{Values: []float32{1, 0}}, Path: "a.md"},
			{},
		},
	}))
	if err != nil || sample.Msg.GetChunkCount() != 3 || sample.Msg.GetSourceCount() != 2 || len(sample.Msg.GetRows()) != 2 ||
		!slices.Equal(sample.Msg.GetRows()[0].GetValues(), []float64{0.25, 0.5}) || len(sample.Msg.GetRows()[1].GetValues()) != 0 {
		t.Fatalf("sample %v (%v)", sample.Msg, err)
	}
	best, err := client.GetBestSimilarity(ctx, connect.NewRequest(&v1.GetBestSimilarityRequest{Recipe: "r", Query: []float32{1}}))
	if err != nil || best.Msg.GetSimilarity() != 0.75 {
		t.Fatalf("best %v (%v)", best.Msg, err)
	}
	floor, err := client.GetSearchFloor(ctx, connect.NewRequest(&v1.GetSearchFloorRequest{Recipe: "r"}))
	if err != nil || floor.Msg.GetFloor() != 0.5 || floor.Msg.GetSource() != v1.SearchFloorSource_SEARCH_FLOOR_SOURCE_STORED ||
		floor.Msg.GetStoredFloor() != 0.5 || floor.Msg.GetHintFloor() != 0.4 || floor.Msg.GetDefaultFloor() != 0.3 {
		t.Fatalf("floor %v (%v)", floor.Msg, err)
	}
	set, err := client.SetSearchFloor(ctx, connect.NewRequest(&v1.SetSearchFloorRequest{Recipe: "r", Floor: 0.6}))
	if err != nil || set.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		t.Fatalf("set %v (%v)", set.Msg, err)
	}
	if !slices.Equal(search.recipes, []string{"r"}) || len(search.queries) != 2 || search.queries[0].Path != "a.md" ||
		!slices.Equal(search.queries[0].Vector, []float32{1, 0}) || len(search.queries[1].Vector) != 0 ||
		!slices.Equal(search.floors, []float64{0.6}) {
		t.Errorf("the host received recipes %v, queries %v and floors %v", search.recipes, search.queries, search.floors)
	}
	for _, permission := range []string{"index:read", "search:policy"} {
		if !slices.Contains(fakeCallers.checked, "md.numen.a "+permission) {
			t.Errorf("checked %v, want %s asked", fakeCallers.checked, permission)
		}
	}
	wantChecked := []string{
		"md.numen.a index:read", "md.numen.a index:read", "md.numen.a index:read", "md.numen.a index:read",
		"md.numen.a search:policy", "md.numen.a search:policy",
	}
	if !slices.Equal(fakeCallers.checked, wantChecked) {
		t.Errorf("checked %v, want %v", fakeCallers.checked, wantChecked)
	}
}

func TestHostSearchRefusesAPluginWithoutPermissionAndAnUnknownToken(t *testing.T) {
	ctx := t.Context()
	fakeCallers := newSearchCallers(&recordingSearch{})

	denied := newSearchClient(t, fakeCallers, "token-b")
	if _, err := denied.SampleSimilarities(ctx, connect.NewRequest(&v1.SampleSimilaritiesRequest{Recipe: "r"})); readCode(t, err) != connect.CodePermissionDenied {
		t.Errorf("a plugin without the permission got %v", err)
	}
	if _, err := denied.SetSearchFloor(ctx, connect.NewRequest(&v1.SetSearchFloorRequest{Recipe: "r", Floor: 0.5})); readCode(t, err) != connect.CodePermissionDenied {
		t.Errorf("a plugin without the permission set a floor: %v", err)
	}
	unknown := newSearchClient(t, fakeCallers, "token-unknown")
	if _, err := unknown.GetEmbeddingState(ctx, connect.NewRequest(&v1.GetEmbeddingStateRequest{})); readCode(t, err) != connect.CodeUnauthenticated {
		t.Errorf("an unknown token got %v", err)
	}
}

func TestHostSearchNamesTheVaultOfTheHeaderAndRefusesAnUnknownOne(t *testing.T) {
	ctx := t.Context()
	search := &recordingSearch{}
	physics := newMemoryVault(nil)
	physics.others = map[domain.VaultID]*memoryVault{
		"v2": {vault: &domain.Vault{ID: "v2", Name: "Chemistry", Path: "/vaults/Chemistry"}},
	}
	fakeCallers := newCallers()
	fakeCallers.vault = vaultOf(physics)
	fakeCallers.search = searchOf(search)
	client := newSearchClient(t, fakeCallers, "token-a")

	named := connect.NewRequest(&v1.SampleSimilaritiesRequest{Recipe: "r"})
	named.Header().Set("Numen-Vault", "v2")
	if _, err := client.SampleSimilarities(ctx, named); err != nil {
		t.Fatal(err)
	}
	if _, err := client.SampleSimilarities(ctx, connect.NewRequest(&v1.SampleSimilaritiesRequest{Recipe: "r"})); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(search.vaults, []domain.VaultID{"v2", "v1"}) {
		t.Errorf("the calls worked the vaults %v, want the named v2 and then the shown v1", search.vaults)
	}

	unknown := connect.NewRequest(&v1.SampleSimilaritiesRequest{Recipe: "r"})
	unknown.Header().Set("Numen-Vault", "v9")
	if _, err := client.SampleSimilarities(ctx, unknown); readCode(t, err) != connect.CodeNotFound {
		t.Errorf("an unknown vault got %v, want not found", err)
	}
	setUnknown := connect.NewRequest(&v1.SetSearchFloorRequest{Recipe: "r", Floor: 0.5})
	setUnknown.Header().Set("Numen-Vault", "v9")
	if _, err := client.SetSearchFloor(ctx, setUnknown); readCode(t, err) != connect.CodeNotFound {
		t.Errorf("a floor set on an unknown vault got %v, want not found", err)
	}
	if len(search.floors) != 0 {
		t.Errorf("a floor was set on an unknown vault: %v", search.floors)
	}
}

func TestHostSearchWithholdsFailedIndexAndEmbeddingResults(t *testing.T) {
	host := newSearchCallers(&recordingSearch{err: plugin.ErrEmbeddingFailed})
	client := newSearchClient(t, host, "token-a")
	ctx := t.Context()
	state, err := client.GetEmbeddingState(ctx, connect.NewRequest(&v1.GetEmbeddingStateRequest{}))
	if err != nil || state.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNAVAILABLE || state.Msg.GetIsReady() {
		t.Errorf("embedding state = %v, error = %v", state, err)
	}
	embedded, err := client.EmbedTexts(ctx, connect.NewRequest(&v1.EmbedTextsRequest{Texts: []string{"a"}}))
	if err != nil || embedded.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNAVAILABLE || len(embedded.Msg.GetVectors()) != 0 {
		t.Errorf("vectors = %v, error = %v", embedded, err)
	}
	best, err := client.GetBestSimilarity(ctx, connect.NewRequest(&v1.GetBestSimilarityRequest{}))
	if err != nil || best.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNAVAILABLE || best.Msg.GetSimilarity() != 0 {
		t.Errorf("similarity = %v, error = %v", best, err)
	}
	floor, err := client.GetSearchFloor(ctx, connect.NewRequest(&v1.GetSearchFloorRequest{}))
	if err != nil || floor.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNAVAILABLE || floor.Msg.GetFloor() != 0 {
		t.Errorf("floor = %v, error = %v", floor, err)
	}
	stats, err := newTextSearchClient(t, host, "token-a").GetIndexStats(ctx, connect.NewRequest(&v1.GetIndexStatsRequest{}))
	if err != nil || stats.Msg.GetError() != v1.ErrorCode_ERROR_CODE_UNAVAILABLE {
		t.Errorf("stats = %v, error = %v", stats, err)
	}
}

func TestHostSearchReturnsTransportErrorsForFailedReads(t *testing.T) {
	host := newSearchCallers(&recordingSearch{err: errors.New("disk")})
	client := newSearchClient(t, host, "token-a")
	text := newTextSearchClient(t, host, "token-a")
	ctx := t.Context()
	_, stateErr := client.GetEmbeddingState(ctx, connect.NewRequest(&v1.GetEmbeddingStateRequest{}))
	_, statsErr := text.GetIndexStats(ctx, connect.NewRequest(&v1.GetIndexStatsRequest{}))
	_, embedErr := client.EmbedTexts(ctx, connect.NewRequest(&v1.EmbedTextsRequest{}))
	_, sampleErr := client.SampleSimilarities(ctx, connect.NewRequest(&v1.SampleSimilaritiesRequest{}))
	_, bestErr := client.GetBestSimilarity(ctx, connect.NewRequest(&v1.GetBestSimilarityRequest{}))
	_, nearestErr := client.FindNearestChunks(ctx, connect.NewRequest(&v1.FindNearestChunksRequest{}))
	_, textErr := text.SearchText(ctx, connect.NewRequest(&v1.SearchTextRequest{Query: "sea"}))
	for name, err := range map[string]error{
		"state": stateErr, "stats": statsErr, "embed": embedErr, "sample": sampleErr,
		"best": bestErr, "nearest": nearestErr, "text": textErr,
	} {
		if connect.CodeOf(err) != connect.CodeInternal {
			t.Errorf("%s: error = %v, want internal", name, err)
		}
	}
}

func TestHostSearchReportsCancellationBeforeAnIndexFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	code, err := answerSearch(ctx, plugin.ErrNoSearchSource)
	if code != 0 || connect.CodeOf(err) != connect.CodeCanceled || !errors.Is(err, context.Canceled) {
		t.Errorf("answer = %v, %v, want canceled", code, err)
	}
}

func TestHostSearchChecksTheTokenBeforeSelectingAVault(t *testing.T) {
	for _, host := range []*callers{newCallers(), newSearchCallers(&recordingSearch{})} {
		endpoint := searchEndpoint{endpoint: &Endpoint{callers: host.asCallers()}}
		header := http.Header{"Authorization": {"Bearer unknown"}, "Numen-Vault": {"unknown"}}
		call, err := endpoint.begin(header)
		if connect.CodeOf(err) != connect.CodeUnauthenticated || call.hasVault || call.search != nil {
			t.Errorf("begin = %+v, %v, want unauthenticated", call, err)
		}
	}
}

func TestHostSearchAnswersACodeForWhatItCannotServe(t *testing.T) {
	ctx := t.Context()

	noVault := newCallers()
	noVault.search = searchOf(&recordingSearch{})
	state, err := newSearchClient(t, noVault, "token-a").GetEmbeddingState(ctx, connect.NewRequest(&v1.GetEmbeddingStateRequest{}))
	if err != nil || state.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_VAULT {
		t.Errorf("a host showing no vault answered %v (%v)", state.Msg, err)
	}

	noSearch := newCallers()
	noSearch.vault = vaultOf(newMemoryVault(nil))
	embedded, err := newSearchClient(t, noSearch, "token-a").EmbedTexts(ctx, connect.NewRequest(&v1.EmbedTextsRequest{Texts: []string{"a"}}))
	if err != nil || embedded.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("a host with no search answered %v (%v)", embedded.Msg, err)
	}
	noSearchClient := newSearchClient(t, noSearch, "token-a")
	noSearchState, err := noSearchClient.GetEmbeddingState(ctx, connect.NewRequest(&v1.GetEmbeddingStateRequest{}))
	if err != nil || noSearchState.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("state without an index = %v (%v)", noSearchState, err)
	}
	noSearchFloor, err := noSearchClient.GetSearchFloor(ctx, connect.NewRequest(&v1.GetSearchFloorRequest{}))
	if err != nil || noSearchFloor.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE {
		t.Errorf("floor without an index = %v (%v)", noSearchFloor, err)
	}

	for _, tc := range []struct {
		name string
		err  error
		want v1.ErrorCode
	}{
		{"no search source", plugin.ErrNoSearchSource, v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE},
		{"a recipe mismatch", plugin.ErrRecipeMismatch, v1.ErrorCode_ERROR_CODE_RECIPE_MISMATCH},
		{"an invalid floor", plugin.ErrInvalidFloor, v1.ErrorCode_ERROR_CODE_INVALID},
		{"a limit exceeded", plugin.ErrLimitExceeded, v1.ErrorCode_ERROR_CODE_LIMIT_EXCEEDED},
		{"an embedding failure", plugin.ErrEmbeddingFailed, v1.ErrorCode_ERROR_CODE_UNAVAILABLE},
		{"an invalid query", plugin.ErrInvalidQuery, v1.ErrorCode_ERROR_CODE_INVALID},
		{"an unavailable plugin source", sourcedomain.ErrPluginSourceUnavailable, v1.ErrorCode_ERROR_CODE_INVALID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newSearchClient(t, newSearchCallers(&recordingSearch{err: tc.err}), "token-a")
			set, err := client.SetSearchFloor(ctx, connect.NewRequest(&v1.SetSearchFloorRequest{Recipe: "r", Floor: 0.5}))
			if err != nil || set.Msg.GetError() != tc.want {
				t.Errorf("answered %v (%v), want %v", set.Msg, err, tc.want)
			}
			sampled, err := client.SampleSimilarities(ctx, connect.NewRequest(&v1.SampleSimilaritiesRequest{Recipe: "r"}))
			if err != nil || sampled.Msg.GetError() != tc.want || len(sampled.Msg.GetRows()) != 0 || sampled.Msg.GetChunkCount() != 0 {
				t.Errorf("answered %v (%v), want only the code %v", sampled.Msg, err, tc.want)
			}
		})
	}

	failing := newSearchClient(t, newSearchCallers(&recordingSearch{err: errors.New("disk")}), "token-a")
	if _, err := failing.GetSearchFloor(ctx, connect.NewRequest(&v1.GetSearchFloorRequest{Recipe: "r"})); readCode(t, err) != connect.CodeInternal {
		t.Errorf("a failure the protocol does not name got %v, want internal", err)
	}
}

func TestHostSearchAnswersTheIndexStatistics(t *testing.T) {
	ctx := t.Context()
	search := &recordingSearch{}
	fakeCallers := newSearchCallers(search)
	client := newTextSearchClient(t, fakeCallers, "token-a")

	stats, err := client.GetIndexStats(ctx, connect.NewRequest(&v1.GetIndexStatsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	got := stats.Msg
	if got.GetRecipe() != "r" || got.GetModel() != "m" || got.GetDimensions() != 1024 ||
		got.GetChunkCount() != 12 || got.GetVectorCount() != 9 || got.GetSourceCount() != 3 ||
		got.GetDatabaseBytes() != 4096 || got.GetVectorBytes() != 2048 {
		t.Errorf("answered %v", got)
	}
	if len(got.GetExtensions()) != 2 || got.GetExtensions()[0].GetExtension() != "md" ||
		got.GetExtensions()[0].GetSourceCount() != 2 || got.GetExtensions()[0].GetChunkCount() != 7 ||
		got.GetExtensions()[1].GetExtension() != "pdf" {
		t.Errorf("answered extensions %v", got.GetExtensions())
	}
	if !slices.Equal(fakeCallers.checked, []string{"md.numen.a index:read"}) {
		t.Errorf("checked %v, want index:read asked once", fakeCallers.checked)
	}
	if !slices.Equal(search.vaults, []domain.VaultID{"v1"}) {
		t.Errorf("the call worked the vaults %v, want the shown v1", search.vaults)
	}

	failing := newTextSearchClient(t, newSearchCallers(&recordingSearch{err: plugin.ErrNoSearchSource}), "token-a")
	noModel, err := failing.GetIndexStats(ctx, connect.NewRequest(&v1.GetIndexStatsRequest{}))
	if err != nil || noModel.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE || noModel.Msg.GetChunkCount() != 0 {
		t.Errorf("an installation with no model answered %v (%v)", noModel.Msg, err)
	}
}
