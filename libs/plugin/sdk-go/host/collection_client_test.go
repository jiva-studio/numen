package host_test

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type collectionHost struct {
	numenv1connect.UnimplementedHostCollectionServiceHandler
}

func (collectionHost) PublishCollectionSource(_ context.Context, req *connect.Request[v1.PublishCollectionSourceRequest]) (*connect.Response[v1.PublishCollectionSourceResponse], error) {
	switch req.Msg.GetGeneration() {
	case 1:
		return connect.NewResponse(&v1.PublishCollectionSourceResponse{Error: v1.ErrorCode_ERROR_CODE_CONFLICT}), nil
	case 2:
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("endpoint unavailable"))
	default:
		return connect.NewResponse(&v1.PublishCollectionSourceResponse{}), nil
	}
}

func TestPublicationConflictIsAnApplicationError(t *testing.T) {
	_, handler := numenv1connect.NewHostCollectionServiceHandler(collectionHost{})
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	client := host.NewCollectionClient(hostcall.Endpoint{BaseURL: server.URL, Token: "tok"}, "texts")
	source := host.CollectionSource{Generation: 1}
	if err := client.Publish(t.Context(), "writing", source); !errors.Is(err, host.ErrCollectionChanged) {
		t.Fatalf("conflict: %v", err)
	}
	source.Generation = 2
	if err := client.Publish(t.Context(), "writing", source); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("transport failure: %v", err)
	}
	source.Generation = 3
	if err := client.Publish(t.Context(), "writing", source); err != nil {
		t.Fatalf("publication: %v", err)
	}
}
