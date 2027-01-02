package hostendpoint

import (
	"context"
	"errors"
	"net/http"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/convert"
	searchqueryusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
)

// searchRunEndpoint answers HostSearchRunService for the plugins that call the host.
type searchRunEndpoint struct {
	searchEndpoint
}

var _ numenv1connect.HostSearchRunServiceHandler = (*searchRunEndpoint)(nil)

func (c searchCall) getRunErrorCode(needsVault bool) v1.ErrorCode {
	if c.search == nil || c.search.Runs == nil {
		return v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE
	}
	if needsVault && !c.hasVault {
		return v1.ErrorCode_ERROR_CODE_NO_VAULT
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED
}

func (e *searchRunEndpoint) beginRun(header http.Header) (searchCall, v1.ErrorCode, error) {
	call, err := e.beginUnscoped(header)
	return call, call.getRunErrorCode(false), err
}

func answerRun(ctx context.Context, err error) (v1.ErrorCode, error) {
	if err == nil {
		return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return 0, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	switch {
	case errors.Is(err, searchrun.ErrNotFound):
		return v1.ErrorCode_ERROR_CODE_NOT_FOUND, nil
	case errors.Is(err, searchrun.ErrTooManySearches):
		return v1.ErrorCode_ERROR_CODE_LIMIT_EXCEEDED, nil
	case errors.Is(err, searchrun.ErrInvalidPageToken):
		return v1.ErrorCode_ERROR_CODE_INVALID, nil
	}
	return 0, connect.NewError(connect.CodeInternal, err)
}

func (e *searchRunEndpoint) StartSearch(
	ctx context.Context, req *connect.Request[v1.StartSearchRequest],
) (*connect.Response[v1.StartSearchResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getRunErrorCode(true); code != 0 {
		return connect.NewResponse(&v1.StartSearchResponse{Error: code}), nil
	}
	id, err := call.search.Runs.Start.Execute(ctx, searchrun.Start{
		Owner: call.pluginID, Vault: call.vault, Query: req.Msg.GetQuery(),
		Priority: convert.ConvertPriorityFromWire(req.Msg.GetPriority()), IsBackground: req.Msg.GetIsBackground(),
	})
	code, err := answerRun(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.StartSearchResponse{Error: code}), err
	}
	return connect.NewResponse(&v1.StartSearchResponse{Id: string(id)}), nil
}

func (e *searchRunEndpoint) GetSearch(
	ctx context.Context, req *connect.Request[v1.GetSearchRequest],
) (*connect.Response[v1.GetSearchResponse], error) {
	call, code, err := e.beginRun(req.Header())
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.GetSearchResponse{Error: code}), err
	}
	page, err := call.search.Runs.Get.Execute(ctx, searchqueryusecase.Read{
		Owner: call.pluginID, ID: searchrun.ID(req.Msg.GetId()), Wait: time.Duration(max(req.Msg.GetWaitMs(), 0)) * time.Millisecond,
		PageSize: int(req.Msg.GetPageSize()), PageToken: req.Msg.GetPageToken(),
	})
	code, err = answerRun(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.GetSearchResponse{Error: code}), err
	}
	state, err := writeSearchState(page)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&v1.GetSearchResponse{Search: state}), nil
}

func (e *searchRunEndpoint) DeleteSearch(
	ctx context.Context, req *connect.Request[v1.DeleteSearchRequest],
) (*connect.Response[v1.DeleteSearchResponse], error) {
	call, code, err := e.beginRun(req.Header())
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.DeleteSearchResponse{Error: code}), err
	}
	code, err = answerRun(ctx, call.search.Runs.Remove.Execute(ctx, call.pluginID, searchrun.ID(req.Msg.GetId())))
	return connect.NewResponse(&v1.DeleteSearchResponse{Error: code}), err
}

func (e *searchRunEndpoint) CheckSearchQuery(
	ctx context.Context, req *connect.Request[v1.CheckSearchQueryRequest],
) (*connect.Response[v1.CheckSearchQueryResponse], error) {
	call, code, err := e.beginRun(req.Header())
	if err != nil || code != 0 || call.search.Runs.Check == nil {
		return connect.NewResponse(&v1.CheckSearchQueryResponse{Error: v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE}), err
	}
	problems, err := call.search.Runs.Check.Execute(ctx, req.Msg.GetQuery())
	code, err = answerRun(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.CheckSearchQueryResponse{Error: code}), err
	}
	return connect.NewResponse(&v1.CheckSearchQueryResponse{Errors: writeSearchProblems(problems)}), nil
}

func (e *searchRunEndpoint) ListSearchFunctions(
	_ context.Context, req *connect.Request[v1.ListSearchFunctionsRequest],
) (*connect.Response[v1.ListSearchFunctionsResponse], error) {
	call, code, err := e.beginRun(req.Header())
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.ListSearchFunctionsResponse{Error: code}), err
	}
	catalog, revision := call.search.Runs.Functions.Execute()
	return connect.NewResponse(&v1.ListSearchFunctionsResponse{Functions: writeSearchFunctions(catalog), Revision: revision}), nil
}

func (e *searchRunEndpoint) GetRerankingRevision(
	ctx context.Context, req *connect.Request[v1.GetRerankingRevisionRequest],
) (*connect.Response[v1.GetRerankingRevisionResponse], error) {
	call, code, err := e.beginRun(req.Header())
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.GetRerankingRevisionResponse{Error: code}), err
	}
	revision, err := call.search.Runs.Reranking.Execute()
	code, err = answerRun(ctx, err)
	return connect.NewResponse(&v1.GetRerankingRevisionResponse{Error: code, Revision: revision}), err
}
