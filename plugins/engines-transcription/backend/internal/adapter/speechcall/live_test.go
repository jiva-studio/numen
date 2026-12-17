package speechcall_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/speechcall"
)

// liveCall is the core while a call runs: it runs the operation of provider in the background and passes
// on each data frame as the operation sends it, and its error once the frames end.
type liveCall struct{ provider connection.Provider }

func (c liveCall) Call(ctx context.Context, operation string, payload []byte, _ connection.Priority) (connection.Frames, error) {
	frames := &liveFrames{data: make(chan []byte), current: nil, err: nil}
	go func() {
		defer close(frames.data)
		_, frames.err = c.provider[operation](ctx, connection.Call{Type: "local-parakeet"}, payload, func(data []byte) error {
			select {
			case frames.data <- data:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	return frames, nil
}

type liveFrames struct {
	data    chan []byte
	current []byte
	err     error
}

func (f *liveFrames) Next() bool {
	data, isOpen := <-f.data
	f.current = data
	return isOpen
}

func (f *liveFrames) Data() []byte { return f.current }

func (*liveFrames) Done() []byte { return nil }

func (f *liveFrames) Err() error { return f.err }

func (*liveFrames) Close() error { return nil }

// slowHarbor sends the length and the first segment, then waits for heardAll before the last segment.
type slowHarbor struct{ heardAll chan struct{} }

func (h slowHarbor) Transcribe(
	ctx context.Context, _ connection.Call, _ *speech.TranscribeRequest, send func(*speech.TranscribeFrame) error,
) (*speech.TranscribeResult, error) {
	if err := send(&speech.TranscribeFrame{DurationMs: 9000}); err != nil {
		return nil, err
	}
	if err := send(&speech.TranscribeFrame{DurationMs: 9000, Segments: []*speech.Segment{{StartMs: 0, EndMs: 1800, Text: "The ferry leaves at noon."}}}); err != nil {
		return nil, err
	}
	select {
	case <-h.heardAll:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := send(&speech.TranscribeFrame{DurationMs: 9000, Segments: []*speech.Segment{{StartMs: 2100, EndMs: 3900, Text: "Bring a coat."}}}); err != nil {
		return nil, err
	}
	return &speech.TranscribeResult{UsedMs: 9000}, nil
}

func TestTheSegmentsOfACallAreReadWhileTheProviderRuns(t *testing.T) {
	heardAll := make(chan struct{})
	r := speechcall.New(liveCall{provider: speech.Provide(nil, slowHarbor{heardAll: heardAll})})
	recording := open(t, r)

	first, err := recording.GetSegments(t.Context(), 0, 1)

	if err != nil || len(first) != 1 || first[0].To != 1800 {
		t.Fatalf("GetSegments = %v, %v, want the first segment while the provider runs", first, err)
	}
	close(heardAll)
	rest, err := recording.GetSegments(t.Context(), 1800, 0)
	if err != nil || len(rest) != 1 || rest[0].To != 3900 {
		t.Errorf("GetSegments after the provider heard all = %v, %v, want the last segment", rest, err)
	}
}
