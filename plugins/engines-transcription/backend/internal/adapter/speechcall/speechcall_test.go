package speechcall_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/speechcall"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
)

// harbor answers every recording as 9 seconds and sends the length, then one frame for each of three
// segments. failAt fails the call before the frame of that index; sendsNothing answers with no frame.
type harbor struct {
	failAt       int
	failure      error
	sendsNothing bool
	request      *speech.TranscribeRequest
}

func (h *harbor) Transcribe(
	_ context.Context, _ connection.Call, request *speech.TranscribeRequest, send func(*speech.TranscribeFrame) error,
) (*speech.TranscribeResult, error) {
	h.request = request
	if h.sendsNothing {
		return &speech.TranscribeResult{UsedMs: 9000}, nil
	}
	frames := []*speech.TranscribeFrame{
		{DurationMs: 9000},
		{DurationMs: 9000, Segments: []*speech.Segment{{StartMs: 0, EndMs: 1800, Text: "The ferry leaves at noon."}}},
		{DurationMs: 9000, Segments: []*speech.Segment{{StartMs: 2100, EndMs: 3900, Text: "Bring a coat."}, {StartMs: 4200, EndMs: 8800, Text: "The wind turns at dusk."}}},
	}
	for i, frame := range frames {
		if h.failure != nil && i == h.failAt {
			return nil, h.failure
		}
		if err := send(frame); err != nil {
			return nil, err
		}
	}
	return &speech.TranscribeResult{UsedMs: 9000}, nil
}

func newRecognizer(h *harbor) *speechcall.Recognizer {
	return speechcall.New(llmtest.NewCaller(speech.Provide(nil, h), connection.Call{ConnectionID: "local-parakeet/Local Parakeet", Type: "local-parakeet"}))
}

func open(t *testing.T, r *speechcall.Recognizer) ports.Recording {
	t.Helper()
	recording, err := r.Open(t.Context(), []byte("RIFF harbor"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := recording.Close(); err != nil {
			t.Error(err)
		}
	})
	return recording
}

func readWords(t *testing.T, r *speechcall.Recognizer, recording ports.Recording, from, count int) [][]string {
	t.Helper()
	var batches [][]string
	for {
		segments, err := recording.GetSegments(t.Context(), from, count)
		if err != nil {
			t.Fatal(err)
		}
		if len(segments) == 0 {
			return batches
		}
		var words []string
		for _, audio := range segments {
			heard, err := r.Transcribe(t.Context(), audio)
			if err != nil {
				t.Fatal(err)
			}
			words = append(words, heard)
			from = audio.To
		}
		batches = append(batches, words)
	}
}

func TestARecordingIsTheLengthAndTheSegmentsOfTheCallInBatches(t *testing.T) {
	h := &harbor{}
	r := newRecognizer(h)

	recording := open(t, r)
	batches := readWords(t, r, recording, 0, 2)

	if recording.GetDuration() != 9000 {
		t.Errorf("GetDuration = %d, want 9000", recording.GetDuration())
	}
	want := [][]string{{"The ferry leaves at noon.", "Bring a coat."}, {"The wind turns at dusk."}}
	if !slices.EqualFunc(batches, want, slices.Equal) {
		t.Errorf("batches %q, want %q", batches, want)
	}
	if string(h.request.GetSource()) != "RIFF harbor" || h.request.GetLanguage() != "auto" {
		t.Errorf("the provider was asked %v, want the recording with the language auto", h.request)
	}
}

func TestARecordingReadFromAPointSkipsTheSegmentsBeforeIt(t *testing.T) {
	r := newRecognizer(&harbor{})

	batches := readWords(t, r, open(t, r), 3900, 0)

	want := [][]string{{"The wind turns at dusk."}}
	if !slices.EqualFunc(batches, want, slices.Equal) {
		t.Errorf("batches %q, want %q", batches, want)
	}
}

func TestOpenReturnsTheFailureOfTheRowsBeforeTheFirstFrame(t *testing.T) {
	r := newRecognizer(&harbor{failAt: 0, failure: connection.NewTryNextError(connection.ReasonUnavailable, 0)})

	_, err := r.Open(t.Context(), []byte("RIFF harbor"))

	if failed, isAllFailed := errors.AsType[*connection.AllFailedError](err); !isAllFailed || len(failed.Failures) != 1 {
		t.Errorf("Open = %v, want the failure of every row", err)
	}
}

func TestOpenOfACallWithNoFrameIsErrNoLength(t *testing.T) {
	r := newRecognizer(&harbor{sendsNothing: true})

	_, err := r.Open(t.Context(), []byte("RIFF harbor"))

	if !errors.Is(err, speechcall.ErrNoLength) {
		t.Errorf("Open = %v, want ErrNoLength", err)
	}
}

func TestGetSegmentsReturnsTheFailureAfterTheSegmentsBeforeIt(t *testing.T) {
	r := newRecognizer(&harbor{failAt: 2, failure: connection.NewStopError(connection.ReasonUnavailable)})
	recording := open(t, r)

	first, err := recording.GetSegments(t.Context(), 0, 1)
	if err != nil || len(first) != 1 || first[0].To != 1800 {
		t.Fatalf("GetSegments = %v, %v, want the first segment", first, err)
	}
	_, err = recording.GetSegments(t.Context(), 1800, 1)

	if err == nil {
		t.Error("GetSegments = nil, want the failure of the call")
	}
}

func TestTranscribeOfASegmentNoFrameCarriedIsAnError(t *testing.T) {
	r := newRecognizer(&harbor{})
	recording := open(t, r)
	segments, err := recording.GetSegments(t.Context(), 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Transcribe(t.Context(), segments[0]); err != nil {
		t.Fatal(err)
	}

	if _, err := r.Transcribe(t.Context(), segments[0]); err == nil {
		t.Error("Transcribe of a segment the second time = nil, want an error")
	}
}

func TestGetSegmentsReturnsTheSegmentsBeforeAFailureFirst(t *testing.T) {
	r := newRecognizer(&harbor{failAt: 2, failure: connection.NewStopError(connection.ReasonUnavailable)})
	recording := open(t, r)

	before, err := recording.GetSegments(t.Context(), 0, 16)
	if err != nil || len(before) != 1 || before[0].To != 1800 {
		t.Fatalf("GetSegments = %v, %v, want the one segment before the failure", before, err)
	}
	_, err = recording.GetSegments(t.Context(), 1800, 16)

	if err == nil {
		t.Error("GetSegments after the segments = nil, want the failure of the call")
	}
}

// echo answers every recording with two segments of the same span.
type echo struct{}

func (echo) Transcribe(
	_ context.Context, _ connection.Call, _ *speech.TranscribeRequest, send func(*speech.TranscribeFrame) error,
) (*speech.TranscribeResult, error) {
	err := send(&speech.TranscribeFrame{DurationMs: 2000, Segments: []*speech.Segment{
		{StartMs: 0, EndMs: 1000, Text: "Hello."}, {StartMs: 0, EndMs: 1000, Text: "Hello again."},
	}})
	return &speech.TranscribeResult{UsedMs: 2000}, err
}

func TestSegmentsOfOneSpanAreTranscribedInTheOrderOfTheFrames(t *testing.T) {
	r := speechcall.New(llmtest.NewCaller(speech.Provide(nil, echo{}), connection.Call{Type: "local-parakeet"}))

	batches := readWords(t, r, open(t, r), 0, 0)

	want := [][]string{{"Hello.", "Hello again."}}
	if !slices.EqualFunc(batches, want, slices.Equal) {
		t.Errorf("batches %q, want %q", batches, want)
	}
}
