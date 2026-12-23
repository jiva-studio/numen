// Package fakecompute is a local Compute server for tests without the network: the OpenAI-compatible endpoints of
// embeddings, chat completions and models and the pre-recorded transcription endpoint of Deepgram behind a bearer
// session, with vectors made from the texts, replies and utterances set by the test and a limit of tokens, and the
// streaming recognition of Deepgram with the texts a test sets, the usage of the allowance a test sets, and the search
// and page reading of Perplexity with the results and pages a test sets.
package fakecompute

import (
	"crypto/sha256"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"slices"
	"strings"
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

type embedUsage struct {
	PromptTokens int `json:"prompt_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

type embedAnswer struct {
	Object string       `json:"object"`
	Data   []vectorItem `json:"data"`
	Model  string       `json:"model"`
	Usage  embedUsage   `json:"usage"`
}

// Server is a fake Compute server.
type Server struct {
	mux           *http.ServeMux
	mu            sync.Mutex
	token         string
	model         string
	dimensions    int
	vectorize     func(string, int) []float32
	used          int
	limit         int
	limitCode     string
	embedded      []EmbedRequest
	chatModels    []ChatModelInfo
	accountModels []ChatModelInfo
	isWithoutPlan bool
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

// New returns a fake that accepts the session token as a bearer and has no limit, to serve on a listener of the
// caller.
func New(token string) *Server {
	s := &Server{mux: http.NewServeMux(), mu: sync.Mutex{}, token: token, model: Model, dimensions: Dimensions, vectorize: getVector, used: 0, limit: math.MaxInt, limitCode: LimitReached, embedded: nil,
		chatModels: []ChatModelInfo{{ID: ChatModel, Name: "Fake chat", Free: true}}, accountModels: nil, isWithoutPlan: false, modelLists: 0, replies: nil, chats: nil,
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

// SetTokenLimit sets how many tokens the server embeds before it answers 429 until LimitEnd; a chat request, a
// transcription, a search or a page reading counts as one token.
func (s *Server) SetTokenLimit(limit int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limit = limit
}

// SetLimitCode sets the code of the answers 429, LimitReached until it is called.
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

// SetToken makes the server accept the token as the bearer in place of the one it accepted, as a server whose
// session ended.
func (s *Server) SetToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
}

// SetModel sets the model the server names and the width of its vectors.
func (s *Server) SetModel(model string, dimensions int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.model, s.dimensions = model, dimensions
}

// ListEmbedRequests returns the requests that carried the accepted bearer, in order.
func (s *Server) ListEmbedRequests() []EmbedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.embedded)
}

func (s *Server) serveEmbeddings(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+s.token {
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
	tokens := 0
	for _, text := range request.Input {
		tokens += len(strings.Fields(text))
	}
	if s.used+tokens > s.limit {
		writeLimit(w, s.limitCode)
		return
	}
	s.used += tokens
	answer := embedAnswer{Object: "list", Data: make([]vectorItem, len(request.Input)), Model: s.model, Usage: embedUsage{PromptTokens: tokens, TotalTokens: tokens}}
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
