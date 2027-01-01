package hostendpoint

import (
	"context"
	"errors"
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

func (c searchCall) getRunErrorCode() v1.ErrorCode {
	if code := c.getUnscopedRunErrorCode(); code != v1.ErrorCode_ERROR_CODE_UNSPECIFIED {
		return code
	}
	return c.getRefusal()
}

func (c searchCall) getUnscopedRunErrorCode() v1.ErrorCode {
	if c.search == nil || c.search.Runs == nil {
		return v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE
	}
	return v1.ErrorCode_ERROR_CODE_UNSPECIFIED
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
	if code := call.getRunErrorCode(); code != 0 {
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
	call, err := e.beginUnscoped(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getUnscopedRunErrorCode(); code != 0 {
		return connect.NewResponse(&v1.GetSearchResponse{Error: code}), nil
	}
	page, err := call.search.Runs.Get.Execute(ctx, searchqueryusecase.Read{
		Owner: call.pluginID, ID: searchrun.ID(req.Msg.GetId()), Wait: time.Duration(max(req.Msg.GetWaitMs(), 0)) * time.Millisecond,
		PageSize: int(req.Msg.GetPageSize()), PageToken: req.Msg.GetPageToken(),
	})
	code, err := answerRun(ctx, err)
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
	call, err := e.beginUnscoped(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getUnscopedRunErrorCode(); code != 0 {
		return connect.NewResponse(&v1.DeleteSearchResponse{Error: code}), nil
	}
	code, err := answerRun(ctx, call.search.Runs.Remove.Execute(ctx, call.pluginID, searchrun.ID(req.Msg.GetId())))
	return connect.NewResponse(&v1.DeleteSearchResponse{Error: code}), err
}

func (e *searchRunEndpoint) CheckSearchQuery(
	ctx context.Context, req *connect.Request[v1.CheckSearchQueryRequest],
) (*connect.Response[v1.CheckSearchQueryResponse], error) {
	call, err := e.beginUnscoped(req.Header())
	if err != nil {
		return nil, err
	}
	if call.getUnscopedRunErrorCode() != 0 || call.search.Runs.Check == nil {
		return connect.NewResponse(&v1.CheckSearchQueryResponse{Error: v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE}), nil
	}
	problems, err := call.search.Runs.Check.Execute(ctx, req.Msg.GetQuery())
	code, err := answerRun(ctx, err)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.CheckSearchQueryResponse{Error: code}), err
	}
	return connect.NewResponse(&v1.CheckSearchQueryResponse{Errors: writeSearchProblems(problems)}), nil
}

func (e *searchRunEndpoint) ListSearchFunctions(
	_ context.Context, req *connect.Request[v1.ListSearchFunctionsRequest],
) (*connect.Response[v1.ListSearchFunctionsResponse], error) {
	call, err := e.beginUnscoped(req.Header())
	if err != nil {
		return nil, err
	}
	if code := call.getUnscopedRunErrorCode(); code != 0 {
		return connect.NewResponse(&v1.ListSearchFunctionsResponse{Error: code}), nil
	}
	catalog, revision := call.search.Runs.Functions.Execute()
	return connect.NewResponse(&v1.ListSearchFunctionsResponse{Functions: writeSearchFunctions(catalog), Revision: revision}), nil
}
