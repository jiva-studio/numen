package compute_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/computeprotocol/computetest"
	computev1 "github.com/jiva-studio/numen/libs/shared/computeprotocol/gen/numen/compute/v1"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/recording"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/internal/adapter/compute"
)

const token = "session-1"

func newServer(t *testing.T) (*compute.Server, *computetest.Server) {
	t.Helper()
	stand := computetest.NewServer(t, token)
	return compute.New(func() string { return stand.URL }, http.DefaultClient), stand
}

func TestEmbedTextsSendsTheBatchAndReturnsTheVectorsOfTheModel(t *testing.T) {
	server, stand := newServer(t)

	vectors, err := server.EmbedTexts(t.Context(), token, embedding.Batch{RequestID: "index-1", Purpose: embedding.PurposeQuery, Texts: []string{"query: tide"}})

	if err != nil || vectors.Model != computetest.Model || len(vectors.Vectors) != 1 || len(vectors.Vectors[0]) != computetest.Dimensions {
		t.Fatalf("vectors = %+v, %v", vectors, err)
	}
	if sent := stand.ListEmbedRequests(); len(sent) != 1 || sent[0].GetPurpose() != computev1.EmbedPurpose_EMBED_PURPOSE_QUERY || sent[0].GetRequestId() != "index-1" {
		t.Errorf("the stand-in got %v", sent)
	}
}

func TestTranscribeFileReturnsTheSegmentsInDurations(t *testing.T) {
	server, stand := newServer(t)
	stand.SetTranscript(&computev1.Segment{StartMs: 200, EndMs: 1700, Text: "Call the plumber"})

	transcript, err := server.TranscribeFile(t.Context(), token, recording.Recording{RequestID: "memo-1", Audio: []byte("RIFF")})

	if err != nil || len(transcript.Segments) != 1 || transcript.Used != 1700*time.Millisecond {
		t.Fatalf("transcript = %+v, %v", transcript, err)
	}
	if one := transcript.Segments[0]; one.Start != 200*time.Millisecond || one.End != 1700*time.Millisecond || one.Text != "Call the plumber" {
		t.Errorf("segment = %+v", one)
	}
}

func TestTheRefusalsOfTheServerAreTheErrorsOfTheSession(t *testing.T) {
	server, stand := newServer(t)
	stand.SetLimit(computev1.Metric_METRIC_EMBED_TOKENS, 0)
	batch := embedding.Batch{Purpose: embedding.PurposePassage, Texts: []string{"passage: tide"}}

	_, refused := server.EmbedTexts(t.Context(), "ended-session", batch)
	_, overLimit := server.EmbedTexts(t.Context(), token, batch)

	if !errors.Is(refused, session.ErrUnauthenticated) {
		t.Errorf("another token gave %v, want ErrUnauthenticated", refused)
	}
	limit, isLimit := errors.AsType[session.LimitReachedError](overLimit)
	if !isLimit || !limit.Until.Equal(time.Unix(computetest.PeriodEnd, 0)) {
		t.Errorf("a call over the limit gave %v, want a LimitReachedError until the end of the period", overLimit)
	}
}

func TestAnAddressInClearTextToAnotherHostSendsNothing(t *testing.T) {
	for _, address := range []string{"http://compute.example.org", "", "ftp://localhost"} {
		server := compute.New(func() string { return address }, http.DefaultClient)

		_, err := server.EmbedTexts(t.Context(), token, embedding.Batch{Texts: []string{"passage: tide"}})

		if !errors.Is(err, session.ErrInsecureAddress) {
			t.Errorf("%q gave %v, want ErrInsecureAddress", address, err)
		}
	}
}
