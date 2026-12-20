package service

import (
	"errors"
	"maps"
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech/speechtest"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/fakecompute"
)

const microphone = "audio/x-raw;format=S16LE;rate=16000;channels=1"

func (w world) say(id string, chunks ...string) {
	w.audio.OpenSession(id, microphone)
	for _, chunk := range chunks {
		w.audio.WriteAudio(id, []byte(chunk))
	}
	w.audio.CloseSession(id)
}

func (w world) dictate(t *testing.T, request *speech.DictateRequest) ([]*speech.DictateFrame, error) {
	t.Helper()
	return speechtest.Dictate(t.Context(), w.caller, request)
}

func TestTheServerGetsTheSoundOfTheSessionAndTheCallSendsInterimThenFinalText(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTranscripts(fakecompute.Transcript{Text: "tomato"}, fakecompute.Transcript{Text: "tomatoes", IsFinal: true})
	w.say("kitchen", "\x10\x00\x20\x00", "\x30\x00\x40\x00")

	frames, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})

	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 || frames[0].GetText() != "tomato" || frames[0].GetIsFinal() || frames[1].GetText() != "tomatoes" || !frames[1].GetIsFinal() {
		t.Fatalf("frames = %v, want the interim text, then the final one", frames)
	}
	streams := w.stand.ListListenStreams()
	if len(streams) != 1 || string(streams[0].Audio) != "\x10\x00\x20\x00\x30\x00\x40\x00" {
		t.Fatalf("the server heard %v, want the sound of the session in order", streams)
	}
	query := streams[0].Query
	if query.Get("encoding") != "linear16" || query.Get("sample_rate") != "16000" || query.Get("channels") != "1" ||
		query.Get("interim_results") != "true" || query.Get("language") != "multi" || query.Get("model") != "nova-3" {
		t.Errorf("query = %v", query)
	}
	if texts := streams[0].Texts; len(texts) != 1 || texts[0] != `{"type":"CloseStream"}` {
		t.Errorf("text messages = %q, want the end of the sound", texts)
	}
}

func TestADictationGoesToTheServerTheSessionWasOpenedForWhenTheServerChangesDuringTheSignIn(t *testing.T) {
	w, elsewhere, elsewhereURL := newWorldWhereTheServerChangesDuringTheSignIn(t)
	w.stand.SetTranscripts(fakecompute.Transcript{Text: "tomatoes", IsFinal: true})
	w.say("kitchen", "\x10\x00")

	_, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})

	if streams := elsewhere.ListListenStreams(); len(streams) != 0 {
		t.Errorf("the session opened for %s went to %s with %d recognitions, want none", w.standURL, elsewhereURL, len(streams))
	}
	if streams := w.stand.ListListenStreams(); err != nil || len(streams) != 1 {
		t.Errorf("err = %v after %d recognitions at the server the session was opened for, want one", err, len(streams))
	}
}

func TestTheLanguageOfTheRequestGoesToTheServer(t *testing.T) {
	w := newWorld(t, "session-1")
	w.say("kitchen", "\x10\x00")

	if _, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen", Language: "ru"}); err != nil {
		t.Fatal(err)
	}

	if got := w.stand.ListListenStreams()[0].Query.Get("language"); got != "ru" {
		t.Errorf("language = %q, want ru", got)
	}
}

func TestTheServerEndsAnUtteranceAfter100MillisecondsOfSilenceOnlyForSwitchingLanguages(t *testing.T) {
	sound := url.Values{
		"model": {"nova-3"}, "interim_results": {"true"}, "smart_format": {"true"},
		"encoding": {"linear16"}, "sample_rate": {"16000"}, "channels": {"1"},
	}
	for _, test := range []struct {
		name     string
		language string
		want     url.Values
	}{
		{"no language", "", url.Values{"language": {"multi"}, "endpointing": {"100"}}},
		{"multi", "multi", url.Values{"language": {"multi"}, "endpointing": {"100"}}},
		{"ru", "ru", url.Values{"language": {"ru"}}},
		{"en-US", "en-US", url.Values{"language": {"en-US"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := newWorld(t, "session-1")
			w.say("kitchen", "\x10\x00")

			if _, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen", Language: test.language}); err != nil {
				t.Fatal(err)
			}

			want := maps.Clone(sound)
			maps.Copy(want, test.want)
			if got := w.stand.ListListenStreams()[0].Query; !reflect.DeepEqual(got, want) {
				t.Errorf("query = %v, want %v", got, want)
			}
		})
	}
}

