package fakecompute_test

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

const token = "session-of-the-compute-plugin"

type answer struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Model   string    `json:"model"`
	ResetAt time.Time `json:"reset_at"`
}

func post(t *testing.T, server *fakecompute.Server, request fakecompute.EmbedRequest) (int, answer) {
	t.Helper()
	body, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, fakecompute.EmbeddingsPath, bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	var got answer
	if err := json.NewDecoder(recorder.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	return recorder.Code, got
}

func TestTheServerAnswersAUnitVectorForEachTextInOrder(t *testing.T) {
	server := fakecompute.New()
	server.SetModel("multilingual-reader", 70)

	status, got := post(t, server, fakecompute.EmbedRequest{Model: "multilingual-reader", Input: []string{"passage: Garden", "passage: Lecture", "passage: Garden"}})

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

func TestOneRequestOfThePathIsAnsweredUnauthorizedAndNotRecorded(t *testing.T) {
	server := fakecompute.New()
	server.AnswerUnauthorized(fakecompute.ChatPath)
	server.AnswerUnauthorized(fakecompute.EmbeddingsPath)
	request := fakecompute.EmbedRequest{Model: fakecompute.Model, Input: []string{"query: tide"}}

	first, _ := post(t, server, request)
	kept := len(server.ListEmbedRequests())
	second, _ := post(t, server, request)

	if first != http.StatusUnauthorized || kept != 0 || second != http.StatusOK || len(server.ListEmbedRequests()) != 1 {
		t.Errorf("statuses %d and %d, %d and %d kept requests, want 401 and 200, none and one", first, second, kept, len(server.ListEmbedRequests()))
	}
	want := fakecompute.Bearer{Path: fakecompute.EmbeddingsPath, Authorization: "Bearer " + token}
	if bearers := server.ListBearers(); !slices.Equal(bearers, []fakecompute.Bearer{want, want}) {
		t.Errorf("bearers %v, want %v of both requests", bearers, want)
	}
}

func TestACallAtTheLimitIsTooManyRequestsWithTheResetTimeUntilTheLimitEnds(t *testing.T) {
	server := fakecompute.New()
	server.SetLimitCode(fakecompute.LimitReached)
	request := fakecompute.EmbedRequest{Model: fakecompute.Model, Input: []string{"query: garden beds in spring"}}

	status, got := post(t, server, request)
	server.SetLimitCode("")
	after, _ := post(t, server, request)

	if status != http.StatusTooManyRequests || !got.ResetAt.Equal(time.Unix(fakecompute.LimitEnd, 0)) || after != http.StatusOK {
		t.Errorf("status %d, reset_at %v, then %d, want 429 until the end of the limit, then 200", status, got.ResetAt, after)
	}
}
