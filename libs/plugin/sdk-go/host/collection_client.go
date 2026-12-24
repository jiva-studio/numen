package host

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

var ErrCollectionChanged = errors.New("collection generation or source revision changed")

type CollectionSource struct {
	ID           string
	Kind         string
	Generation   uint64
	Revision     uint64
	BaseRevision uint64
	Passages     []CollectionPassage
}

type CollectionPassage struct {
	Selector string
	GroupID  string
	Ordinal  int
	Start    int64
	Author   string
	At       time.Time
	Text     string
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
	return res.Msg.GetGeneration(), nil
}

func (c *CollectionClient) Publish(ctx context.Context, vault domain.VaultID, source CollectionSource) error {
	passages := make([]*v1.PublishedPassage, len(source.Passages))
	for i, p := range source.Passages {
		passages[i] = &v1.PublishedPassage{
			Selector: p.Selector, GroupId: p.GroupID, Ordinal: int64(p.Ordinal), Start: p.Start,
			Author: p.Author, WrittenAt: p.At.UnixNano(), Text: p.Text,
		}
	}
	req := connect.NewRequest(&v1.PublishCollectionSourceRequest{
		Collection: c.collection, SourceId: source.ID, Kind: source.Kind, Generation: source.Generation,
		Revision: source.Revision, BaseRevision: source.BaseRevision, Passages: passages,
	})
	req.Header().Set(vaultHeader, string(vault))
	_, err := c.rpc.PublishCollectionSource(ctx, req)
	if connect.CodeOf(err) == connect.CodeFailedPrecondition {
		return ErrCollectionChanged
	}
	if err != nil {
		return readSearchCallError(err)
	}
	return nil
}
