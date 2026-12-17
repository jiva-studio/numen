package computetest_test

import (
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/computeprotocol"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/computetest"
	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
	"github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1/computev1connect"
)

const token = "session-of-the-compute-plugin"

func newRequest[T any](message *T, bearer string) *connect.Request[T] {
	req := connect.NewRequest(message)
	req.Header().Set(computeprotocol.HeaderVersion, strconv.FormatUint(uint64(computeprotocol.Version), 10))
	req.Header().Set("Authorization", "Bearer "+bearer)
	return req
}

func readUsage(t *testing.T, server *computetest.Server) map[computev1.Metric]*computev1.Usage {
	t.Helper()
	client := computev1connect.NewUsageServiceClient(http.DefaultClient, server.URL)
	response, err := client.ReadUsage(t.Context(), newRequest(&computev1.ReadUsageRequest{}, token))
	if err != nil {
		t.Fatalf("ReadUsage: %v", err)
	}
	usage := map[computev1.Metric]*computev1.Usage{}
	for _, one := range response.Msg.GetUsage() {
		usage[one.GetMetric()] = one
	}
	return usage
}

func TestTranscribeFileAnswersWithTheTranscriptAndCountsItsSeconds(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetTranscript(
		&computev1.Segment{StartMs: 0, EndMs: 1200, Text: "Buy oat milk"},
		&computev1.Segment{StartMs: 1200, EndMs: 2500, Text: "and call the vet"},
	)
	client := computev1connect.NewSpeechServiceClient(http.DefaultClient, server.URL)

	response, err := client.TranscribeFile(t.Context(), newRequest(&computev1.TranscribeFileRequest{RequestId: "memo-1", Audio: []byte("RIFF")}, token))
	if err != nil {
		t.Fatalf("TranscribeFile: %v", err)
	}

	segments := response.Msg.GetSegments()
	if len(segments) != 2 || segments[0].GetText() != "Buy oat milk" || segments[1].GetText() != "and call the vet" {
		t.Errorf("segments = %v", segments)
	}
	if response.Msg.GetUsedMs() != 2500 {
		t.Errorf("used_ms = %d, want 2500", response.Msg.GetUsedMs())
	}
	if used := readUsage(t, server)[computev1.Metric_METRIC_SPEECH_SECONDS].GetUsed(); used != 3 {
		t.Errorf("speech seconds used = %d, want 3", used)
	}
}

func TestEmbedTextsReturnsAUnitVectorForEachTextInOrder(t *testing.T) {
	server := computetest.NewServer(t, token)
	client := computev1connect.NewEmbeddingServiceClient(http.DefaultClient, server.URL)
	texts := []string{"passage: The garden needs water", "passage: Notes on the lecture", "passage: The garden needs water"}

	response, err := client.EmbedTexts(t.Context(), newRequest(&computev1.EmbedTextsRequest{RequestId: "index-1", Texts: texts, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_PASSAGE}, token))
	if err != nil {
		t.Fatalf("EmbedTexts: %v", err)
	}

	vectors := response.Msg.GetVectors()
	if len(vectors) != 3 {
		t.Fatalf("got %d vectors for 3 texts", len(vectors))
	}
	for i, vector := range vectors {
		if len(vector.GetValues()) != computetest.Dimensions {
			t.Errorf("vector %d has %d values, want %d", i, len(vector.GetValues()), computetest.Dimensions)
		}
		var norm float64
		for _, value := range vector.GetValues() {
			norm += float64(value) * float64(value)
		}
		if math.Abs(norm-1) > 1e-5 {
			t.Errorf("vector %d has squared length %f, want 1", i, norm)
		}
	}
	if !slices.Equal(vectors[0].GetValues(), vectors[2].GetValues()) || slices.Equal(vectors[0].GetValues(), vectors[1].GetValues()) {
		t.Errorf("equal texts must have equal vectors and different texts different ones: %v", vectors)
	}
	if response.Msg.GetModel() != computetest.Model || response.Msg.GetUsedTokens() != 15 {
		t.Errorf("model = %q, used tokens = %d, want %q and 15", response.Msg.GetModel(), response.Msg.GetUsedTokens(), computetest.Model)
	}
	usage := readUsage(t, server)
	if usage[computev1.Metric_METRIC_EMBED_TOKENS].GetUsed() != 15 || usage[computev1.Metric_METRIC_SEARCH_QUERIES].GetUsed() != 0 {
		t.Errorf("usage = %v, want 15 embedding tokens and no query", usage)
	}
}

