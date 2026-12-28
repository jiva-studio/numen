package compute_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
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
	fake.AnswerUnauthorized(fakecompute.ListenPath)
	fake.SetLimitCode(fakecompute.LimitReached)
	recording := transcript.Recording{Content: []byte("RIFF a field recording"), ContentType: "audio/vnd.wave"}

	_, refused := server.TranscribeRecording(t.Context(), address, token, recording)
	_, overLimit := server.TranscribeRecording(t.Context(), address, token, recording)

	if !errors.Is(refused, session.ErrUnauthenticated) {
		t.Errorf("an answer 401 gave %v, want ErrUnauthenticated", refused)
	}
	limit, isLimit := errors.AsType[session.LimitReachedError](overLimit)
	if !isLimit || !limit.Until.Equal(time.Unix(fakecompute.LimitEnd, 0)) {
		t.Errorf("a call over the limit gave %v, want a LimitReachedError until the end of the limit", overLimit)
	}
}

func TestTheTranscriptAsksNova3InTheLanguageOfTheRecordingAndStartsNoCueBeforeZero(t *testing.T) {
	var query string
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		if _, err := w.Write([]byte(`{"results":{"utterances":[{"start":-0.5,"end":0.0004,"transcript":"Low tide."},{"start":1.0006,"end":2.9995,"transcript":"High water."}]}}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)

	cues, err := compute.New(http.DefaultClient).TranscribeRecording(t.Context(), answering.URL, token, transcript.Recording{Content: []byte("OggS"), ContentType: "audio/ogg", Language: "ru"})

	want := []transcript.Cue{{Text: "Low tide.", From: 0, To: 0}, {Text: "High water.", From: 1001, To: 3000}}
	if err != nil || !slices.Equal(cues, want) {
		t.Errorf("cues = %+v, %v, want %+v", cues, err, want)
	}
	if want := "language=ru&model=nova-3&smart_format=true&utterances=true"; query != want {
		t.Errorf("query = %q, want %q", query, want)
	}
	noResults := answerWith(t, http.StatusOK, `{}`)
	if _, err := compute.New(http.DefaultClient).TranscribeRecording(t.Context(), noResults, token, transcript.Recording{Content: []byte("OggS"), ContentType: "audio/ogg"}); err == nil {
		t.Error("an answer without results gave no error")
	}
}
