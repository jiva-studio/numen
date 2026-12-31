package client

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

type failingWatchClient struct {
	requestContext context.Context
}

func (c *failingWatchClient) WatchChanges(ctx context.Context, _ *connect.Request[syncv1.WatchChangesRequest]) (*connect.ServerStreamForClient[syncv1.WatchChangesResponse], error) {
	c.requestContext = ctx
	return nil, connect.NewError(connect.CodeUnavailable, errors.New("service unavailable"))
}

func TestWatchChangesCancelsTheRequestWhenOpeningFails(t *testing.T) {
	t.Parallel()
	rpc := &failingWatchClient{}
	client := WatchClient{rpc: rpc}
	stream, err := client.WatchChanges(t.Context())
	if stream != nil || !errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Fatalf("WatchChanges = (%v, %v), want the unreachable error", stream, err)
	}
	if rpc.requestContext == nil || !errors.Is(rpc.requestContext.Err(), context.Canceled) {
		t.Error("the failed request must be canceled before WatchChanges returns")
	}
	if t.Context().Err() != nil {
		t.Error("the caller's context must stay active")
	}
}