func TestEmbedTextsCountsAQueryForEachText(t *testing.T) {
	server := computetest.NewServer(t, token)
	client := computev1connect.NewEmbeddingServiceClient(http.DefaultClient, server.URL)

	queries := &computev1.EmbedTextsRequest{Texts: []string{"query: garden", "query: lecture notes"}, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_QUERY}
	_, err := client.EmbedTexts(t.Context(), newRequest(queries, token))
	if err != nil {
		t.Fatalf("EmbedTexts: %v", err)
	}

	usage := readUsage(t, server)
	if usage[computev1.Metric_METRIC_SEARCH_QUERIES].GetUsed() != 2 || usage[computev1.Metric_METRIC_EMBED_TOKENS].GetUsed() != 0 {
		t.Errorf("usage = %v, want 2 queries and no embedding token", usage)
	}
}

func TestACallOverTheLimitFailsUntilTheEndOfThePeriodAndSpendsNothing(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetLimit(computev1.Metric_METRIC_SEARCH_QUERIES, 2)
	client := computev1connect.NewEmbeddingServiceClient(http.DefaultClient, server.URL)

	_, err := client.EmbedTexts(t.Context(), newRequest(&computev1.EmbedTextsRequest{Texts: []string{"query: a", "query: b", "query: c"}, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_QUERY}, token))

	if connect.CodeOf(err) != connect.CodeResourceExhausted {
		t.Fatalf("err = %v, want RESOURCE_EXHAUSTED", err)
	}
	reached := readDetail[*computev1.LimitReached](t, err)
	usage := readUsage(t, server)[computev1.Metric_METRIC_SEARCH_QUERIES]
	if reached.GetMetric() != computev1.Metric_METRIC_SEARCH_QUERIES || reached.GetUntil() != computetest.PeriodEnd {
		t.Errorf("detail = %v, want search queries until %d", reached, computetest.PeriodEnd)
	}
	if usage.GetUsed() != 0 || usage.GetLimit() != 2 {
		t.Errorf("usage = %v, want 0 used of 2", usage)
	}
}

func TestACallWithAnotherBearerIsUnauthenticated(t *testing.T) {
	server := computetest.NewServer(t, token)
	client := computev1connect.NewUsageServiceClient(http.DefaultClient, server.URL)

	_, err := client.ReadUsage(t.Context(), newRequest(&computev1.ReadUsageRequest{}, "expired-session"))

	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("err = %v, want UNAUTHENTICATED", err)
	}
}

func TestACallOfAnotherVersionFailsBeforeItRuns(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetTranscript(&computev1.Segment{EndMs: 4000, Text: "Remind me tomorrow"})
	client := computev1connect.NewSpeechServiceClient(http.DefaultClient, server.URL)
	for _, header := range []string{"", "2", "one"} {
		req := newRequest(&computev1.TranscribeFileRequest{Audio: []byte("RIFF")}, token)
		req.Header().Set(computeprotocol.HeaderVersion, header)

		_, err := client.TranscribeFile(t.Context(), req)

		if connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Errorf("version %q: err = %v, want FAILED_PRECONDITION", header, err)
			continue
		}
		if got := readDetail[*computev1.UpdateRequired](t, err).GetServerVersion(); got != computeprotocol.Version {
			t.Errorf("version %q: server version = %d, want %d", header, got, computeprotocol.Version)
		}
	}
	if used := readUsage(t, server)[computev1.Metric_METRIC_SPEECH_SECONDS].GetUsed(); used != 0 {
		t.Errorf("speech seconds used = %d, want 0", used)
	}
}

func readDetail[T any](t *testing.T, err error) T {
	t.Helper()
	if failure, ok := errors.AsType[*connect.Error](err); ok {
		for _, detail := range failure.Details() {
			if value, valueErr := detail.Value(); valueErr == nil {
				if typed, ok := value.(T); ok {
					return typed
				}
			}
		}
	}
	var zero T
	t.Fatalf("err = %v has no %T detail", err, zero)
	return zero
}

