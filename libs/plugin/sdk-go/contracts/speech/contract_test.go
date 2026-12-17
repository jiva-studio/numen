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

// listener answers every recording as 4 seconds with two segments, sent one frame each after the frame of
// the length, and keeps the request it was given. err fails the call after the frames of sent.
type listener struct {
	request *speech.TranscribeRequest
	sent    int
	err     error
}

func (l *listener) Transcribe(
	_ context.Context, _ connection.Call, request *speech.TranscribeRequest, send func(*speech.TranscribeFrame) error,
) (*speech.TranscribeResult, error) {
	l.request = request
	frames := []*speech.TranscribeFrame{
		{DurationMs: 4000},
		{DurationMs: 4000, Segments: []*speech.Segment{{StartMs: 0, EndMs: 1800, Text: "The ferry leaves at noon."}}},
		{DurationMs: 4000, Segments: []*speech.Segment{{StartMs: 2100, EndMs: 3900, Text: "Bring a coat."}}},
	}
	for i, frame := range frames {
		if l.err != nil && i == l.sent {
			return nil, l.err
		}
		if err := send(frame); err != nil {
			return nil, err
		}
	}
	if l.err != nil {
		return nil, l.err
	}
	return &speech.TranscribeResult{UsedMs: 4000}, nil
}

func newFerryRequest() *speech.TranscribeRequest {
	return &speech.TranscribeRequest{Source: []byte("RIFF ferry"), Language: "auto", Format: "audio/vnd.wave", SampleRate: 16000, MaxMs: 60000}
}

func newFerryCaller(heard *listener) connection.Caller {
	return llmtest.NewCaller(speech.Provide(nil, heard), connection.Call{ConnectionID: "parakeet", Type: "local-parakeet"})
}

func readTexts(t *testing.T, stream *speech.TranscribeStream) (durations []int64, texts []string) {
	t.Helper()
	for stream.Next() {
		durations = append(durations, stream.Frame().GetDurationMs())
		for _, segment := range stream.Frame().GetSegments() {
			texts = append(texts, segment.GetText())
		}
	}
	return durations, texts
}

func TestTranscribeReadsTheSegmentsFrameByFrame(t *testing.T) {
	ferry := newFerryRequest()
	heard := &listener{}

	stream, err := speech.Transcribe(t.Context(), newFerryCaller(heard), ferry, connection.PriorityBackground)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeStream(t, stream) })
	durations, texts := readTexts(t, stream)

	if err := stream.Err(); err != nil {
		t.Fatal(err)
	}
	if len(durations) != 3 || durations[0] != 4000 || len(texts) != 2 || texts[0] != "The ferry leaves at noon." || texts[1] != "Bring a coat." {
		t.Errorf("frames of %v ms with %q, want three frames of 4000 ms with the two segments", durations, texts)
	}
	if !proto.Equal(heard.request, ferry) {
		t.Errorf("the transcriber was asked %v, want %v", heard.request, ferry)
	}
}

func TestTranscribeEndsWithTheFailureOfTheRowBeforeTheFirstFrame(t *testing.T) {
	heard := &listener{err: connection.NewTryNextError(connection.ReasonRateLimited, 0)}

	stream, err := speech.Transcribe(t.Context(), newFerryCaller(heard), newFerryRequest(), connection.PriorityInteractive)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeStream(t, stream) })
	_, texts := readTexts(t, stream)

	var failed *connection.AllFailedError
	if !errors.As(stream.Err(), &failed) || failed.Failures[0].Code != connection.ReasonRateLimited || len(texts) != 0 {
		t.Errorf("Err = %v after %q, want the rate limit of the row", stream.Err(), texts)
	}
}

func TestTranscribeKeepsTheSegmentsSentBeforeAFailure(t *testing.T) {
	heard := &listener{sent: 2, err: connection.NewStopError(connection.ReasonUnavailable)}

	stream, err := speech.Transcribe(t.Context(), newFerryCaller(heard), newFerryRequest(), connection.PriorityBackground)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeStream(t, stream) })
	_, texts := readTexts(t, stream)

	if stream.Err() == nil || len(texts) != 1 || texts[0] != "The ferry leaves at noon." {
		t.Errorf("Err = %v after %q, want the failure after the first segment", stream.Err(), texts)
	}
}

// garbled sends one data frame that is no frame of the contract.
type garbled struct{}

func (garbled) Call(ctx context.Context, operation string, _ []byte, priority connection.Priority) (connection.Frames, error) {
	provider := connection.Provider{operation: func(_ context.Context, _ connection.Call, _ []byte, send func([]byte) error) ([]byte, error) {
		return nil, send([]byte{0xff})
	}}
	return llmtest.NewCaller(provider, connection.Call{}).Call(ctx, operation, nil, priority)
}

func TestTranscribeFailsOnAFrameThatIsNoMessageOfTheContract(t *testing.T) {
	stream, err := speech.Transcribe(t.Context(), garbled{}, newFerryRequest(), connection.PriorityBackground)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeStream(t, stream) })

	if stream.Next() || stream.Err() == nil {
		t.Errorf("Next read a frame of %v, Err = %v, want the frame refused", stream.Frame(), stream.Err())
	}
}

func TestProvideSendsTheResultAsTheLastFrameAfterTheSegments(t *testing.T) {
	frames, result, err := speechtest.Transcribe(t.Context(), speech.Provide(nil, &listener{}), connection.Call{Type: "local-parakeet"}, newFerryRequest())

	if err != nil || len(frames) != 3 || len(frames[0].GetSegments()) != 0 || result.GetUsedMs() != 4000 {
		t.Errorf("Transcribe = %v, %v, %v, want three frames, the first of the length alone, and 4000 ms used", frames, result, err)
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

func TestProvideEndsTheCallWhenAFrameCannotBeSent(t *testing.T) {
	gone := errors.New("the stream is gone")
	served := speech.Provide(nil, &listener{})[speech.OperationTranscribe]
	payload, err := proto.Marshal(newFerryRequest())
	if err != nil {
		t.Fatal(err)
	}

	_, err = served(t.Context(), connection.Call{}, payload, func([]byte) error { return gone })

	if !errors.Is(err, gone) {
		t.Errorf("served = %v, want the error of the send", err)
	}
}

func TestProvideKeepsTheOtherOperationsOfTheProvider(t *testing.T) {
	other := func(context.Context, connection.Call, []byte, func([]byte) error) ([]byte, error) { return nil, nil }

	provider := speech.Provide(connection.Provider{connection.OperationDetected: other}, &listener{})

	if len(provider) != 2 || provider[speech.OperationTranscribe] == nil || provider[connection.OperationDetected] == nil {
		t.Errorf("provider serves %d operations, want %s and %s", len(provider), speech.OperationTranscribe, connection.OperationDetected)
	}
}

func closeStream(t *testing.T, stream *speech.TranscribeStream) {
	t.Helper()
	if err := stream.Close(); err != nil {
		t.Error(err)
	}
}
