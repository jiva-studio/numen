// Package computetest is a stand-in Compute server for tests without the network. It checks the protocol
// version and the bearer as the server does, counts use against limits, and answers with the transcript it is
// given and with vectors made from the texts.
package computetest

import (
	"context"
	"crypto/sha256"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/shared/computeprotocol"
	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1/computev1connect"
)

const (
	// Model is the model the stand-in names for its vectors until SetModel changes it.
	Model = "computetest"
	// Dimensions is the width of a vector of the stand-in until SetModel changes it.
	Dimensions = 8
	// PeriodEnd is when the period of the counters of the stand-in ends, in unix seconds: 2027-01-01 UTC.
	PeriodEnd int64 = 1_798_761_600
	// DefaultLimit is the limit of each metric until SetLimit changes it.
	DefaultLimit uint64 = 1_000_000
)

// Server is a running stand-in. URL is its address.
type Server struct {
	URL string

	mu         sync.Mutex
	token      string
	model      string
	dimensions int
	segments   []*computev1.Segment
	used       map[computev1.Metric]uint64
	limits     map[computev1.Metric]uint64
	answers    map[string]proto.Message
	embedded   []*computev1.EmbedTextsRequest
}

// NewServer starts a stand-in that accepts the session token as a bearer, and stops it when the test ends.
func NewServer(tb testing.TB, token string) *Server {
	tb.Helper()
	s := &Server{
		token:      token,
		model:      Model,
		dimensions: Dimensions,
		used:       map[computev1.Metric]uint64{},
		limits:     map[computev1.Metric]uint64{},
		answers:    map[string]proto.Message{},
	}
	options := connect.WithInterceptors(computeprotocol.NewVersionHandlerInterceptor(computeprotocol.Version))
	mux := http.NewServeMux()
	mux.Handle(computev1connect.NewSpeechServiceHandler(speechService{server: s}, options))
	mux.Handle(computev1connect.NewEmbeddingServiceHandler(embeddingService{server: s}, options))
	mux.Handle(computev1connect.NewUsageServiceHandler(usageService{server: s}, options))
	httpServer := httptest.NewServer(mux)
	tb.Cleanup(httpServer.Close)
	s.URL = httpServer.URL
	return s
}

// SetTranscript sets the segments TranscribeFile answers with. The duration it counts is the end of the last one.
func (s *Server) SetTranscript(segments ...*computev1.Segment) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.segments = segments
}

// SetLimit sets the limit of a metric for the current period.
func (s *Server) SetLimit(metric computev1.Metric, limit uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limits[metric] = limit
}

// SetToken makes the stand-in accept the token as the bearer in place of the one it accepted, as a server
// whose session ended.
func (s *Server) SetToken(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.token = token
}

// SetModel sets the model EmbedTexts names and the width of its vectors.
func (s *Server) SetModel(model string, dimensions int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.model, s.dimensions = model, dimensions
}

// ListEmbedRequests returns the EmbedTexts requests that carried the accepted bearer, in order.
func (s *Server) ListEmbedRequests() []*computev1.EmbedTextsRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.embedded)
}

func (s *Server) authenticate(header http.Header) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if header.Get("Authorization") != "Bearer "+s.token {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("no live session"))
	}
	return nil
}

func (s *Server) getLimit(metric computev1.Metric) uint64 {
	if limit, ok := s.limits[metric]; ok {
		return limit
	}
	return DefaultLimit
}

func (s *Server) addUsage(metric computev1.Metric, amount uint64) error {
	if s.used[metric]+amount > s.getLimit(metric) {
		failure := connect.NewError(connect.CodeResourceExhausted, errors.New("the limit of the period is reached"))
		if detail, err := connect.NewErrorDetail(&computev1.LimitReached{Metric: metric, Until: PeriodEnd}); err == nil {
			failure.AddDetail(detail)
		}
		return failure
	}
	s.used[metric] += amount
	return nil
}

type speechService struct {
	computev1connect.UnimplementedSpeechServiceHandler

	server *Server
}

