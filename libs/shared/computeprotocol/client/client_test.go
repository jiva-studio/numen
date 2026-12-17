package client_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/computeprotocol"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/computetest"
	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1/computev1connect"
)

const token = "session-of-the-compute-plugin"

func TestTheClientEmbedsTheTextsWithTheVersionAndTheBearer(t *testing.T) {
	server := computetest.NewServer(t, token)

	response, err := client.NewClient(server.URL, http.DefaultClient).EmbedTexts(t.Context(), token, &computev1.EmbedTextsRequest{
		RequestId: "index-3", Texts: []string{"passage: tide tables", "passage: lunar phases"}, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_PASSAGE,
	})

	if err != nil {
		t.Fatalf("EmbedTexts: %v", err)
	}
	if len(response.GetVectors()) != 2 || response.GetModel() != computetest.Model {
		t.Errorf("response has %d vectors of %q, want 2 of %q", len(response.GetVectors()), response.GetModel(), computetest.Model)
	}
}

func TestAnotherBearerIsErrUnauthenticated(t *testing.T) {
	server := computetest.NewServer(t, token)

	_, err := client.NewClient(server.URL, http.DefaultClient).EmbedTexts(t.Context(), "ended-session", &computev1.EmbedTextsRequest{
		Texts: []string{"query: tides"}, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_QUERY,
	})

	if !errors.Is(err, client.ErrUnauthenticated) {
		t.Errorf("err = %v, want ErrUnauthenticated", err)
	}
}

func TestACallOverTheLimitIsALimitReachedErrorUntilTheEndOfThePeriod(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetLimit(computev1.Metric_METRIC_SEARCH_QUERIES, 0)

	_, err := client.NewClient(server.URL, http.DefaultClient).EmbedTexts(t.Context(), token, &computev1.EmbedTextsRequest{
		Texts: []string{"query: tides"}, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_QUERY,
	})

	limit, isLimit := errors.AsType[*client.LimitReachedError](err)
	if !isLimit {
		t.Fatalf("err = %v, want a LimitReachedError", err)
	}
	if limit.Metric != computev1.Metric_METRIC_SEARCH_QUERIES || !limit.Until.Equal(time.Unix(computetest.PeriodEnd, 0)) {
		t.Errorf("limit = %+v, want the search queries until the end of the period", limit)
	}
}

func TestAServerOfAnotherVersionIsErrUpdateRequired(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(computev1connect.NewEmbeddingServiceHandler(computev1connect.UnimplementedEmbeddingServiceHandler{},
		connect.WithInterceptors(computeprotocol.NewVersionHandlerInterceptor(computeprotocol.Version+1))))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	_, err := client.NewClient(server.URL, http.DefaultClient).EmbedTexts(t.Context(), token, &computev1.EmbedTextsRequest{
		Texts: []string{"query: tides"}, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_QUERY,
	})

	if !errors.Is(err, client.ErrUpdateRequired) {
		t.Errorf("err = %v, want ErrUpdateRequired", err)
	}
}

func TestAClosedServerIsErrUnreachable(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	address := server.URL
	server.Close()

	_, err := client.NewClient(address, http.DefaultClient).EmbedTexts(t.Context(), token, &computev1.EmbedTextsRequest{
		Texts: []string{"query: tides"}, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_QUERY,
	})

	if !errors.Is(err, client.ErrUnreachable) {
		t.Errorf("err = %v, want ErrUnreachable", err)
	}
}
