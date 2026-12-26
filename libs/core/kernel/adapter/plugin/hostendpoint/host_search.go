package hostendpoint

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	sourcedomain "github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/convert"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/searchwire"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

// searchEndpoint answers HostSearchService for the plugins that call the host.
type searchEndpoint struct {
	endpoint *Endpoint
}

var _ numenv1connect.HostSearchServiceHandler = (*searchEndpoint)(nil)

// searchTextEndpoint answers SearchService.SearchText and SearchService.GetIndexStats for the plugins that call the host.
type searchTextEndpoint struct {
	numenv1connect.UnimplementedSearchServiceHandler
	searchEndpoint
}

var _ numenv1connect.SearchServiceHandler = (*searchTextEndpoint)(nil)

// searchCall is an authorized search call: the search index and the vault it works. Search is nil
// where the host has no search index.
type searchCall struct {
	search   *SearchAccess
	pluginID string
	vault    domain.Vault
	hasVault bool
}

func (e *searchEndpoint) begin(header http.Header) (searchCall, error) {
	call, err := e.beginUnscoped(header)
	if err != nil || call.search == nil {
		return call, err
	}
	vault, err := e.endpoint.getVault(header)
	if err != nil || vault == nil {
		return call, err
	}
	call.vault, call.hasVault = vault.Switch.GetVault()
	return call, nil
}

func (e *searchEndpoint) beginUnscoped(header http.Header) (searchCall, error) {
	pluginID, err := e.endpoint.Authenticate(header.Get("Authorization"))
	if err != nil {
		return searchCall{}, err
	}
	return searchCall{search: e.endpoint.callers.Lent.GetPluginSearch(), pluginID: pluginID}, nil
}

