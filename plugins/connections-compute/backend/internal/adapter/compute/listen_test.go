package compute_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/fakecompute"
)

func TestTranscribeRecordingReturnsTheUtterancesInMilliseconds(t *testing.T) {
	server, fake, address := newServerAndAddress(t)
	fake.SetUtterances([]fakecompute.Utterance{
		{Start: 0.5, End: 1.25, Transcript: "Low tide at noon."},
		{Start: 1.9, End: 3.25, Transcript: "Высокая вода к вечеру."},
	})

	cues, err := server.TranscribeRecording(t.Context(), address, token, transcript.Recording{Content: []byte("OggS a voice memo"), ContentType: "audio/ogg"})

	want := []transcript.Cue{{Text: "Low tide at noon.", From: 500, To: 1250}, {Text: "Высокая вода к вечеру.", From: 1900, To: 3250}}
	if err != nil || !slices.Equal(cues, want) {
		t.Fatalf("cues = %+v, %v, want %+v", cues, err, want)
	}
	sent := fake.ListListenRequests()
	if len(sent) != 1 || string(sent[0].Body) != "OggS a voice memo" || sent[0].ContentType != "audio/ogg" || sent[0].Query.Get("smart_format") != "true" {
		t.Errorf("the server got %+v", sent)
	}
}

func TestTranscribeRecordingReturnsErrUnauthenticatedAndLimitReachedError(t *testing.T) {
	server, fake, address := newServerAndAddress(t)
	fake.SetTokenLimit(0)
	recording := transcript.Recording{Content: []byte("RIFF a field recording"), ContentType: "audio/vnd.wave"}

	_, refused := server.TranscribeRecording(t.Context(), address, "ended-session", recording)
	_, overLimit := server.TranscribeRecording(t.Context(), address, token, recording)

	if !errors.Is(refused, session.ErrUnauthenticated) {
		t.Errorf("another token gave %v, want ErrUnauthenticated", refused)
	}
	limit, isLimit := errors.AsType[session.LimitReachedError](overLimit)
	if !isLimit || !limit.Until.Equal(time.Unix(fakecompute.LimitEnd, 0)) {
		t.Errorf("a call over the limit gave %v, want a LimitReachedError until the end of the limit", overLimit)
	}
}
