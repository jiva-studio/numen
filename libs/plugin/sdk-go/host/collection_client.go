package host

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

var ErrCollectionChanged = errors.New("collection generation or source revision changed")

type CollectionSource struct {
	ID             string
	GroupID        string
	Kind           string
	Generation     uint64
	Revision       uint64
	TextHash       string
	Name           string
	IsGroupDeleted bool
	Ordinal        int
	RunID          string
}

// CollectionClient publishes only to the authenticated plugin's own collection.
type CollectionClient struct {
	rpc        numenv1connect.HostCollectionServiceClient
	collection string
}

func NewCollectionClient(endpoint hostcall.Endpoint, collection string) *CollectionClient {
	return &CollectionClient{
		rpc:        numenv1connect.NewHostCollectionServiceClient(transport.GetHTTPClient(), endpoint.BaseURL, transport.BuildOptions(endpoint)...),
		collection: collection,
	}
}

func (c *CollectionClient) SetEnabled(ctx context.Context, vault domain.VaultID, enabled bool) (uint64, error) {
	req := connect.NewRequest(&v1.SetCollectionEnabledRequest{Collection: c.collection, Enabled: enabled})
	req.Header().Set(vaultHeader, string(vault))
	res, err := c.rpc.SetCollectionEnabled(ctx, req)
	if err != nil {
		return 0, readSearchCallError(err)
	}
	if err := fail(res.Msg.GetError()); err != nil {
		return 0, err
	}
	return res.Msg.GetGeneration(), nil
}

func (c *CollectionClient) Publish(ctx context.Context, vault domain.VaultID, source CollectionSource) error {
	req := connect.NewRequest(&v1.PublishCollectionSourceRequest{
		Collection: c.collection, SourceId: source.ID, GroupId: source.GroupID, Kind: source.Kind,
		Generation: source.Generation, Revision: source.Revision, TextHash: source.TextHash,
		Name: source.Name, DeleteGroup: source.IsGroupDeleted, Ordinal: int64(source.Ordinal), RunId: source.RunID,
	})
	req.Header().Set(vaultHeader, string(vault))
	res, err := c.rpc.PublishCollectionSource(ctx, req)
	if err != nil {
		return readSearchCallError(err)
	}
	if res.Msg.GetError() == v1.ErrorCode_ERROR_CODE_CONFLICT {
		return ErrCollectionChanged
	}
	return fail(res.Msg.GetError())
}
