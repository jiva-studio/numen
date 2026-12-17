package speechtest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech/speechtest"
)

// lengthOf answers one segment that spans as many milliseconds as the recording has bytes.
type lengthOf struct{ err error }

func (l lengthOf) Transcribe(_ context.Context, call connection.Call, request *speech.TranscribeRequest) (*speech.TranscribeResult, error) {
	if l.err != nil {
		return nil, l.err
	}
	span := int64(len(request.GetSource()))
	return &speech.TranscribeResult{Segments: []*speech.Segment{{EndMs: span, Text: call.Type}}, UsedMs: span}, nil
}

func TestTranscribeAsksTheOperationOfTheProvider(t *testing.T) {
	provider := speech.Provide(nil, lengthOf{})

	result, err := speechtest.Transcribe(t.Context(), provider, connection.Call{Type: "harbor"}, &speech.TranscribeRequest{Source: []byte("gull")})

	if err != nil || result.GetUsedMs() != 4 || result.GetSegments()[0].GetText() != "harbor" {
		t.Errorf("Transcribe = %v, %v, want one segment of 4 ms heard on harbor", result, err)
	}
}

func TestTranscribeReturnsTheErrorOfTheProvider(t *testing.T) {
	refused := connection.NewStopError(connection.ReasonRejectedKey)
	provider := speech.Provide(nil, lengthOf{err: refused})

	_, err := speechtest.Transcribe(t.Context(), provider, connection.Call{}, &speech.TranscribeRequest{})

	if !errors.Is(err, refused) {
		t.Errorf("Transcribe = %v, want the refusal of the provider", err)
	}
}

func TestTranscribeOfAProviderWithoutTheOperationIsAnError(t *testing.T) {
	_, err := speechtest.Transcribe(t.Context(), connection.Provider{}, connection.Call{}, &speech.TranscribeRequest{})

	if err == nil {
		t.Error("Transcribe = nil, want an error for a provider that does not serve speech.transcribe")
	}
}