func TestASessionClosedBeforeAnySoundIsNoSpeech(t *testing.T) {
	w := newWorld(t, "session-1")
	w.say("kitchen")

	frames, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})

	if err != nil || len(frames) != 0 || len(w.stand.ListListenStreams()) != 0 {
		t.Fatalf("frames = %v, err = %v, streams = %d, want nothing", frames, err, len(w.stand.ListListenStreams()))
	}
}

func TestTheDictationSignsInAgainWhenTheServerRefusesTheSessionAtTheOpen(t *testing.T) {
	w := newWorld(t, "session-1", "session-2")
	w.stand.SetToken("session-2")
	w.stand.SetTranscripts(fakecompute.Transcript{Text: "tomatoes", IsFinal: true})
	w.say("kitchen", "\x10\x00")

	frames, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})

	if err != nil || len(frames) != 1 || w.signIn.CountSignIns() != 2 {
		t.Fatalf("frames = %v, err = %v after %d sign-ins, want the text after a second sign-in", frames, err, w.signIn.CountSignIns())
	}
}

func TestAReachedLimitAtTheOpenIsRateLimitedUntilTheResetOfTheServer(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTokenLimit(0)
	w.say("kitchen", "\x10\x00")

	_, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})

	failed, isAllFailed := errors.AsType[*connection.AllFailedError](err)
	if !isAllFailed || failed.Failures[0].Code != connection.ReasonRateLimited {
		t.Fatalf("err = %v, want the connection rate limited", err)
	}
	if want := time.Unix(fakecompute.LimitEnd, 0).Sub(w.now); failed.Failures[0].RetryAfter != want {
		t.Errorf("wait = %v, want %v", failed.Failures[0].RetryAfter, want)
	}
}

func TestASessionTheCoreDoesNotGiveStopsTheCall(t *testing.T) {
	w := newWorld(t, "session-1")

	_, err := w.dictate(t, &speech.DictateRequest{SourceId: "garden"})

	if stopped, isStopped := errors.AsType[*connection.StoppedError](err); !isStopped || stopped.Code != connection.ReasonInvalidRequest {
		t.Fatalf("err = %v, want the call stopped as an invalid request", err)
	}
	if len(w.stand.ListListenStreams()) != 0 {
		t.Error("the server was asked")
	}
}

func TestSoundInAFormatWithoutADeepgramEncodingStopsTheCall(t *testing.T) {
	w := newWorld(t, "session-1")
	w.audio.OpenSession("kitchen", "audio/x-raw;format=F32LE;rate=48000;channels=1")
	w.audio.WriteAudio("kitchen", []byte("\x00\x00\x80\x3f"))
	w.audio.CloseSession("kitchen")

	_, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})

	if stopped, isStopped := errors.AsType[*connection.StoppedError](err); !isStopped || stopped.Code != connection.ReasonInvalidRequest {
		t.Fatalf("err = %v, want the call stopped as an invalid request", err)
	}
}

func TestTheServerEndingTheRecognitionBeforeTheSoundEndsFailsTheCall(t *testing.T) {
	w := newWorld(t, "session-1")
	w.stand.SetTranscripts(fakecompute.Transcript{Text: "buy", IsLast: true})
	w.audio.OpenSession("kitchen", microphone)
	w.audio.WriteAudio("kitchen", []byte("\x10\x00\x20\x00"))

	_, err := w.dictate(t, &speech.DictateRequest{SourceId: "kitchen"})

	if failed, isAllFailed := errors.AsType[*connection.AllFailedError](err); !isAllFailed || failed.Failures[0].Code != connection.ReasonUnavailable {
		t.Fatalf("err = %v, want the connection unavailable", err)
	}
}
