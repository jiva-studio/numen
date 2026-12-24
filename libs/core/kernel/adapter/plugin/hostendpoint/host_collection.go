package hostendpoint

import (
	"context"
	"errors"
	"math"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

type CollectionWriter interface {
	SetCollectionEnabled(context.Context, domain.VaultID, string, string, bool) (int64, error)
	PublishCollectionSource(context.Context, domain.VaultID, string, plugin.CollectionSource) error
}

type collectionEndpoint struct {
	searchEndpoint
}

func (e *collectionEndpoint) authorize(header http.Header, collection string) (searchCall, error) {
	if header.Get(vault.Header) == "" {
		return searchCall{}, connect.NewError(connect.CodeInvalidArgument, plugin.ErrNoVault)
	}
	call, err := e.begin(header)
	if err != nil {
		return searchCall{}, err
	}
	manifests := e.endpoint.callers.Manifests
	if manifests == nil || !manifests.HasCapability(call.pluginID, "search.collection") || collection == "" {
		return searchCall{}, connect.NewError(connect.CodePermissionDenied, errors.New("collection is not owned by this plugin"))
	}
	if call.getRefusal() != 0 || call.search.Collections == nil {
		return searchCall{}, connect.NewError(connect.CodeUnavailable, plugin.ErrNoSearchSource)
	}
	if string(call.vault.ID) != header.Get(vault.Header) {
		return searchCall{}, connect.NewError(connect.CodePermissionDenied, plugin.ErrPermissionDenied)
	}
	return call, nil
}

func (e *collectionEndpoint) SetCollectionEnabled(ctx context.Context, req *connect.Request[v1.SetCollectionEnabledRequest]) (*connect.Response[v1.SetCollectionEnabledResponse], error) {
	call, err := e.authorize(req.Header(), req.Msg.GetCollection())
	if err != nil {
		return nil, err
	}
	generation, err := call.search.Collections.SetCollectionEnabled(ctx, call.vault.ID, call.pluginID, req.Msg.GetCollection(), req.Msg.GetEnabled())
	if err != nil {
		return nil, getCollectionError(err)
	}
	return connect.NewResponse(&v1.SetCollectionEnabledResponse{Generation: checkedint.ClampInt64ToUint64(generation)}), nil
}

func (e *collectionEndpoint) PublishCollectionSource(ctx context.Context, req *connect.Request[v1.PublishCollectionSourceRequest]) (*connect.Response[v1.PublishCollectionSourceResponse], error) {
	call, err := e.authorize(req.Header(), req.Msg.GetCollection())
	if err != nil {
		return nil, err
	}
	source, err := readCollectionSource(req.Msg)
	if err != nil {
		return nil, err
	}
	if err := call.search.Collections.PublishCollectionSource(ctx, call.vault.ID, call.pluginID, source); err != nil {
		return nil, getCollectionError(err)
	}
	if call.search.WakeCollections != nil {
		call.search.WakeCollections(call.vault.ID)
	}
	return connect.NewResponse(&v1.PublishCollectionSourceResponse{}), nil
}

func readCollectionSource(msg *v1.PublishCollectionSourceRequest) (plugin.CollectionSource, error) {
	if msg.GetGeneration() > math.MaxInt64 || msg.GetRevision() > math.MaxInt64 || msg.GetBaseRevision() > math.MaxInt64 {
		return plugin.CollectionSource{}, connect.NewError(connect.CodeInvalidArgument, plugin.ErrInvalidQuery)
	}
	passages := make([]plugin.CollectionPassage, len(msg.GetPassages()))
	for i, p := range msg.GetPassages() {
		if p.GetOrdinal() < -1 || p.GetOrdinal() > math.MaxInt32 {
			return plugin.CollectionSource{}, connect.NewError(connect.CodeInvalidArgument, plugin.ErrInvalidQuery)
		}
		passages[i] = plugin.CollectionPassage{
			Selector: p.GetSelector(), Start: p.GetStart(), Author: p.GetAuthor(),
			At: time.Unix(0, p.GetWrittenAt()).UTC(), Text: p.GetText(), GroupID: p.GetGroupId(), Ordinal: int(p.GetOrdinal()),
		}
	}
	return plugin.CollectionSource{
		Collection: msg.GetCollection(), Generation: checkedint.ClampUint64ToInt64(msg.GetGeneration()), ID: msg.GetSourceId(), Kind: msg.GetKind(),
		Revision: checkedint.ClampUint64ToInt64(msg.GetRevision()), BaseRevision: checkedint.ClampUint64ToInt64(msg.GetBaseRevision()), Passages: passages,
	}, nil
}

func getCollectionError(err error) error {
	switch {
	case errors.Is(err, plugin.ErrInvalidQuery):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, plugin.ErrCollectionChanged):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, err)
	default:
		return connect.NewError(connect.CodeInternal, err)
	}
}