func TestARetryWithTheSameRequestIDIsCountedOnce(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetTranscript(&computev1.Segment{EndMs: 2500, Text: "Water the garden"})
	server.SetLimit(computev1.Metric_METRIC_SPEECH_SECONDS, 3)
	server.SetLimit(computev1.Metric_METRIC_SEARCH_QUERIES, 1)
	speech := computev1connect.NewSpeechServiceClient(http.DefaultClient, server.URL)
	embedding := computev1connect.NewEmbeddingServiceClient(http.DefaultClient, server.URL)
	query := &computev1.EmbedTextsRequest{RequestId: "search-1", Texts: []string{"query: garden"}, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_QUERY}

	for range 2 {
		response, err := speech.TranscribeFile(t.Context(), newRequest(&computev1.TranscribeFileRequest{RequestId: "memo-1", Audio: []byte("RIFF")}, token))
		if err != nil || response.Msg.GetSegments()[0].GetText() != "Water the garden" {
			t.Fatalf("TranscribeFile: %v, %v", response, err)
		}
		if _, err := embedding.EmbedTexts(t.Context(), newRequest(query, token)); err != nil {
			t.Fatalf("EmbedTexts: %v", err)
		}
	}

	usage := readUsage(t, server)
	if usage[computev1.Metric_METRIC_SPEECH_SECONDS].GetUsed() != 3 || usage[computev1.Metric_METRIC_SEARCH_QUERIES].GetUsed() != 1 {
		t.Errorf("usage = %v, want 3 speech seconds and 1 query", usage)
	}
}

func TestAnEndedSessionIsUnauthenticatedAndTheNewOneIsAccepted(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetToken("renewed-session")
	client := computev1connect.NewUsageServiceClient(http.DefaultClient, server.URL)

	_, oldErr := client.ReadUsage(t.Context(), newRequest(&computev1.ReadUsageRequest{}, token))
	_, newErr := client.ReadUsage(t.Context(), newRequest(&computev1.ReadUsageRequest{}, "renewed-session"))

	if connect.CodeOf(oldErr) != connect.CodeUnauthenticated || newErr != nil {
		t.Errorf("the ended session gave %v and the new one %v, want UNAUTHENTICATED and an answer", oldErr, newErr)
	}
}

func TestEmbedTextsAnswersWithTheModelItIsGivenAndKeepsTheRequests(t *testing.T) {
	server := computetest.NewServer(t, token)
	server.SetModel("multilingual-reader", 70)
	client := computev1connect.NewEmbeddingServiceClient(http.DefaultClient, server.URL)
	texts := []string{"query: tide tables"}

	response, err := client.EmbedTexts(t.Context(), newRequest(&computev1.EmbedTextsRequest{RequestId: "q-1", Texts: texts, Purpose: computev1.EmbedPurpose_EMBED_PURPOSE_QUERY}, token))
	if err != nil {
		t.Fatalf("EmbedTexts: %v", err)
	}
	if _, err := client.EmbedTexts(t.Context(), newRequest(&computev1.EmbedTextsRequest{Texts: texts}, "expired-session")); err == nil {
		t.Fatal("a call with another bearer was answered")
	}

	values := response.Msg.GetVectors()[0].GetValues()
	var norm float64
	for _, value := range values {
		norm += float64(value) * float64(value)
	}
	if response.Msg.GetModel() != "multilingual-reader" || len(values) != 70 || math.Abs(norm-1) > 1e-5 {
		t.Errorf("model %q, %d values of norm %f, want multilingual-reader and 70 values of norm 1", response.Msg.GetModel(), len(values), norm)
	}
	if values[0] == values[32] && values[1] == values[33] {
		t.Errorf("the values past the first 32 repeat them")
	}
	requests := server.ListEmbedRequests()
	if len(requests) != 1 || requests[0].GetRequestId() != "q-1" || !slices.Equal(requests[0].GetTexts(), texts) {
		t.Errorf("kept requests %v, want the one with the accepted bearer", requests)
	}
}
