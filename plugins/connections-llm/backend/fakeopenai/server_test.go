package fakeopenai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func post(t *testing.T, handler http.Handler, path, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body))
	if key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestTheServerRejectsARequestWithoutTheKey(t *testing.T) {
	fake := New(Config{APIKey: "k"})
	body := `{"model":"m","messages":[{"role":"user","content":"hi"}]}`
	if got := post(t, fake, "/v1/chat/completions", "", body).Code; got != http.StatusUnauthorized {
		t.Errorf("no key: status %d", got)
	}
	if got := post(t, fake, "/v1/chat/completions", "k", body).Code; got != http.StatusOK {
		t.Errorf("right key: status %d", got)
	}
}

func TestTheServerAnswersAVectorOfTheWidthItWasGiven(t *testing.T) {
	fake := New(Config{Dimensions: 5})
	recorder := post(t, fake, "/embeddings", "", `{"model":"m","input":["a","b"]}`)
	var answer struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	if len(answer.Data) != 2 || len(answer.Data[0].Embedding) != 5 {
		t.Errorf("answer = %s", recorder.Body.String())
	}
}

func TestTheServerRefusesARequestWithoutAModel(t *testing.T) {
	fake := New(Config{})
	if got := post(t, fake, "/embeddings", "", `{"input":["a"]}`).Code; got != http.StatusBadRequest {
		t.Errorf("status %d", got)
	}
}

func TestAFailedPathAnswersItsStatusWithTheRetryAfter(t *testing.T) {
	fake := New(Config{})
	fake.Fail("/embeddings", http.StatusTooManyRequests, "7")
	recorder := post(t, fake, "/embeddings", "", `{"model":"m","input":["a"]}`)
	if recorder.Code != http.StatusTooManyRequests || recorder.Header().Get("Retry-After") != "7" {
		t.Errorf("status %d, Retry-After %q", recorder.Code, recorder.Header().Get("Retry-After"))
	}
	fake.Fail("/embeddings", 0, "")
	if got := post(t, fake, "/embeddings", "", `{"model":"m","input":["a"]}`).Code; got != http.StatusOK {
		t.Errorf("after clearing: status %d", got)
	}
}

func TestADelayedRequestIsCountedAsAbortedWhenTheClientDisconnects(t *testing.T) {
	fake := New(Config{})
	fake.Delay("/models", time.Minute)
	ts := httptest.NewServer(fake)
	defer ts.Close()
	client := &http.Client{Timeout: 50 * time.Millisecond}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, ts.URL+"/models", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := client.Do(request)
	if err == nil {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal("want a timeout")
	}
	select {
	case <-fake.GetAbortSignal():
	case <-time.After(5 * time.Second):
		t.Fatal("the abort was not seen")
	}
}

