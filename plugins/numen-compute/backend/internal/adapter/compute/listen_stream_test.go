package compute_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/ports"
)

const oggStream = "audio/ogg"

func openListen(t *testing.T, address string, stream dictation.Stream) (ports.ListenStream, error) {
	t.Helper()
	return compute.New(http.DefaultClient).OpenListen(t.Context(), address, token, stream)
}

func TestARecognitionAsksNova3WithInterimResultsAndTheLanguageOfTheStream(t *testing.T) {
	cases := map[string]struct {
		stream dictation.Stream
		want   map[string]string
	}{
		"any language": {
			stream: dictation.Stream{Format: oggStream, Language: ""},
			want:   map[string]string{"model": "nova-3", "interim_results": "true", "smart_format": "true", "language": "multi", "endpointing": "100", "encoding": ""},
		},
		"one language": {
			stream: dictation.Stream{Format: oggStream, Language: "de"},
			want:   map[string]string{"language": "de", "endpointing": "", "encoding": ""},
		},
		"raw samples": {
			stream: dictation.Stream{Format: "audio/x-raw; format=S16LE; rate=16000", Language: ""},
			want:   map[string]string{"encoding": "linear16", "sample_rate": "16000", "channels": "1"},
		},
		"raw stereo samples": {
			stream: dictation.Stream{Format: "audio/x-raw; format=S16LE; rate=48000; channels=2", Language: ""},
			want:   map[string]string{"encoding": "linear16", "sample_rate": "48000", "channels": "2"},
		},
	}
	for name, one := range cases {
		_, fake, address := newServerAndAddress(t)

		listen, err := openListen(t, address, one.stream)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := listen.Finish(t.Context()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for {
			if _, err := listen.Receive(t.Context()); err != nil {
				break
			}
		}
		if err := listen.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}

		if bearers := fake.ListBearers(); len(bearers) != 1 || bearers[0].Authorization != "Bearer "+token {
			t.Errorf("%s: bearers %v, want the session once", name, bearers)
		}
		streams := fake.ListListenStreams()
		if len(streams) != 1 {
			t.Fatalf("%s: %d recognitions, want one", name, len(streams))
		}
		for key, value := range one.want {
			if got := streams[0].Query.Get(key); got != value {
				t.Errorf("%s: %s = %q, want %q", name, key, got, value)
			}
		}
	}
}

func TestARecognitionOfSoundItCannotDescribeIsRefusedBeforeItOpens(t *testing.T) {
	for _, format := range []string{"", "audio/x-raw; format=F32LE; rate=16000", "audio/x-raw; format=S16LE"} {
		_, fake, address := newServerAndAddress(t)

		_, err := openListen(t, address, dictation.Stream{Format: format, Language: ""})

		if !errors.Is(err, dictation.ErrUnsupportedFormat) || len(fake.ListListenStreams()) != 0 {
			t.Errorf("%q: err = %v, %d recognitions, want ErrUnsupportedFormat and none", format, err, len(fake.ListListenStreams()))
		}
	}
}

func TestARecognitionReadsTheErrorStatusOfTheServer(t *testing.T) {
	_, fake, address := newServerAndAddress(t)
	server := compute.New(http.DefaultClient)

	fake.AnswerUnauthorized(fakecompute.ListenPath)
	_, refused := server.OpenListen(t.Context(), address, token, dictation.Stream{Format: oggStream, Language: ""})
	fake.SetLimitCode(fakecompute.LimitReached)
	_, overLimit := server.OpenListen(t.Context(), address, token, dictation.Stream{Format: oggStream, Language: ""})

	if !errors.Is(refused, session.ErrUnauthenticated) {
		t.Errorf("an answer 401 gave %v, want ErrUnauthenticated", refused)
	}
	if _, isLimit := errors.AsType[session.LimitReachedError](overLimit); !isLimit {
		t.Errorf("a recognition over the limit gave %v, want a LimitReachedError", overLimit)
	}
}

func answerWithWrongAcceptKey(t *testing.T) string {
	t.Helper()
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		conn, buffered, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer closeQuietly(conn)
		answer := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: not-the-key\r\n\r\n"
		if _, err := buffered.WriteString(answer); err != nil {
			return
		}
		if err := buffered.Flush(); err != nil {
			return
		}
	}))
	t.Cleanup(answering.Close)
	return answering.URL
}

func closeQuietly(conn net.Conn) {
	if err := conn.Close(); err != nil {
		return
	}
}

func TestARecognitionThatCannotOpenIsUnreachableOrTheCancel(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	for name, address := range map[string]string{"a server that is gone": gone.URL, "a failed handshake": answerWithWrongAcceptKey(t)} {
		if _, err := openListen(t, address, dictation.Stream{Format: oggStream, Language: ""}); !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want ErrUnreachable", name, err)
		}
	}
	_, _, address := newServerAndAddress(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := compute.New(http.DefaultClient).OpenListen(ctx, address, token, dictation.Stream{Format: oggStream, Language: ""})

	if !errors.Is(err, context.Canceled) || errors.Is(err, session.ErrUnreachable) {
		t.Errorf("a canceled recognition gave %v, want the cancel alone", err)
	}
}

