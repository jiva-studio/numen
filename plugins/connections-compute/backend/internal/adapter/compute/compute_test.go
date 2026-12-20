package compute_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/compute"
)

const token = "session-1"

func newServer(t *testing.T) (*compute.Server, *fakecompute.Server) {
	t.Helper()
	server, fake, _ := newServerAndAddress(t)
	return server, fake
}

func newServerAndAddress(t *testing.T) (*compute.Server, *fakecompute.Server, string) {
	t.Helper()
	fake := fakecompute.New(token)
	listener := httptest.NewServer(fake)
	t.Cleanup(listener.Close)
	return compute.New(func() string { return listener.URL }, http.DefaultClient), fake, listener.URL
}

func TestEmbedTextsSendsTheModelAndTheTextsAndReturnsTheVectorsInOrder(t *testing.T) {
	server, fake, address := newServerAndAddress(t)

	vectors, err := server.EmbedTexts(t.Context(), address, token, embedding.Batch{Model: fakecompute.Model, Texts: []string{"query: tide", "query: moon"}})

	if err != nil || vectors.Model != fakecompute.Model || len(vectors.Vectors) != 2 || len(vectors.Vectors[0]) != fakecompute.Dimensions {
		t.Fatalf("vectors = %+v, %v", vectors, err)
	}
	if slices.Equal(vectors.Vectors[0], vectors.Vectors[1]) {
		t.Error("two texts got one vector")
	}
	sent := fake.ListEmbedRequests()
	if len(sent) != 1 || sent[0].Model != fakecompute.Model || !slices.Equal(sent[0].Input, []string{"query: tide", "query: moon"}) {
		t.Errorf("the server got %+v", sent)
	}
}

func TestEmbedTextsReturnsErrUnauthenticatedAndLimitReachedError(t *testing.T) {
	server, fake, address := newServerAndAddress(t)
	fake.SetTokenLimit(0)
	batch := embedding.Batch{Model: fakecompute.Model, Texts: []string{"passage: tide"}}

	_, refused := server.EmbedTexts(t.Context(), address, "ended-session", batch)
	_, overLimit := server.EmbedTexts(t.Context(), address, token, batch)

	if !errors.Is(refused, session.ErrUnauthenticated) {
		t.Errorf("another token gave %v, want ErrUnauthenticated", refused)
	}
	limit, isLimit := errors.AsType[session.LimitReachedError](overLimit)
	if !isLimit || !limit.Until.Equal(time.Unix(fakecompute.LimitEnd, 0)) {
		t.Errorf("a call over the limit gave %v, want a LimitReachedError until the end of the limit", overLimit)
	}
}

func TestEmbedTextsReturnsErrUnreachableForAFailureOrA429WithoutResetAt(t *testing.T) {
	rateLimited := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(rateLimited.Close)
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	t.Cleanup(failing.Close)
	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()

	for _, address := range []string{failing.URL, closed.URL, rateLimited.URL} {
		server := compute.New(func() string { return address }, http.DefaultClient)

		_, err := server.EmbedTexts(t.Context(), address, token, embedding.Batch{Model: fakecompute.Model, Texts: []string{"passage: tide"}})

		if !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s gave %v, want ErrUnreachable", address, err)
		}
	}
}

func TestAnAnswerWithoutAVectorForEachTextIsRefused(t *testing.T) {
	for _, body := range []string{
		`{"data":[{"index":0,"embedding":[1]}]}`,
		`{"data":[{"index":0,"embedding":[1]},{"index":0,"embedding":[2]}]}`,
		`{"data":[{"index":2,"embedding":[1]},{"index":0,"embedding":[2]}]}`,
		`{"data":[{"index":0,"embedding":[]},{"index":1,"embedding":[2]}]}`,
		`not json`,
	} {
		answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if _, err := w.Write([]byte(body)); err != nil {
				t.Error(err)
			}
		}))
		server := compute.New(func() string { return answering.URL }, http.DefaultClient)

		vectors, err := server.EmbedTexts(t.Context(), answering.URL, token, embedding.Batch{Model: fakecompute.Model, Texts: []string{"a", "b"}})
		answering.Close()

		if err == nil {
			t.Errorf("%s gave %+v, want an error", body, vectors)
		}
	}
}

func TestTheVectorsFollowTheIndexOfTheAnswer(t *testing.T) {
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := w.Write([]byte(`{"model":"m","data":[{"index":1,"embedding":[2]},{"index":0,"embedding":[1]}]}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)
	server := compute.New(func() string { return answering.URL }, http.DefaultClient)

	vectors, err := server.EmbedTexts(t.Context(), answering.URL, token, embedding.Batch{Model: "m", Texts: []string{"a", "b"}})

	if err != nil || vectors.Vectors[0][0] != 1 || vectors.Vectors[1][0] != 2 {
		t.Errorf("vectors = %+v, %v, want them in the order of the index", vectors, err)
	}
}

func TestAnAddressInClearTextToAnotherHostSendsNothing(t *testing.T) {
	for _, address := range []string{"http://compute.example.org", "", "ftp://localhost"} {
		server := compute.New(func() string { return address }, http.DefaultClient)

		_, err := server.EmbedTexts(t.Context(), address, token, embedding.Batch{Model: fakecompute.Model, Texts: []string{"passage: tide"}})

		if !errors.Is(err, session.ErrInsecureAddress) {
			t.Errorf("%q gave %v, want ErrInsecureAddress", address, err)
		}
	}
}
