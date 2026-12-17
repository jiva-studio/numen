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

func (l lengthOf) Transcribe(
	_ context.Context, call connection.Call, request *speech.TranscribeRequest, send func(*speech.TranscribeFrame) error,
) (*speech.TranscribeResult, error) {
	span := int64(len(request.GetSource()))
	if err := send(&speech.TranscribeFrame{DurationMs: span, Segments: []*speech.Segment{{EndMs: span, Text: call.Type}}}); err != nil {
		return nil, err
	}
	if l.err != nil {
		return nil, l.err
	}
	return &speech.TranscribeResult{UsedMs: span}, nil
}

func TestTranscribeAsksTheOperationOfTheProvider(t *testing.T) {
	provider := speech.Provide(nil, lengthOf{})

	frames, result, err := speechtest.Transcribe(t.Context(), provider, connection.Call{Type: "harbor"}, &speech.TranscribeRequest{Source: []byte("gull")})

	if err != nil || result.GetUsedMs() != 4 || len(frames) != 1 || frames[0].GetSegments()[0].GetText() != "harbor" {
		t.Errorf("Transcribe = %v, %v, %v, want one segment of 4 ms heard on harbor", frames, result, err)
	}
}

func TestTranscribeReturnsTheFramesAndTheErrorOfTheProvider(t *testing.T) {
	refused := connection.NewStopError(connection.ReasonRejectedKey)
	provider := speech.Provide(nil, lengthOf{err: refused})

	frames, _, err := speechtest.Transcribe(t.Context(), provider, connection.Call{}, &speech.TranscribeRequest{})

	if !errors.Is(err, refused) || len(frames) != 1 {
		t.Errorf("Transcribe = %v, %v, want the frame sent and the refusal of the provider", frames, err)
	}
}

func TestTranscribeOfAProviderWithoutTheOperationIsAnError(t *testing.T) {
	_, _, err := speechtest.Transcribe(t.Context(), connection.Provider{}, connection.Call{}, &speech.TranscribeRequest{})

	if err == nil {
		t.Error("Transcribe = nil, want an error for a provider that does not serve speech.transcribe")
	}
}
