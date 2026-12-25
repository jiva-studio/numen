package hostendpoint

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/pluginindex"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type collectionEndpoint struct {
	endpoint *Endpoint
}

var _ numenv1connect.HostCollectionServiceHandler = (*collectionEndpoint)(nil)

type collectionCall struct {
	owner   string
	vault   domain.Vault
	sources *pluginindex.PluginSources
}

func (e *collectionEndpoint) begin(header http.Header) (collectionCall, error) {
	owner, err := e.endpoint.Authenticate(header.Get("Authorization"))
	if err != nil {
		return collectionCall{}, err
	}
	manifests := e.endpoint.callers.Manifests
	if manifests == nil || !manifests.IsCollectionProvider(owner) {
		return collectionCall{}, connect.NewError(connect.CodePermissionDenied, errProcedureRefused)
	}
	if header.Get(vault.Header) == "" {
		return collectionCall{}, connect.NewError(connect.CodeInvalidArgument, errors.New("a collection requires a vault"))
	}
	access, err := e.endpoint.getVault(header)
	if err != nil {
		return collectionCall{}, err
	}
	sources := e.endpoint.callers.Lent.GetPluginSources()
	if access == nil || sources == nil {
		return collectionCall{}, connect.NewError(connect.CodeUnavailable, source.ErrPluginSourceUnavailable)
	}
	v, ok := access.Switch.GetVault()
	if !ok || string(v.ID) != header.Get(vault.Header) {
		return collectionCall{}, connect.NewError(connect.CodeNotFound, source.ErrPluginSourceUnavailable)
	}
	return collectionCall{owner: owner, vault: v, sources: sources}, nil
}

func (e *collectionEndpoint) SetCollectionEnabled(ctx context.Context, req *connect.Request[v1.SetCollectionEnabledRequest]) (*connect.Response[v1.SetCollectionEnabledResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	generation, err := call.sources.SetEnabled(ctx, call.vault, call.owner, req.Msg.GetCollection(), req.Msg.GetEnabled())
	code, err := answerCollection(ctx, err, v1.ErrorCode_ERROR_CODE_INVALID)
	if err != nil || code != 0 {
		return connect.NewResponse(&v1.SetCollectionEnabledResponse{Error: code}), err
	}
	return connect.NewResponse(&v1.SetCollectionEnabledResponse{Generation: generation}), nil
}

func (e *collectionEndpoint) PublishCollectionSource(ctx context.Context, req *connect.Request[v1.PublishCollectionSourceRequest]) (*connect.Response[v1.PublishCollectionSourceResponse], error) {
	call, err := e.begin(req.Header())
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	key := source.PluginKey{Owner: call.owner, Collection: msg.GetCollection(), GroupID: msg.GetGroupId(), SourceID: msg.GetSourceId()}
	update := pluginindex.PluginPublication{Key: key, Generation: msg.GetGeneration(), Revision: msg.GetRevision(),
		Hash: msg.GetTextHash(), Name: msg.GetName(), IsDeleted: msg.GetDeleteGroup(), RunID: msg.GetRunId()}
	code, err := answerCollection(ctx, call.sources.Publish(ctx, call.vault, update), v1.ErrorCode_ERROR_CODE_CONFLICT)
	return connect.NewResponse(&v1.PublishCollectionSourceResponse{Error: code}), err
}

func answerCollection(ctx context.Context, err error, code v1.ErrorCode) (v1.ErrorCode, error) {
	if err == nil {
		return v1.ErrorCode_ERROR_CODE_UNSPECIFIED, nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return 0, connect.NewError(connect.CodeCanceled, ctxErr)
	}
	if errors.Is(err, source.ErrPluginSourceUnavailable) {
		return code, nil
	}
	return 0, connect.NewError(connect.CodeInternal, err)
}