func (h speechService) TranscribeFile(_ context.Context, req *connect.Request[computev1.TranscribeFileRequest]) (*connect.Response[computev1.TranscribeFileResponse], error) {
	s := h.server
	if err := s.authenticate(req.Header()); err != nil {
		return nil, err
	}
	if len(req.Msg.GetAudio()) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the recording is empty"))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if answer, ok := s.answers[req.Msg.GetRequestId()].(*computev1.TranscribeFileResponse); ok {
		return connect.NewResponse(answer), nil
	}
	var usedMS uint64
	if len(s.segments) > 0 {
		usedMS = uint64(s.segments[len(s.segments)-1].GetEndMs())
	}
	if err := s.addUsage(computev1.Metric_METRIC_SPEECH_SECONDS, (usedMS+999)/1000); err != nil {
		return nil, err
	}
	answer := &computev1.TranscribeFileResponse{Segments: s.segments, UsedMs: usedMS}
	s.keepAnswer(req.Msg.GetRequestId(), answer)
	return connect.NewResponse(answer), nil
}

type embeddingService struct {
	computev1connect.UnimplementedEmbeddingServiceHandler

	server *Server
}

func (h embeddingService) EmbedTexts(_ context.Context, req *connect.Request[computev1.EmbedTextsRequest]) (*connect.Response[computev1.EmbedTextsResponse], error) {
	s := h.server
	if err := s.authenticate(req.Header()); err != nil {
		return nil, err
	}
	texts := req.Msg.GetTexts()
	var tokens uint64
	for _, text := range texts {
		tokens += uint64(len(strings.Fields(text)))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.embedded = append(s.embedded, req.Msg)
	if answer, ok := s.answers[req.Msg.GetRequestId()].(*computev1.EmbedTextsResponse); ok {
		return connect.NewResponse(answer), nil
	}
	var err error
	switch req.Msg.GetPurpose() {
	case computev1.EmbedPurpose_EMBED_PURPOSE_PASSAGE:
		err = s.addUsage(computev1.Metric_METRIC_EMBED_TOKENS, tokens)
	case computev1.EmbedPurpose_EMBED_PURPOSE_QUERY:
		err = s.addUsage(computev1.Metric_METRIC_SEARCH_QUERIES, uint64(len(texts)))
	default:
		err = connect.NewError(connect.CodeInvalidArgument, errors.New("the purpose of the texts is not set"))
	}
	if err != nil {
		return nil, err
	}
	vectors := make([]*computev1.Vector, len(texts))
	for i, text := range texts {
		vectors[i] = &computev1.Vector{Values: getVector(text, s.dimensions)}
	}
	answer := &computev1.EmbedTextsResponse{Vectors: vectors, Model: s.model, UsedTokens: tokens}
	s.keepAnswer(req.Msg.GetRequestId(), answer)
	return connect.NewResponse(answer), nil
}

func (s *Server) keepAnswer(requestID string, answer proto.Message) {
	if requestID != "" {
		s.answers[requestID] = answer
	}
}

// getVector makes the values from the SHA-256 of the text, and from the SHA-256 of the previous sum for each
// further 32 values.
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

type usageService struct {
	computev1connect.UnimplementedUsageServiceHandler

	server *Server
}

func (h usageService) ReadUsage(_ context.Context, req *connect.Request[computev1.ReadUsageRequest]) (*connect.Response[computev1.ReadUsageResponse], error) {
	s := h.server
	if err := s.authenticate(req.Header()); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	metrics := []computev1.Metric{computev1.Metric_METRIC_SPEECH_SECONDS, computev1.Metric_METRIC_EMBED_TOKENS, computev1.Metric_METRIC_SEARCH_QUERIES}
	usage := make([]*computev1.Usage, len(metrics))
	for i, metric := range metrics {
		usage[i] = &computev1.Usage{Metric: metric, Used: s.used[metric], Limit: s.getLimit(metric)}
	}
	return connect.NewResponse(&computev1.ReadUsageResponse{Usage: usage, PeriodEnd: PeriodEnd}), nil
}
