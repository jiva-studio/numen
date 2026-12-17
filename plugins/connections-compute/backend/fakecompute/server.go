// Package fakecompute is a local Compute server for tests without the network: the OpenAI-compatible embeddings
// endpoint behind a bearer session, with vectors made from the texts and a limit of tokens.
package fakecompute

import (
	"crypto/sha256"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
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

// Server is a fake Compute server. URL is its address once NewServer started it.
type Server struct {
	URL string

	mux        *http.ServeMux
	mu         sync.Mutex
	token      string
	model      string
	dimensions int
	used       int
	limit      int
	embedded   []EmbedRequest
}

// New returns a fake that accepts the session token as a bearer and has no limit, to serve on a listener of the
// caller.
func New(token string) *Server {
	s := &Server{URL: "", mux: http.NewServeMux(), mu: sync.Mutex{}, token: token, model: Model, dimensions: Dimensions, used: 0, limit: math.MaxInt, embedded: nil}
	s.mux.HandleFunc("POST "+EmbeddingsPath, s.serveEmbeddings)
	return s
}

// NewServer starts a fake of New on a local port, and stops it when the test ends.
func NewServer(tb testing.TB, token string) *Server {
	tb.Helper()
	s := New(token)
	httpServer := httptest.NewServer(s)
	tb.Cleanup(httpServer.Close)
	s.URL = httpServer.URL
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

// SetTokenLimit sets how many tokens the server embeds before it answers 429 until LimitEnd.
func (s *Server) SetTokenLimit(limit int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limit = limit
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
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":    map[string]any{"message": "the limit is reached", "code": http.StatusTooManyRequests},
			"reset_at": time.Unix(LimitEnd, 0).UTC(),
		})
		return
	}
	s.used += tokens
	answer := embedAnswer{Object: "list", Data: make([]vectorItem, len(request.Input)), Model: s.model, Usage: embedUsage{PromptTokens: tokens, TotalTokens: tokens}}
	for i, text := range request.Input {
		answer.Data[i] = vectorItem{Object: "embedding", Index: i, Embedding: getVector(text, s.dimensions)}
	}
	writeJSON(w, http.StatusOK, answer)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"message": message, "code": status}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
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