func (c searchCall) getRefusal() v1.ErrorCode {
	if code := c.getUnscopedRefusal(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return code
	}
	if !c.hasVault {
		return v1.ErrorCode_ERROR_CODE_NO_VAULT
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED
}

func (c searchCall) getUnscopedRefusal() v1.ErrorCode {
	if c.search == nil {
		return v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED
}

func answerSearch(ctx context.Context, err error) (v1.ErrorCode, error) {
	if err == nil {
		return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return 0, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	switch {
	case errors.Is(err, plugin.ErrNoSearchSource):
		return v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE, nil
	case errors.Is(err, plugin.ErrRecipeMismatch):
		return v1.ErrorCode_ERROR_CODE_RECIPE_MISMATCH, nil
	case errors.Is(err, plugin.ErrInvalidFloor):
		return v1.ErrorCode_ERROR_CODE_INVALID, nil
	case errors.Is(err, plugin.ErrLimitExceeded):
		return v1.ErrorCode_ERROR_CODE_LIMIT_EXCEEDED, nil
	case errors.Is(err, plugin.ErrEmbeddingFailed):
		return v1.ErrorCode_ERROR_CODE_UNAVAILABLE, nil
	case errors.Is(err, plugin.ErrInvalidQuery):
		return v1.ErrorCode_ERROR_CODE_INVALID, nil
	case errors.Is(err, sourcedomain.ErrRunUnpublished):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND, nil
	case errors.Is(err, sourcedomain.ErrCollectionDisabled):
		return v1.ErrorCode_ERROR_CODE_DISABLED, nil
	}
	return 0, connect.NewError(connect.CodeInternal, err)
}

func (e *searchEndpoint) GetEmbeddingState(
	ctx context.Context, req *connect.Request[v1.GetEmbeddingStateRequest],
) (*connect.Response[v1.GetEmbeddingStateResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getRefusal(); code != 0 {
		return connect.NewResponse(&v1.GetEmbeddingStateResponse{Error: code}), nil
	}
	state, err := call.search.GetEmbeddingState(ctx, call.vault)
	code, err := answerSearch(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.GetEmbeddingStateResponse{Error: code}), err
	}
	return connect.NewResponse(&v1.GetEmbeddingStateResponse{
		Recipe:        state.Recipe,
		Model:         state.Model,
		FloorHint:     state.FloorHint,
		ChunkCount:    state.ChunkCount,
		EmbeddedCount: state.EmbeddedCount,
		IsReady:       state.IsReady(),
	}), nil
}

func (e *searchTextEndpoint) GetIndexStats(
	ctx context.Context, req *connect.Request[v1.GetIndexStatsRequest],
) (*connect.Response[v1.GetIndexStatsResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getRefusal(); code != 0 {
		return connect.NewResponse(&v1.GetIndexStatsResponse{Error: code}), nil
	}
	stats, err := call.search.GetIndexStats(ctx, call.vault)
	code, err := answerSearch(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.GetIndexStatsResponse{Error: code}), err
	}
	return connect.NewResponse(convert.ConvertIndexStatsToWire(stats)), nil
}

func (e *searchEndpoint) EmbedTexts(
	ctx context.Context, req *connect.Request[v1.EmbedTextsRequest],
) (*connect.Response[v1.EmbedTextsResponse], error) {
	call, err := e.beginUnscoped(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getUnscopedRefusal(); code != 0 {
		return connect.NewResponse(&v1.EmbedTextsResponse{Error: code}), nil
	}
	embedded, err := call.search.EmbedTexts(ctx, req.Msg.GetTexts())
	code, err := answerSearch(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.EmbedTextsResponse{Error: code}), err
	}
	vectors := make([]*v1.FloatVector, len(embedded.Vectors))
	for i, one := range embedded.Vectors {
		vectors[i] = &v1.FloatVector{Values: one}
	}
	return connect.NewResponse(&v1.EmbedTextsResponse{Recipe: embedded.Recipe, Vectors: vectors}), nil
}

func (e *searchEndpoint) SampleSimilarities(
	ctx context.Context, req *connect.Request[v1.SampleSimilaritiesRequest],
) (*connect.Response[v1.SampleSimilaritiesResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getRefusal(); code != 0 {
		return connect.NewResponse(&v1.SampleSimilaritiesResponse{Error: code}), nil
	}
	queries := make([]plugin.SimilarityQuery, len(req.Msg.GetQueries()))
	for i, one := range req.Msg.GetQueries() {
		queries[i] = plugin.SimilarityQuery{Path: one.GetPath(), Vector: one.GetVector().GetValues()}
	}
	sample, err := call.search.SampleSimilarities(ctx, call.vault, req.Msg.GetRecipe(), queries)
	code, err := answerSearch(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.SampleSimilaritiesResponse{Error: code}), err
	}
	rows := make([]*v1.SimilarityRow, len(sample.Rows))
	for i, one := range sample.Rows {
		rows[i] = &v1.SimilarityRow{Values: one}
	}
	return connect.NewResponse(&v1.SampleSimilaritiesResponse{
		ChunkCount:  checkedint.ClampInt32(sample.ChunkCount),
		SourceCount: checkedint.ClampInt32(sample.SourceCount),
		Rows:        rows,
	}), nil
}

func (e *searchEndpoint) GetBestSimilarity(
	ctx context.Context, req *connect.Request[v1.GetBestSimilarityRequest],
) (*connect.Response[v1.GetBestSimilarityResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getRefusal(); code != 0 {
		return connect.NewResponse(&v1.GetBestSimilarityResponse{Error: code}), nil
	}
	best, err := call.search.GetBestSimilarity(ctx, call.vault, req.Msg.GetRecipe(), req.Msg.GetQuery())
	code, err := answerSearch(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.GetBestSimilarityResponse{Error: code}), err
	}
	return connect.NewResponse(&v1.GetBestSimilarityResponse{Similarity: best}), nil
}

func (e *searchTextEndpoint) SearchText(
	ctx context.Context, req *connect.Request[v1.SearchTextRequest],
) (*connect.Response[v1.SearchTextResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getRefusal(); code != 0 {
		return connect.NewResponse(&v1.SearchTextResponse{Error: code}), nil
	}
	query, err := readSearchResultQuery(req.Msg)
	if err != nil {
		return nil, err
	}
	found, err := e.searchText(ctx, call, query, req.Msg.GetCollectionFilter())
	code, err := answerSearch(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.SearchTextResponse{Error: code}), err
	}
	results, err := writeSearchResults(found)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&v1.SearchTextResponse{Results: results}), nil
}

func (e *searchTextEndpoint) searchText(ctx context.Context, call searchCall, query plugin.SearchResultQuery, filter *v1.CollectionFilter) ([]domain.SearchResult, error) {
	runID := filter.GetBeforeRunId()
	if runID == "" {
		return call.search.SearchText(ctx, call.vault, query)
	}
	sources := e.endpoint.callers.Lent.GetPluginSources()
	if sources == nil {
		return nil, plugin.ErrInvalidQuery
	}
	key := sourcedomain.PluginKey{Owner: filter.GetPluginId(), Collection: filter.GetCollection(), GroupID: filter.GetOnlyGroupId()}
	boundary, err := sources.GetBoundary(call.vault.ID, key, runID)
	if err != nil {
		return nil, getBoundaryError(err)
	}
	query.ExcludePrefix = boundary
	found, err := call.search.SearchText(ctx, call.vault, query)
	if err != nil {
		return nil, err
	}
	current, err := sources.GetBoundary(call.vault.ID, key, runID)
	if err != nil {
		return nil, getBoundaryError(err)
	}
	if current != boundary {
		return nil, plugin.ErrInvalidQuery
	}
	return found, nil
}

// getBoundaryError keeps the errors that say why the selected group has no boundary, and rejects the
// filter for every other one.
func getBoundaryError(err error) error {
	if errors.Is(err, sourcedomain.ErrRunUnpublished) || errors.Is(err, sourcedomain.ErrCollectionDisabled) {
		return err
	}
	return plugin.ErrInvalidQuery
}

func readKinds(names []string) ([]domain.SourceKind, error) {
	kinds := make([]domain.SourceKind, len(names))
	for i, kind := range names {
		switch one := domain.SourceKind(kind); one {
		case domain.KindNote, domain.KindFile, domain.KindPlugin:
			kinds[i] = one
		default:
			return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("invalid source kind %q: use %q or %q", kind, domain.KindNote, domain.KindFile))
		}
	}
	return kinds, nil
}

func (e *searchEndpoint) FindNearestChunks(
	ctx context.Context, req *connect.Request[v1.FindNearestChunksRequest],
) (*connect.Response[v1.FindNearestChunksResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getRefusal(); code != 0 {
		return connect.NewResponse(&v1.FindNearestChunksResponse{Error: code}), nil
	}
	kinds, err := readKinds(req.Msg.GetKinds())
	if err != nil {
		return nil, err
	}
	found, err := call.search.FindNearestChunks(ctx, call.vault, sourcedomain.NearestQuery{
		Recipe: req.Msg.GetPlace().GetRecipe(), Vector: req.Msg.GetVector(), Kinds: kinds,
		PluginPrefix: req.Msg.GetPluginPrefix(), ExcludePrefix: req.Msg.GetExcludePrefix(), PathPrefix: req.Msg.GetPathPrefix(), Limit: int(req.Msg.GetLimit()), Floor: req.Msg.GetFloor(),
	})
	code, err := answerSearch(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.FindNearestChunksResponse{Error: code}), err
	}
	matches := make([]*v1.ChunkMatch, len(found))
	for i, one := range found {
		matches[i] = &v1.ChunkMatch{ChunkId: string(one.ChunkID), Score: one.Score}
	}
	return connect.NewResponse(&v1.FindNearestChunksResponse{Matches: matches}), nil
}

func writeSearchResults(found []domain.SearchResult) ([]*v1.SearchResult, error) {
	results := make([]*v1.SearchResult, len(found))
	for i, one := range found {
		end := one.Start + one.Length
		if one.Start < 0 || one.Length < 0 || end > math.MaxInt32 || one.MatchLine < 0 || one.MatchLine > math.MaxInt32 {
			return nil, connect.NewError(connect.CodeOutOfRange, fmt.Errorf("the passage of %s at %d+%d, line %d, exceeds the 32-bit range", one.Path, one.Start, one.Length, one.MatchLine))
		}
		results[i] = &v1.SearchResult{
			Target: searchwire.WriteTarget(one.Path, one.Author, one.WrittenAt), Title: one.Title,
			Path: one.Path, Text: one.Text, PlaceLabel: one.PlaceLabel,
			ByteRange: &v1.Range{Start: checkedint.ClampInt32(one.Start), End: checkedint.ClampInt32(end)},
			MatchLine: int32(one.MatchLine),
			Selector:  string(one.Selector),
		}
		if results[i].GetTarget() != nil {
			results[i].Path = ""
		}
	}
	return results, nil
}

func (e *searchEndpoint) GetSearchFloor(
	ctx context.Context, req *connect.Request[v1.GetSearchFloorRequest],
) (*connect.Response[v1.GetSearchFloorResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getRefusal(); code != 0 {
		return connect.NewResponse(&v1.GetSearchFloorResponse{Error: code}), nil
	}
	found, err := call.search.GetSearchFloor(ctx, call.vault, req.Msg.GetRecipe())
	code, err := answerSearch(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.GetSearchFloorResponse{Error: code}), err
	}
	return connect.NewResponse(&v1.GetSearchFloorResponse{
		Floor:        found.Floor,
		Source:       writeFloorSource(found.Source),
		StoredFloor:  found.Stored,
		HintFloor:    found.Hint,
		DefaultFloor: found.Default,
	}), nil
}

func (e *searchEndpoint) SetSearchFloor(
	ctx context.Context, req *connect.Request[v1.SetSearchFloorRequest],
) (*connect.Response[v1.SetSearchFloorResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getRefusal(); code != 0 {
		return connect.NewResponse(&v1.SetSearchFloorResponse{Error: code}), nil
	}
	code, err := answerSearch(ctx, call.search.SetSearchFloor(ctx, call.vault, req.Msg.GetRecipe(), req.Msg.GetFloor()))
	return connect.NewResponse(&v1.SetSearchFloorResponse{Error: code}), err
}

func writeFloorSource(source plugin.FloorSource) v1.SearchFloorSource {
	switch source {
	case plugin.FloorStored:
		return v1.SearchFloorSource_SEARCH_FLOOR_SOURCE_STORED
	case plugin.FloorModelHint:
		return v1.SearchFloorSource_SEARCH_FLOOR_SOURCE_MODEL_HINT
	case plugin.FloorDefault:
		return v1.SearchFloorSource_SEARCH_FLOOR_SOURCE_DEFAULT
	}
	return v1.SearchFloorSource_SEARCH_FLOOR_SOURCE_UNSPECIFIED
}

func readSearchResultQuery(msg *v1.SearchTextRequest) (plugin.SearchResultQuery, error) {
	if filter := msg.GetCollectionFilter(); filter.GetBeforeRunId() != "" &&
		(filter.GetOnlyGroupId() == "" || len(msg.GetKinds()) != 1) {
		return plugin.SearchResultQuery{}, connect.NewError(connect.CodeInvalidArgument, plugin.ErrInvalidQuery)
	}
	names := slices.Clone(msg.GetKinds())
	for i, kind := range names {
		if kind == "collection" {
			names[i] = string(domain.KindPlugin)
		}
	}
	kinds, err := readKinds(names)
	if err != nil {
		return plugin.SearchResultQuery{}, err
	}
	scope, err := searchwire.ReadScope(names, msg.GetCollectionFilter())
	if err != nil {
		return plugin.SearchResultQuery{}, err
	}
	if slices.Contains(kinds, domain.KindPlugin) && scope.Prefix == "" {
		return plugin.SearchResultQuery{}, connect.NewError(connect.CodeInvalidArgument, plugin.ErrInvalidQuery)
	}
	return plugin.SearchResultQuery{
		PluginPrefix: scope.Prefix, ExcludePrefix: scope.ExcludePrefix,
		Query: msg.GetQuery(), Limit: int(msg.GetLimit()), ResultsPerSource: int(msg.GetResultsPerSource()),
		Kinds: kinds, PathPrefix: msg.GetPathPrefix(),
	}, nil
}
