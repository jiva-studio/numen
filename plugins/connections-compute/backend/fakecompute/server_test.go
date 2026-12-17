package fakecompute_test

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/fakecompute"
)

const token = "session-of-the-compute-plugin"

type answer struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Model string `json:"model"`
}

func post(t *testing.T, server *fakecompute.Server, bearer string, request fakecompute.EmbedRequest) (int, http.Header, answer) {
	t.Helper()
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+fakecompute.EmbeddingsPath, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	var got answer
	if response.StatusCode == http.StatusOK {
		if err := json.NewDecoder(response.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
	}
	return response.StatusCode, response.Header, got
}

func TestTheServerAnswersAUnitVectorForEachTextInOrder(t *testing.T) {
	server := fakecompute.NewServer(t, token)
	server.SetModel("multilingual-reader", 70)

	status, _, got := post(t, server, token, fakecompute.EmbedRequest{Model: "multilingual-reader", Input: []string{"passage: Garden", "passage: Lecture", "passage: Garden"}})

	if status != http.StatusOK || got.Model != "multilingual-reader" || len(got.Data) != 3 {
		t.Fatalf("status %d, model %q, %d vectors", status, got.Model, len(got.Data))
	}
	for i, one := range got.Data {
		var norm float64
		for _, value := range one.Embedding {
			norm += float64(value) * float64(value)
		}
		if one.Index != i || len(one.Embedding) != 70 || math.Abs(norm-1) > 1e-5 {
			t.Errorf("vector %d: index %d, %d values, squared length %f", i, one.Index, len(one.Embedding), norm)
		}
	}
	if !slices.Equal(got.Data[0].Embedding, got.Data[2].Embedding) || slices.Equal(got.Data[0].Embedding, got.Data[1].Embedding) {
		t.Error("equal texts must have equal vectors and different texts different ones")
	}
}

func TestTheServerRefusesAnotherBearerAndKeepsNothing(t *testing.T) {
	server := fakecompute.NewServer(t, token)

	status, _, _ := post(t, server, "ended-session", fakecompute.EmbedRequest{Model: fakecompute.Model, Input: []string{"query: tide"}})

	if status != http.StatusUnauthorized || len(server.ListEmbedRequests()) != 0 {
		t.Errorf("status %d with %d kept requests, want 401 and none", status, len(server.ListEmbedRequests()))
	}
}

func TestACallOverTheLimitIsTooManyRequestsUntilTheEndOfTheLimit(t *testing.T) {
	server := fakecompute.NewServer(t, token)
	server.SetTokenLimit(2)

	status, header, _ := post(t, server, token, fakecompute.EmbedRequest{Model: fakecompute.Model, Input: []string{"query: garden beds in spring"}})

	until, err := http.ParseTime(header.Get("Retry-After"))
	if status != http.StatusTooManyRequests || err != nil || !until.Equal(time.Unix(fakecompute.LimitEnd, 0)) {
		t.Errorf("status %d, Retry-After %q, want 429 until the end of the limit", status, header.Get("Retry-After"))
	}
}
