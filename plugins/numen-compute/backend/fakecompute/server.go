// Package fakecompute is a local Compute server for tests without the network. It answers embeddings, chat completions, the
// list of models, transcription, streaming recognition, the usage, search and page reading with what a test sets, and
// records the requests. It knows no session, plan or allowance: a test says which request is answered 401, 403 or 429.
package fakecompute

import (
	"crypto/sha256"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"slices"
	"sync"
	"time"
)

const (
	// Model is the model the server names for its vectors until SetModel changes it.
	Model = "fakecompute"
	// Dimensions is the width of a vector until SetModel changes it.
	Dimensions = 8
	// LimitEnd is the reset_at of a 429 of the fake, in unix seconds: 2027-01-01 UTC.
	LimitEnd int64 = 1_798_761_600
	// EmbeddingsPath is the OpenAI-compatible endpoint the fake answers, relative to URL.
	EmbeddingsPath = "/v1/embeddings"
	// LimitReached is the code of a 429 for the monthly limit of the account.
	LimitReached = "LIMIT_REACHED"
	// FreePoolExhausted is the code of a 429 for the free use of all accounts, spent for the day.
	FreePoolExhausted = "FREE_POOL_EXHAUSTED"
)

// EmbedRequest is a request of the embeddings endpoint: its fields and, in Body, the bytes it came as.
type EmbedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
	Body  []byte   `json:"-"`
}

type vectorItem struct {
	Object    string    `json:"object"`
	Index     int       `json:"index"`
	Embedding []float32 `json:"embedding"`
}

type embedAnswer struct {
	Object string       `json:"object"`
	Data   []vectorItem `json:"data"`
	Model  string       `json:"model"`
}

// Bearer is the Authorization header of a request and the path it was sent to; the header is empty where there was none.
type Bearer struct {
	Path          string
	Authorization string
}

// Server is a fake Compute server.
type Server struct {
	mux           *http.ServeMux
	mu            sync.Mutex
	model         string
	dimensions    int
	vectorize     func(string, int) []float32
	limitCode     string
	unauthorized  []string
	bearers       []Bearer
	embedded      []EmbedRequest
	chatModels    []ChatModelInfo
	modelLists    int
	replies       []Reply
	chats         []ChatRequest
	utterances    []Utterance
	listened      []ListenRequest
	transcripts   []Transcript
	streams       []ListenStream
	usedPercent   int
	resetAt       time.Time
	usageReads    int
	searchResults []SearchResult
	pages         map[string]Page
	searches      []SearchRequest
	contexts      []ContextRequest
	webFailure    int
}

// New returns a fake that answers every request, to serve on a listener of the caller.
func New() *Server {
	s := &Server{mux: http.NewServeMux(), mu: sync.Mutex{}, model: Model, dimensions: Dimensions, vectorize: getVector, limitCode: "", unauthorized: nil, bearers: nil, embedded: nil,
		chatModels: []ChatModelInfo{{ID: ChatModel, Name: "Fake chat", Free: true}}, modelLists: 0, replies: nil, chats: nil,
		utterances: GetUtterances(), listened: nil, transcripts: nil, streams: nil, usedPercent: 0, resetAt: time.Unix(LimitEnd, 0), usageReads: 0,
		searchResults: nil, pages: map[string]Page{}, searches: nil, contexts: nil, webFailure: 0,
	}
	s.mux.HandleFunc("POST "+EmbeddingsPath, s.serveEmbeddings)
	s.mux.HandleFunc("POST "+ChatPath, s.serveChat)
	s.mux.HandleFunc("GET "+ModelsPath, s.serveModels)
	s.mux.HandleFunc("POST "+ListenPath, s.serveListen)
	s.mux.HandleFunc("GET "+ListenPath, s.serveListenStream)
	s.mux.HandleFunc("GET "+UsagePath, s.serveUsage)
	s.mux.HandleFunc("POST "+SearchPath, s.serveSearch)
	s.mux.HandleFunc("POST "+ContextPath, s.serveContext)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// SetLimitCode makes the server answer every embedding, chat, transcription, recognition, search and page reading with 429,
// the code and the reset_at LimitEnd. An empty code answers them again.
func (s *Server) SetLimitCode(code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limitCode = code
}

// SetVectorizer sets the vectors the fake returns for submitted inputs.
func (s *Server) SetVectorizer(vectorize func(string, int) []float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.vectorize = vectorize
}

// AnswerUnauthorized makes the server answer the next request of the path with 401, once.
func (s *Server) AnswerUnauthorized(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unauthorized = append(s.unauthorized, path)
}

// ListBearers returns the Authorization header of every request of the server, in order.
func (s *Server) ListBearers() []Bearer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.bearers)
}

// SetModel sets the model the server names and the width of its vectors.
func (s *Server) SetModel(model string, dimensions int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.model, s.dimensions = model, dimensions
}

// ListEmbedRequests returns the requests that were not answered 401, in order.
func (s *Server) ListEmbedRequests() []EmbedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.embedded)
}

func (s *Server) takeUnauthorizedLocked(r *http.Request) bool {
	s.bearers = append(s.bearers, Bearer{Path: r.URL.Path, Authorization: r.Header.Get("Authorization")})
	index := slices.Index(s.unauthorized, r.URL.Path)
	if index < 0 {
		return false
	}
	s.unauthorized = slices.Delete(s.unauthorized, index, index+1)
	return true
}

func (s *Server) serveEmbeddings(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.takeUnauthorizedLocked(r) {
		writeError(w, http.StatusUnauthorized, "no live session")
		return
	}
	body, err := io.ReadAll(r.Body)
	var request EmbedRequest
	if err != nil || json.Unmarshal(body, &request) != nil || request.Model == "" || len(request.Input) == 0 {
		writeError(w, http.StatusBadRequest, "the model or the input is missing")
		return
	}
	request.Body = body
	s.embedded = append(s.embedded, request)
	if s.limitCode != "" {
		writeLimit(w, s.limitCode)
		return
	}
	answer := embedAnswer{Object: "list", Data: make([]vectorItem, len(request.Input)), Model: s.model}
	for i, text := range request.Input {
		answer.Data[i] = vectorItem{Object: "embedding", Index: i, Embedding: s.vectorize(text, s.dimensions)}
	}
	writeJSON(w, http.StatusOK, answer)
}

// errorField is the field of a refusal that holds its error.
const errorField = "error"

func newError(code any, message string) map[string]any {
	return map[string]any{"code": code, "message": message}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{errorField: newError(status, message)})
}

func writeLimit(w http.ResponseWriter, code string) {
	writeJSON(w, http.StatusTooManyRequests, map[string]any{
		errorField: newError(code, "the limit is reached"),
		"reset_at": time.Unix(LimitEnd, 0).UTC(),
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// gomutants:disable-next-line BRANCH_IF,CONDITIONALS_NEGATION reason="the branch returns where the function ends, so skipping it or inverting its condition ends the function at the same point"
	if err := json.NewEncoder(w).Encode(body); err != nil {
		return
	}
}

func getVector(text string, dimensions int) []float32 {
	sum := sha256.Sum256([]byte(text))
	values := make([]float32, dimensions)
	var norm float64
	for i := range values {
		if i > 0 && i%len(sum) == 0 {
			sum = sha256.Sum256(sum[:])
		}
		value := float64(sum[i%len(sum)]) - 127.5
		values[i] = float32(value)
		norm += value * value
	}
	for i := range values {
		values[i] /= float32(math.Sqrt(norm))
	}
	return values
}
