package fakecompute_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/fakecompute"
)

type usageAnswer struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Usage struct {
		PromptTokens int `json:"prompt_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage"`
}

func postBody(t *testing.T, server *fakecompute.Server, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, fakecompute.EmbeddingsPath, body)
	req.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	return recorder
}

func embed(t *testing.T, server *fakecompute.Server, texts ...string) (int, usageAnswer) {
	t.Helper()
	body, err := json.Marshal(fakecompute.EmbedRequest{Model: fakecompute.Model, Input: texts})
	if err != nil {
		t.Fatal(err)
	}
	recorder := postBody(t, server, bytes.NewReader(body))
	var got usageAnswer
	if err := json.NewDecoder(recorder.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	return recorder.Code, got
}

func TestTheVectorsHaveEightValuesUntilTheModelChanges(t *testing.T) {
	status, got := embed(t, fakecompute.New(token), "passage: Garden")

	if status != http.StatusOK || len(got.Data) != 1 || len(got.Data[0].Embedding) != 8 {
		t.Errorf("status %d, %+v, want one vector of 8 values", status, got.Data)
	}
}

func TestTheVectorOfATextIsItsSHA256CenteredOnZeroAndOfLengthOne(t *testing.T) {
	server := fakecompute.New(token)
	server.SetModel(fakecompute.Model, 40)
	text := "passage: Garden"

	_, got := embed(t, server, text)

	first := sha256.Sum256([]byte(text))
	second := sha256.Sum256(first[:])
	digest := append(first[:], second[:8]...)
	want := make([]float64, len(digest))
	var norm float64
	for i, one := range digest {
		want[i] = float64(one) - 127.5
		norm += want[i] * want[i]
	}
	if len(got.Data) != 1 || len(got.Data[0].Embedding) != 40 {
		t.Fatalf("got %+v, want one vector of 40 values", got.Data)
	}
	for i, value := range got.Data[0].Embedding {
		if math.Abs(float64(value)-want[i]/math.Sqrt(norm)) > 1e-6 {
			t.Fatalf("value %d = %f, want %f", i, value, want[i]/math.Sqrt(norm))
		}
	}
}

func TestTheServerCountsAWordAsATokenAndReportsItsUse(t *testing.T) {
	status, got := embed(t, fakecompute.New(token), "passage: spring tide", "passage: moon")

	if status != http.StatusOK || got.Usage.PromptTokens != 5 || got.Usage.TotalTokens != 5 {
		t.Errorf("status %d, usage %+v, want 5 tokens", status, got.Usage)
	}
}

func TestTheServerEmbedsUpToTheLimitAndNotOneTokenMore(t *testing.T) {
	server := fakecompute.New(token)
	server.SetTokenLimit(5)

	first, _ := embed(t, server, "passage: spring tide")
	second, _ := embed(t, server, "passage: moon")
	third, _ := embed(t, server, "moon")

	if first != http.StatusOK || second != http.StatusOK || third != http.StatusTooManyRequests {
		t.Errorf("statuses %d, %d, %d, want 200, 200 and 429 past 5 tokens", first, second, third)
	}
}

func TestTheResetTimeOfTheLimitIsTheFirstOf2027(t *testing.T) {
	server := fakecompute.New(token)
	server.SetTokenLimit(0)

	_, got := post(t, server, token, fakecompute.EmbedRequest{Model: fakecompute.Model, Input: []string{"query: tide"}})

	if want := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC); !got.ResetAt.Equal(want) {
		t.Errorf("reset_at = %v, want %v", got.ResetAt, want)
	}
}

func TestTheServerRefusesARequestWithoutModelOrInputOrThatFailsToRead(t *testing.T) {
	valid := `{"model":"fakecompute","input":["query: tide"]}`
	cases := map[string]io.Reader{
		"no JSON":          strings.NewReader(`{"model":`),
		"no model":         strings.NewReader(`{"input":["query: tide"]}`),
		"no input":         strings.NewReader(`{"model":"fakecompute","input":[]}`),
		"a body cut short": io.MultiReader(strings.NewReader(valid), iotest.ErrReader(io.ErrUnexpectedEOF)),
	}
	for name, body := range cases {
		server := fakecompute.New(token)

		recorder := postBody(t, server, body)

		if recorder.Code != http.StatusBadRequest || len(server.ListEmbedRequests()) != 0 {
			t.Errorf("%s: status %d with %d kept requests, want 400 and none", name, recorder.Code, len(server.ListEmbedRequests()))
		}
	}
}

func TestTheServerKeepsTheBytesOfARequestAndAnswersJSON(t *testing.T) {
	server := fakecompute.New(token)
	body := `{"model":"fakecompute","input":["query: tide"]}`

	recorder := postBody(t, server, strings.NewReader(body))

	if got := recorder.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	if sent := server.ListEmbedRequests(); len(sent) != 1 || string(sent[0].Body) != body {
		t.Errorf("kept %+v, want the bytes of the request", sent)
	}
}

func TestTheVectorizerOfATestMakesTheVectors(t *testing.T) {
	server := fakecompute.New(token)
	server.SetVectorizer(func(text string, width int) []float32 {
		return slices.Repeat([]float32{float32(len(text))}, width)
	})

	_, got := embed(t, server, "tide")

	if len(got.Data) != 1 || !slices.Equal(got.Data[0].Embedding, slices.Repeat([]float32{4}, 8)) {
		t.Errorf("vectors = %+v, want those of the vectorizer", got.Data)
	}
}