func TestAClosedRecognitionSendsAndReceivesNothing(t *testing.T) {
	_, _, address := newServerAndAddress(t)
	listen, err := openListen(t, address, dictation.Stream{Format: oggStream, Language: ""})
	if err != nil {
		t.Fatal(err)
	}

	if err := listen.Close(); err != nil {
		t.Fatal(err)
	}

	if err := listen.Send(t.Context(), []byte("OggS")); !errors.Is(err, session.ErrUnreachable) {
		t.Errorf("Send gave %v, want ErrUnreachable", err)
	}
	if err := listen.Finish(t.Context()); !errors.Is(err, session.ErrUnreachable) {
		t.Errorf("Finish gave %v, want ErrUnreachable", err)
	}
	if _, err := listen.Receive(t.Context()); !errors.Is(err, session.ErrUnreachable) {
		t.Errorf("Receive gave %v, want ErrUnreachable", err)
	}
	if err := listen.Close(); err == nil {
		t.Error("a second Close gave no error")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := listen.Send(ctx, []byte("OggS")); !errors.Is(err, context.Canceled) || errors.Is(err, session.ErrUnreachable) {
		t.Errorf("a canceled Send gave %v, want the cancel alone", err)
	}
}

func answerAndCloseNormally(t *testing.T, messages ...websocket.MessageType) string {
	t.Helper()
	bodies := []string{
		`{"type":"Results","is_final":true,"channel":{"alternatives":[{"transcript":"sent as binary"}]}}`,
		`{"type":"Metadata"}`,
		`not json`,
		`{"type":"Results","is_final":false,"channel":{"alternatives":[]}}`,
		`{"type":"Results","is_final":true,"channel":{"alternatives":[{"transcript":"Low tide."},{"transcript":"Load tide."}]}}`,
	}
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		for i, kind := range messages {
			if err := conn.Write(ctx, kind, []byte(bodies[i])); err != nil {
				return
			}
		}
		if err := conn.Close(websocket.StatusNormalClosure, ""); err != nil {
			return
		}
	}))
	t.Cleanup(answering.Close)
	return answering.URL
}

func TestARecognitionReturnsTheTextsOfItsResultsAndSkipsTheOtherMessages(t *testing.T) {
	text, binary := websocket.MessageText, websocket.MessageBinary
	listen, err := openListen(t, answerAndCloseNormally(t, binary, text, text, text, text), dictation.Stream{Format: oggStream, Language: ""})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listen.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})

	var got []dictation.Transcript
	for {
		heard, err := listen.Receive(t.Context())
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, heard)
	}

	want := []dictation.Transcript{{Text: "", IsFinal: false}, {Text: "Low tide.", IsFinal: true}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("transcripts = %+v, want %+v", got, want)
	}
}

func TestARecognitionOpensOverHTTPS(t *testing.T) {
	fake := fakecompute.New()
	answering := httptest.NewTLSServer(fake)
	t.Cleanup(answering.Close)

	listen, err := compute.New(answering.Client()).OpenListen(t.Context(), answering.URL, token, dictation.Stream{Format: oggStream, Language: ""})
	if err != nil {
		t.Fatal(err)
	}

	if err := listen.Close(); err != nil {
		t.Error(err)
	}
	if len(fake.ListListenStreams()) != 1 {
		t.Errorf("%d recognitions, want one", len(fake.ListListenStreams()))
	}
}

func answerAndCloseAtTheLimit(t *testing.T) string {
	t.Helper()
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		for _, message := range []string{
			`{"type":"LimitWarning","seconds_left":60}`,
			`{"type":"Results","is_final":true,"channel":{"alternatives":[{"transcript":"Low tide."}]}}`,
		} {
			if err := conn.Write(r.Context(), websocket.MessageText, []byte(message)); err != nil {
				return
			}
		}
		if err := conn.Close(websocket.StatusNormalClosure, "LIMIT_REACHED"); err != nil {
			return
		}
	}))
	t.Cleanup(answering.Close)
	return answering.URL
}

func TestARecognitionClosedAtTheLimitReturnsItsTextAndThenTheLimit(t *testing.T) {
	listen, err := openListen(t, answerAndCloseAtTheLimit(t), dictation.Stream{Format: oggStream, Language: ""})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listen.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})

	heard, err := listen.Receive(t.Context())
	if err != nil || heard != (dictation.Transcript{Text: "Low tide.", IsFinal: true}) {
		t.Fatalf("heard %+v, %v, want the text before the close", heard, err)
	}
	_, err = listen.Receive(t.Context())

	if limit, isLimit := errors.AsType[session.LimitReachedError](err); !isLimit || limit != (session.LimitReachedError{}) {
		t.Errorf("err = %v, want the monthly limit without a time", err)
	}
}

func TestARecognitionClosedByTheServerForAPolicyKeepsItsCloseStatus(t *testing.T) {
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		if err := conn.Close(websocket.StatusPolicyViolation, "the limit is reached"); err != nil {
			return
		}
	}))
	t.Cleanup(answering.Close)
	listen, err := openListen(t, answering.URL, dictation.Stream{Format: oggStream, Language: ""})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listen.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})

	_, err = listen.Receive(t.Context())

	if !errors.Is(err, session.ErrUnreachable) || websocket.CloseStatus(err) != websocket.StatusPolicyViolation {
		t.Errorf("err = %v, want ErrUnreachable with the close status of the server", err)
	}
}