func TestTheServerAnswersARerankWithOneScoreForEachDocumentInDescendingOrder(t *testing.T) {
	fake := New(Config{})
	documents := []string{"Tide tables", "Ferry times", "Harbor map", "Lighthouse hours"}
	body, err := json.Marshal(map[string]any{"model": "m", "query": "when does the ferry leave?", "documents": documents, "top_n": len(documents)})
	if err != nil {
		t.Fatal(err)
	}
	recorder := post(t, fake, "/v1/rerank", "", string(body))
	var answer struct {
		Results []struct {
			Index          int     `json:"index"`
			RelevanceScore float32 `json:"relevance_score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &answer); err != nil || recorder.Code != http.StatusOK {
		t.Fatalf("status %d, answer %s, err %v", recorder.Code, recorder.Body.String(), err)
	}
	if len(answer.Results) != len(documents) {
		t.Fatalf("answer = %s, want one result for each document", recorder.Body.String())
	}
	seen := map[int]bool{}
	for i, one := range answer.Results {
		if one.Index < 0 || one.Index >= len(documents) || seen[one.Index] {
			t.Fatalf("answer = %s: index %d is out of range or repeated", recorder.Body.String(), one.Index)
		}
		seen[one.Index] = true
		if want := fake.Score("when does the ferry leave?", documents[one.Index]); one.RelevanceScore != want {
			t.Errorf("score of document %d = %v, want %v", one.Index, one.RelevanceScore, want)
		}
		if i > 0 && one.RelevanceScore > answer.Results[i-1].RelevanceScore {
			t.Errorf("answer = %s, want the results in descending score order", recorder.Body.String())
		}
	}
}

func TestTheScoreOfAQueryAndADocumentIsTheSameEachTime(t *testing.T) {
	fake := New(Config{})
	if fake.Score("ferry", "Ferry times") != New(Config{}).Score("ferry", "Ferry times") {
		t.Error("two servers score the same pair differently")
	}
	if fake.Score("ferry", "Ferry times") == fake.Score("ferry", "Tide tables") {
		t.Error("two documents got the same score")
	}
}

func TestAFailedRerankAnswersItsStatus(t *testing.T) {
	fake := New(Config{})
	fake.Fail("/rerank", http.StatusUnauthorized, "")
	if got := post(t, fake, "/rerank", "", `{"model":"m","query":"q","documents":["a"],"top_n":1}`).Code; got != http.StatusUnauthorized {
		t.Errorf("status %d, want 401", got)
	}
}

func TestAPathWithNoRouteAnswersNotFound(t *testing.T) {
	fake := New(Config{})
	if got := post(t, fake, "/v1/classify", "", `{"model":"m"}`).Code; got != http.StatusNotFound {
		t.Errorf("status %d, want 404", got)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, errors.New("unreadable") }

func TestVectorMathAndDefaultDimensions(t *testing.T) {
	if DefaultDimensions != 8 {
		t.Fatalf("DefaultDimensions = %d, want 8", DefaultDimensions)
	}
	for _, dims := range []int{0, -1} {
		srv := New(Config{Dimensions: dims})
		if got := len(srv.BuildVector("ferry")); got != 8 {
			t.Errorf("New(Dimensions=%d).Vector len = %d, want 8", dims, got)
		}
		if got := cap(srv.GetAbortSignal()); got != 64 {
			t.Errorf("cap(GetAbortSignal) = %d, want 64", got)
		}
	}

	vec := New(Config{Dimensions: 28}).BuildVector("ferry")
	if len(vec) != 28 {
		t.Fatalf("len(vec) = %d, want 28", len(vec))
	}
	var sum float64
	for _, x := range vec {
		sum += float64(x) * float64(x)
	}
	if math.Abs(sum-1.0) > 1e-5 {
		t.Errorf("squared norm = %v, want 1.0", sum)
	}
	if !(vec[0] > 0 && vec[1] < 0 && vec[25] < 0 && vec[26] > 0 && vec[27] < 0) {
		t.Errorf("unexpected signs in vec: v0=%v v1=%v v25=%v v26=%v v27=%v", vec[0], vec[1], vec[25], vec[26], vec[27])
	}
	raw0 := float64(uint32(0x9883d8cf))/float64(math.MaxUint32) - 0.5
	for idx, rawBits := range map[int]uint32{1: 0x759ad11d, 25: 0x50886fd3, 26: 0xaae2586d, 27: 0x26cc7ecb} {
		wantRatio := (float64(rawBits)/float64(math.MaxUint32) - 0.5) / raw0
		gotRatio := float64(vec[idx]) / float64(vec[0])
		if math.Abs(gotRatio-wantRatio) > 1e-4 {
			t.Errorf("vec[%d]/vec[0] = %v, want %v", idx, gotRatio, wantRatio)
		}
	}

	score := New(Config{}).Score("ferry", "Ferry times")
	if score <= 0 || score >= 1 {
		t.Errorf("Score = %v, want in (0, 1)", score)
	}
}

func TestRoutesChatStreamAndValidationErrors(t *testing.T) {
	fake := New(Config{
		Models:          []Model{{ID: "m1", Name: "Model 1"}},
		IsLabeled:       true,
		EmbeddingModels: []Model{{ID: "e1", Name: "Embed 1"}},
	})

	// Unreadable request body -> 400.
	badBodyReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/chat/completions", brokenReader{})
	badBodyRec := httptest.NewRecorder()
	fake.ServeHTTP(badBodyRec, badBodyReq)
	if badBodyRec.Code != http.StatusBadRequest {
		t.Errorf("unreadable body status = %d, want 400", badBodyRec.Code)
	}

	// Chat validation errors -> 400.
	for _, body := range []string{`{`, `{"messages":[{"role":"user","content":"hi"}]}`, `{"model":"m"}`} {
		if got := post(t, fake, "/v1/chat/completions", "", body).Code; got != http.StatusBadRequest {
			t.Errorf("chat(%s) status = %d, want 400", body, got)
		}
	}
	// Embeddings validation errors -> 400.
	for _, body := range []string{`{`, `{"model":"m"}`} {
		if got := post(t, fake, "/v1/embeddings", "", body).Code; got != http.StatusBadRequest {
			t.Errorf("embeddings(%s) status = %d, want 400", body, got)
		}
	}
	// Rerank validation errors -> 400.
	for _, body := range []string{`{`, `{"query":"q","documents":["a"]}`, `{"model":"m","query":"q"}`} {
		if got := post(t, fake, "/v1/rerank", "", body).Code; got != http.StatusBadRequest {
			t.Errorf("rerank(%s) status = %d, want 400", body, got)
		}
	}

	// Chat non-streaming response content and Content-Type header.
	chatRec := post(t, fake, "/v1/chat/completions", "", `{"model":"m1","messages":[{"role":"user","content":"hello"}]}`)
	if chatRec.Code != http.StatusOK || chatRec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("chat status = %d, content-type = %q", chatRec.Code, chatRec.Header().Get("Content-Type"))
	}
	var chatOut struct {
		ID      string `json:"id"`
		Choices []struct {
			Index   int `json:"index"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(chatRec.Body.Bytes(), &chatOut); err != nil || len(chatOut.Choices) != 1 || chatOut.Choices[0].Index != 0 || chatOut.Choices[0].Message.Content != "echo: hello" {
		t.Errorf("chat response = %s (%v)", chatRec.Body.String(), err)
	}

	// Chat streaming response.
	streamRec := post(t, fake, "/v1/chat/completions", "", `{"model":"m1","stream":true,"messages":[{"role":"user","content":"hello"}]}`)
	if streamRec.Code != http.StatusOK || !strings.Contains(streamRec.Body.String(), "data: [DONE]") {
		t.Errorf("stream response = %d %q", streamRec.Code, streamRec.Body.String())
	}

	// GET routes and non-matching methods/paths.
	get := func(srv *Server, method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}
	if rec := get(fake, http.MethodGet, "/v1/models"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "m1") {
		t.Errorf("GET /v1/models = %d %q", rec.Code, rec.Body.String())
	}
	if rec := get(fake, http.MethodGet, "/v1/embeddings/models"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "e1") {
		t.Errorf("GET /v1/embeddings/models (labeled) = %d %q", rec.Code, rec.Body.String())
	}
	unlabeled := New(Config{Models: []Model{{ID: "m1"}}})
	if rec := get(unlabeled, http.MethodGet, "/v1/embeddings/models"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /v1/embeddings/models (unlabeled) = %d, want 404", rec.Code)
	}
	if rec := get(fake, http.MethodGet, "/v1/unknown"); rec.Code != http.StatusNotFound {
		t.Errorf("GET /v1/unknown = %d, want 404", rec.Code)
	}
	if rec := get(fake, http.MethodDelete, "/v1/models"); rec.Code != http.StatusNotFound {
		t.Errorf("DELETE /v1/models = %d, want 404", rec.Code)
	}
	if rec := get(fake, http.MethodDelete, "/v1/embeddings/models"); rec.Code != http.StatusNotFound {
		t.Errorf("DELETE /v1/embeddings/models = %d, want 404", rec.Code)
	}

	// Delay == 0 with an already-canceled context still serves the response without aborting;
	// Delay == 1ns with a live context waits and serves the response.
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	canceledReq := httptest.NewRequestWithContext(canceledCtx, http.MethodGet, "/v1/models", nil)
	canceledRec := httptest.NewRecorder()
	fake.ServeHTTP(canceledRec, canceledReq)
	if canceledRec.Code != http.StatusOK {
		t.Errorf("delay=0 with canceled context = %d, want 200", canceledRec.Code)
	}
	fake.Delay("/models", time.Nanosecond)
	if rec := get(fake, http.MethodGet, "/v1/models"); rec.Code != http.StatusOK {
		t.Errorf("delay=1ns with live context = %d, want 200", rec.Code)
	}
	if len(fake.Requests()) == 0 {
		t.Error("expected recorded requests")
	}
}

type failingWriter struct {
	header http.Header
	failAt int
	writes int
}

func (w *failingWriter) Header() http.Header { return w.header }
func (w *failingWriter) WriteHeader(int)     {}
func (w *failingWriter) Write(p []byte) (int, error) {
	w.writes++
	if w.writes >= w.failAt {
		return 0, errors.New("write failed")
	}
	return len(p), nil
}

func TestStreamScriptsRerankModelsAndMalformedJSON(t *testing.T) {
	// Dimensions == 1 must keep 1 (not fall back to DefaultDimensions).
	if got := len(New(Config{Dimensions: 1}).BuildVector("a")); got != 1 {
		t.Errorf("Dimensions=1 vector len = %d, want 1", got)
	}

	fake := New(Config{
		Models:       []Model{{ID: "m1", Name: "Model 1"}},
		RerankModels: []Model{{ID: "r1", Name: "Rerank 1"}},
		IsLabeled:    true,
	})

	// Unreadable body must not record a request.
	badBodyReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/models", brokenReader{})
	badBodyRec := httptest.NewRecorder()
	fake.ServeHTTP(badBodyRec, badBodyReq)
	if badBodyRec.Code != http.StatusBadRequest || len(fake.Requests()) != 0 {
		t.Errorf("unreadable body: code=%d recorded=%d", badBodyRec.Code, len(fake.Requests()))
	}

	// GET /models?output_modalities=rerank returns labeled rerank models with full metadata.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/models?output_modalities=rerank", nil)
	rec := httptest.NewRecorder()
	fake.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("rerank models status = %d", rec.Code)
	}
	var modelsResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &modelsResp); err != nil {
		t.Fatal(err)
	}
	dataList, ok := modelsResp["data"].([]any)
	if !ok || len(dataList) != 1 {
		t.Fatalf("rerank models data = %+v", modelsResp)
	}
	firstModel, ok := dataList[0].(map[string]any)
	if !ok {
		t.Fatalf("first model = %T", dataList[0])
	}
	arch, ok := firstModel["architecture"].(map[string]any)
	if !ok {
		t.Fatalf("architecture = %T", firstModel["architecture"])
	}
	outMods, ok := arch["output_modalities"].([]any)
	if !ok {
		t.Fatalf("output_modalities = %T", arch["output_modalities"])
	}
	supParams, ok := firstModel["supported_parameters"].([]any)
	if !ok {
		t.Fatalf("supported_parameters = %T", firstModel["supported_parameters"])
	}
	if firstModel["id"] != "r1" || firstModel["context_length"] != float64(128000) ||
		len(supParams) != 2 || len(outMods) != 1 || outMods[0] != "rerank" {
		t.Errorf("rerank model = %+v", firstModel)
	}

	// DELETE /models?output_modalities=rerank must be 404.
	delReq := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/v1/models?output_modalities=rerank", nil)
	delRec := httptest.NewRecorder()
	fake.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNotFound {
		t.Errorf("DELETE rerank models = %d, want 404", delRec.Code)
	}

	// Unlabeled server serves regular models on ?output_modalities=rerank.
	unlabeled := New(Config{Models: []Model{{ID: "m1"}}, RerankModels: []Model{{ID: "r1"}}})
	uRec := httptest.NewRecorder()
	unlabeled.ServeHTTP(uRec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/models?output_modalities=rerank", nil))
	if uRec.Code != http.StatusOK || !strings.Contains(uRec.Body.String(), `"m1"`) {
		t.Errorf("unlabeled rerank models = %d %s", uRec.Code, uRec.Body.String())
	}

	// Malformed JSON where required fields are still populated must return 400.
	if got := post(t, fake, "/v1/chat/completions", "", `{"model":"m","stream":"bad","messages":[{"role":"user","content":"hi"}]}`).Code; got != http.StatusBadRequest {
		t.Errorf("chat bad stream type = %d, want 400", got)
	}
	if got := post(t, fake, "/v1/embeddings", "", `{"model":"m","input":["a",123]}`).Code; got != http.StatusBadRequest {
		t.Errorf("embeddings bad input element = %d, want 400", got)
	}
	if got := post(t, fake, "/v1/rerank", "", `{"model":"m","query":123,"documents":["a"]}`).Code; got != http.StatusBadRequest {
		t.Errorf("rerank bad query type = %d, want 400", got)
	}

	// QueueStream consumes scripts in order, then falls back to echo, and sets SSE headers.
	fake.QueueStream(
		Stream{Chunks: []string{`{"choices":[{"delta":{"content":"one"}}]}`, "[DONE]"}},
		Stream{Chunks: []string{`{"choices":[{"delta":{"content":"two"}}]}`, "[DONE]"}},
	)
	s1 := post(t, fake, "/v1/chat/completions", "", `{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	s2 := post(t, fake, "/v1/chat/completions", "", `{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	s3 := post(t, fake, "/v1/chat/completions", "", `{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`)
	if s1.Code != http.StatusOK || s1.Header().Get("Content-Type") != "text/event-stream" || !strings.Contains(s1.Body.String(), `"one"`) {
		t.Errorf("stream 1 = %d %q %s", s1.Code, s1.Header().Get("Content-Type"), s1.Body.String())
	}
	if !strings.Contains(s2.Body.String(), `"two"`) || !strings.Contains(s3.Body.String(), `"echo"`) || !strings.Contains(s3.Body.String(), `": hi"`) {
		t.Errorf("stream 2=%s stream 3=%s", s2.Body.String(), s3.Body.String())
	}

	// encodeDelta with unmarshalable value returns "{}".
	if got := encodeDelta(map[string]any{"bad": make(chan int)}, ""); got != "{}" {
		t.Errorf("encodeDelta(bad) = %q, want {}", got)
	}
	if got := encodeDelta(map[string]any{"content": "x"}, ""); !strings.Contains(got, `"index":0`) {
		t.Errorf("encodeDelta(ok) = %q, want index 0", got)
	}

	// writeChunks returns false on write error and on canceled pause.
	fw := &failingWriter{header: http.Header{}, failAt: 1}
	ctrl := http.NewResponseController(fw)
	reqOK := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/chat/completions", nil)
	if fake.writeChunks(fw, reqOK, ctrl, Stream{Chunks: []string{"a"}}) {
		t.Error("expected writeChunks to return false on write error")
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	reqCanceled := httptest.NewRequestWithContext(canceled, http.MethodPost, "/v1/chat/completions", nil)
	recPause := httptest.NewRecorder()
	if fake.writeChunks(recPause, reqCanceled, http.NewResponseController(recPause), Stream{Chunks: []string{"a", "b"}, Pause: time.Second}) {
		t.Error("expected writeChunks to return false on canceled pause")
	}
	if strings.Contains(recPause.Body.String(), "data: b") {
		t.Errorf("second chunk should not be written after canceled pause: %s", recPause.Body.String())
	}

	// Delayed request with already-canceled context aborts immediately without serving 200 body.
	fake.Delay("/models", time.Minute)
	abortRec := httptest.NewRecorder()
	fake.ServeHTTP(abortRec, httptest.NewRequestWithContext(canceled, http.MethodGet, "/v1/models", nil))
	if abortRec.Body.Len() != 0 {
		t.Errorf("aborted delayed request wrote body: %q", abortRec.Body.String())
	}
}

func TestBrokenStreamClosesConnection(t *testing.T) {
	fake := New(Config{})
	fake.QueueStream(Stream{Chunks: []string{`{"choices":[]}`}, IsBroken: true})
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/v1/chat/completions",
		strings.NewReader(`{"model":"m","stream":true,"messages":[{"role":"user","content":"hi"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	body, readErr := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), `data: {"choices":[]}`) {
		t.Errorf("body = %q, want scripted chunk", string(body))
	}
	if readErr == nil || errors.Is(readErr, io.EOF) || errors.Is(readErr, context.DeadlineExceeded) {
		t.Errorf("readErr = %v, want premature termination error distinct from EOF and DeadlineExceeded", readErr)
	}
}
