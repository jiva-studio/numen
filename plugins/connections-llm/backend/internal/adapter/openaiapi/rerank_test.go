package openaiapi

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/fakeopenai"
)

// sentRerank is the body of a request in the format of Cohere and Jina.
type sentRerank struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      int      `json:"top_n"`
}

// recorder is a service that answers every request with a fixed body and keeps the path and the body of
// each request.
type recorder struct {
	mu     sync.Mutex
	paths  []string
	bodies [][]byte
}

func startRecorder(t *testing.T, answer string) (*recorder, string) {
	t.Helper()
	got := &recorder{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		got.mu.Lock()
		got.paths, got.bodies = append(got.paths, r.URL.Path), append(got.bodies, body)
		got.mu.Unlock()
		if _, err := w.Write([]byte(answer)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(ts.Close)
	return got, ts.URL
}

func (r *recorder) getPaths() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.paths)
}

func (r *recorder) readBody(t *testing.T, i int) sentRerank {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	var body sentRerank
	if err := json.Unmarshal(r.bodies[i], &body); err != nil {
		t.Fatalf("body %s: %v", r.bodies[i], err)
	}
	return body
}

func TestRerankReturnsScoresInDocumentOrder(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{APIKey: testKey})
	documents := []string{"Tide tables", "Ferry times", "Harbor map", "Lighthouse hours", "Ferry fares"}
	query := "when does the ferry leave?"

	scores, err := newGateway(t).Rerank(newContext(t), newCall("openrouter", address, testKey, "cohere/rerank-v3.5"), answerLimit, query, "", documents)
	if err != nil {
		t.Fatal(err)
	}

	want := make([]float32, len(documents))
	for i, document := range documents {
		want[i] = fake.Score(query, document)
	}
	if !slices.Equal(scores, want) {
		t.Errorf("scores = %v, want %v in the order of the documents", scores, want)
	}
}

func TestRerankPostsModelQueryDocumentsAndTopNWithTheKey(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{APIKey: testKey})
	documents := []string{"Tide tables", "Ferry times", "Harbor map"}

	if _, err := newGateway(t).Rerank(newContext(t), newCall("openrouter", address, testKey, "cohere/rerank-v3.5"), answerLimit, "ferry", "", documents); err != nil {
		t.Fatal(err)
	}

	requests := fake.Requests()
	if len(requests) != 1 || requests[0].Method != http.MethodPost || requests[0].Path != "/rerank" ||
		requests[0].Header.Get("Authorization") != "Bearer "+testKey {
		t.Fatalf("requests = %+v", requests)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(requests[0].Body, &fields); err != nil {
		t.Fatal(err)
	}
	if keys := slices.Sorted(maps.Keys(fields)); !slices.Equal(keys, []string{"documents", "model", "query", "top_n"}) {
		t.Errorf("body = %s, want model, query, documents and top_n alone", requests[0].Body)
	}
	var body sentRerank
	if err := json.Unmarshal(requests[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if body.Model != "cohere/rerank-v3.5" || body.Query != "ferry" || !slices.Equal(body.Documents, documents) || body.TopN != len(documents) {
		t.Errorf("body = %s", requests[0].Body)
	}
}

func TestRerankPlacesEachScoreAtTheIndexOfItsDocument(t *testing.T) {
	answer := `{"results":[{"index":2,"relevance_score":0.9},{"index":0,"relevance_score":0.5},{"index":1,"relevance_score":0.1}]}`
	_, address := startRecorder(t, answer)

	scores, err := newGateway(t).Rerank(newContext(t), newCall("openai-compatible", address, "", "bge-reranker-v2-m3"), answerLimit, "ferry", "", []string{"a", "b", "c"})

	if err != nil || !slices.Equal(scores, []float32{0.5, 0.1, 0.9}) {
		t.Errorf("Rerank = %v, %v, want the scores in the order of the documents", scores, err)
	}
}

func TestRerankPostsToTheRerankPathOfTheAddress(t *testing.T) {
	answer := `{"results":[{"index":0,"relevance_score":0.5}]}`
	for typeID, path := range map[string]string{"openai-compatible": "/v1", "openrouter": "/api/v1"} {
		got, address := startRecorder(t, answer)

		_, err := newGateway(t).Rerank(newContext(t), newCall(typeID, address+path, testKey, "m"), answerLimit, "ferry", "", []string{"a"})

		if err != nil || !slices.Equal(got.getPaths(), []string{path + "/rerank"}) {
			t.Errorf("%s: err = %v, paths = %v, want %s/rerank", typeID, err, got.getPaths(), path)
		}
	}
}

func TestRerankSendsTheInstructionBeforeTheQuery(t *testing.T) {
	answer := `{"results":[{"index":0,"relevance_score":0.5}]}`
	got, address := startRecorder(t, answer)
	gateway := newGateway(t)
	call := newCall("openai-compatible", address+"/v1", "", "m")

	if _, err := gateway.Rerank(newContext(t), call, answerLimit, "when does the ferry leave?", "Find the notes that answer the question", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := gateway.Rerank(newContext(t), call, answerLimit, " when does the ferry leave? ", "", []string{"a"}); err != nil {
		t.Fatal(err)
	}

	if query := got.readBody(t, 0).Query; query != "Find the notes that answer the question\nwhen does the ferry leave?" {
		t.Errorf("query with an instruction = %q", query)
	}
	if query := got.readBody(t, 1).Query; query != " when does the ferry leave? " {
		t.Errorf("query without an instruction = %q, want it unchanged", query)
	}
}

func TestRerankStopsOnAnAnswerThatDoesNotMatchTheDocuments(t *testing.T) {
	bodies := map[string]string{
		"fewer results than documents": `{"results":[{"index":0,"relevance_score":0.5}]}`,
		"a repeated index":             `{"results":[{"index":0,"relevance_score":0.5},{"index":0,"relevance_score":0.4}]}`,
		"an index out of range":        `{"results":[{"index":0,"relevance_score":0.5},{"index":2,"relevance_score":0.4}]}`,
		"a negative index":             `{"results":[{"index":0,"relevance_score":0.5},{"index":-1,"relevance_score":0.4}]}`,
		"a missing index":              `{"results":[{"index":0,"relevance_score":0.5},{"relevance_score":0.4}]}`,
		"a missing score":              `{"results":[{"index":0,"relevance_score":0.5},{"index":1}]}`,
		"no results":                   `{}`,
		"not JSON":                     `<html>`,
	}
	for name, body := range bodies {
		_, address := startRecorder(t, body)

		_, err := newGateway(t).Rerank(newContext(t), newCall("openai-compatible", address, "", "m"), answerLimit, "ferry", "", []string{"a", "b"})

		if !connection.IsStop(err) || err.Error() != connection.ReasonUnavailable.String() {
			t.Errorf("%s: err = %v, want a stop of an unavailable service", name, err)
		}
	}
}
