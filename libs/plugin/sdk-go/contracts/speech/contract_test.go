package speech_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech/speechtest"
)

// listener answers every recording with two segments and keeps the request it was given.
type listener struct {
	request *speech.TranscribeRequest
	err     error
}

func (l *listener) Transcribe(_ context.Context, _ connection.Call, request *speech.TranscribeRequest) (*speech.TranscribeResult, error) {
	l.request = request
	if l.err != nil {
		return nil, l.err
	}
	return &speech.TranscribeResult{
		Segments: []*speech.Segment{{StartMs: 0, EndMs: 1800, Text: "The ferry leaves at noon."}, {StartMs: 2100, EndMs: 3900, Text: "Bring a coat."}},
		UsedMs:   4000,
	}, nil
}

func newFerryRequest() *speech.TranscribeRequest {
	return &speech.TranscribeRequest{Source: []byte("RIFF ferry"), Language: "auto", Format: "audio/vnd.wave", SampleRate: 16000, MaxMs: 60000}
}

func TestProvideAnswersTranscribeWithTheSegmentsOfTheTranscriber(t *testing.T) {
	ferry := newFerryRequest()
	heard := &listener{}

	result, err := speechtest.Transcribe(t.Context(), speech.Provide(nil, heard), connection.Call{Type: "local-parakeet"}, ferry)

	if err != nil {
		t.Fatal(err)
	}
	segments := result.GetSegments()
	if len(segments) != 2 || segments[1].GetText() != "Bring a coat." || segments[1].GetStartMs() != 2100 || segments[1].GetEndMs() != 3900 || result.GetUsedMs() != 4000 {
		t.Errorf("Transcribe = %v, want the two segments of the transcriber and 4000 ms used", result)
	}
	if !proto.Equal(heard.request, ferry) {
		t.Errorf("the transcriber was asked %v, want %v", heard.request, ferry)
	}
}

func TestProvideSendsTheResultAsTheLastFrameOfTheCall(t *testing.T) {
	caller := llmtest.NewCaller(speech.Provide(nil, &listener{}), connection.Call{ConnectionID: "parakeet", Type: "local-parakeet"})
	payload, err := proto.Marshal(newFerryRequest())
	if err != nil {
		t.Fatal(err)
	}

	frames, err := caller.Call(t.Context(), speech.OperationTranscribe, payload, connection.PriorityBackground)
	if err != nil {
		t.Fatal(err)
	}
	data, done, err := connection.Collect(frames)

	result := &speech.TranscribeResult{}
	if err != nil || len(data) != 0 || proto.Unmarshal(done, result) != nil || len(result.GetSegments()) != 2 {
		t.Errorf("frames = %d data, done %v, %v, want no data frame and the two segments as the done frame", len(data), result, err)
	}
}

func TestProvideAnswersTheFailureOfTheTranscriberAsTheFailureOfTheRow(t *testing.T) {
	caller := llmtest.NewCaller(speech.Provide(nil, &listener{err: connection.NewTryNextError(connection.ReasonRateLimited, 0)}), connection.Call{ConnectionID: "parakeet"})
	payload, err := proto.Marshal(newFerryRequest())
	if err != nil {
		t.Fatal(err)
	}

	frames, err := caller.Call(t.Context(), speech.OperationTranscribe, payload, connection.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = connection.Collect(frames)

	var failed *connection.AllFailedError
	if !errors.As(err, &failed) || failed.Failures[0].Code != connection.ReasonRateLimited {
		t.Errorf("Collect = %v, want the rate limit of the row", err)
	}
}

func TestProvideRefusesAPayloadThatIsNoRequest(t *testing.T) {
	heard := &listener{}
	served := speech.Provide(nil, heard)[speech.OperationTranscribe]

	_, err := served(t.Context(), connection.Call{}, []byte{0xff}, func([]byte) error { return nil })

	if !connection.IsStop(err) || heard.request != nil {
		t.Errorf("served = %v, request = %v, want a stop before the transcriber", err, heard.request)
	}
}

func TestProvideKeepsTheOtherOperationsOfTheProvider(t *testing.T) {
	other := func(context.Context, connection.Call, []byte, func([]byte) error) ([]byte, error) { return nil, nil }

	provider := speech.Provide(connection.Provider{connection.OperationDetected: other}, &listener{})

	if len(provider) != 2 || provider[speech.OperationTranscribe] == nil || provider[connection.OperationDetected] == nil {
		t.Errorf("provider serves %d operations, want %s and %s", len(provider), speech.OperationTranscribe, connection.OperationDetected)
	}
}
