package fakecompute_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

func postWeb(t *testing.T, server *fakecompute.Server, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	var answer map[string]any
	if err := json.NewDecoder(recorder.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}
	return recorder.Code, answer
}

func TestASearchOfOneQueryIsRecordedAsAListOfOne(t *testing.T) {
	server := fakecompute.New()
	server.SetSearchResults(fakecompute.SearchResult{Title: "Green tea", URL: "https://example.org/tea", Snippet: "Leaves.", Date: "", LastUpdated: ""})

	status, answer := postWeb(t, server, fakecompute.SearchPath, `{"query":"green tea","max_results":5,"search_type":"fast"}`)

	results, isList := answer["results"].([]any)
	if status != http.StatusOK || !isList || len(results) != 1 {
		t.Fatalf("status %d, answer %v, want the one result set", status, answer)
	}
	sent := server.ListSearchRequests()
	if len(sent) != 1 || !slices.Equal(sent[0].Query, []string{"green tea"}) || sent[0].SearchType != "fast" {
		t.Errorf("the fake recorded %+v, want the query as a list of one", sent)
	}
}

func TestASearchWithoutAQueryIsABadRequest(t *testing.T) {
	server := fakecompute.New()

	status, _ := postWeb(t, server, fakecompute.SearchPath, `{"query":[]}`)

	if status != http.StatusBadRequest || len(server.ListSearchRequests()) != 0 {
		t.Errorf("status %d after %d recorded searches, want 400 and none", status, len(server.ListSearchRequests()))
	}
}

func TestAnUnauthorizedSearchIsNotRecorded(t *testing.T) {
	server := fakecompute.New()
	server.AnswerUnauthorized(fakecompute.SearchPath)

	status, _ := postWeb(t, server, fakecompute.SearchPath, `{"query":["green tea"]}`)

	if status != http.StatusUnauthorized || len(server.ListSearchRequests()) != 0 {
		t.Errorf("status %d after %d recorded searches, want 401 and none", status, len(server.ListSearchRequests()))
	}
}

func TestAReadingAnswersTheKnownPageAndNamesTheCostOfIt(t *testing.T) {
	server := fakecompute.New()
	server.SetPages(fakecompute.Page{URL: "https://example.org/tea", Title: "Green tea", Markdown: "# Green tea"})

	status, answer := postWeb(t, server, fakecompute.ContextPath, `{"urls":["https://example.org/tea","https://example.org/missing"]}`)

	encoded, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"markdown":"# Green tea"`, `"type":"ok"`, `"type":"crawl_failed"`, `"fetched_urls":1`, `"total_cost":0.001`} {
		if status != http.StatusOK || !strings.Contains(string(encoded), want) {
			t.Errorf("status %d, answer %s, want %s", status, encoded, want)
		}
	}
}

func TestASearchAtTheLimitIsAnsweredWithTheCodeAndItsEnd(t *testing.T) {
	server := fakecompute.New()
	server.SetLimitCode(fakecompute.FreePoolExhausted)

	status, answer := postWeb(t, server, fakecompute.SearchPath, `{"query":["green tea"]}`)

	refusal, isObject := answer["error"].(map[string]any)
	if status != http.StatusTooManyRequests || !isObject || refusal["code"] != fakecompute.FreePoolExhausted || answer["reset_at"] == nil {
		t.Errorf("status %d, answer %v, want 429 FREE_POOL_EXHAUSTED with reset_at", status, answer)
	}
}

func TestAWebFailureHasNoCode(t *testing.T) {
	server := fakecompute.New()
	server.SetWebFailure(http.StatusBadGateway)

	status, answer := postWeb(t, server, fakecompute.ContextPath, `{"urls":["https://example.org/tea"]}`)

	refusal, isObject := answer["error"].(map[string]any)
	if _, hasCode := refusal["code"]; status != http.StatusBadGateway || !isObject || hasCode {
		t.Errorf("status %d, answer %v, want 502 without a code", status, answer)
	}
}
