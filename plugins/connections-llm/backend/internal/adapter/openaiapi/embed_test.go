package openaiapi

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/fakeopenai"
)

func TestEmbedSendsTheTextsAndReturnsOneVectorForEach(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{APIKey: testKey, Dimensions: 6})
	texts := []string{"first", "second", "third"}

	vectors, err := newGateway(t).Embed(newContext(t), newCall("openai", address, testKey, "text-embedding-3-small"), answerLimit, texts)
	if err != nil {
		t.Fatal(err)
	}
	if len(vectors) != 3 {
		t.Fatalf("got %d vectors, want 3", len(vectors))
	}
	for i, text := range texts {
		if !slices.Equal(vectors[i], fake.BuildVector(text)) {
			t.Errorf("vector %d is not the vector of %q", i, text)
		}
	}
	requests := fake.Requests()
	if len(requests) != 1 || requests[0].Path != "/embeddings" || requests[0].Header.Get("Authorization") != "Bearer "+testKey {
		t.Fatalf("requests = %+v", requests)
	}
	var body struct {
		Model string   `json:"model"`
		Input []string `json:"input"`
	}
	if err := json.Unmarshal(requests[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Model != "text-embedding-3-small" || !slices.Equal(body.Input, texts) {
		t.Errorf("body = %s", requests[0].Body)
	}
}

func TestEmbedOrdersTheVectorsByTheIndexInTheAnswer(t *testing.T) {
	address := startAnswer(t, `{"data":[{"index":1,"embedding":[0,1]},{"index":0,"embedding":[1,0]}]}`)

	vectors, err := newGateway(t).Embed(newContext(t), newCall("openai-compatible", address, "", "m"), answerLimit, []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(vectors[0], []float32{1, 0}) || !slices.Equal(vectors[1], []float32{0, 1}) {
		t.Errorf("vectors = %v", vectors)
	}
}

func TestEmbedStopsOnAnAnswerThatDoesNotMatchTheTexts(t *testing.T) {
	bodies := map[string]string{
		"fewer vectors than texts": `{"data":[{"index":0,"embedding":[1,0]}]}`,
		"an empty vector":          `{"data":[{"index":0,"embedding":[]},{"index":1,"embedding":[1]}]}`,
		"a repeated index":         `{"data":[{"index":0,"embedding":[1]},{"index":0,"embedding":[1]}]}`,
		"an index out of range":    `{"data":[{"index":0,"embedding":[1]},{"index":5,"embedding":[1]}]}`,
		"a negative index":         `{"data":[{"index":0,"embedding":[1]},{"index":-1,"embedding":[1]}]}`,
		"not JSON":                 `<html>`,
	}
	for name, body := range bodies {
		_, err := newGateway(t).Embed(newContext(t), newCall("openai-compatible", startAnswer(t, body), "", "m"), answerLimit, []string{"a", "b"})
		if !connection.IsStop(err) || err.Error() != connection.ReasonUnavailable.String() {
			t.Errorf("%s: err = %v, want a stop of an unavailable service", name, err)
		}
	}
}
