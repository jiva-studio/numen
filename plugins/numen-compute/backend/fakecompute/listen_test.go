package fakecompute_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/coder/websocket"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

type listenAnswer struct {
	Metadata struct {
		Duration float64 `json:"duration"`
	} `json:"metadata"`
	Results struct {
		Channels []struct {
			Alternatives []struct {
				Transcript string `json:"transcript"`
			} `json:"alternatives"`
		} `json:"channels"`
		Utterances []fakecompute.Utterance `json:"utterances"`
	} `json:"results"`
}

func postRecording(t *testing.T, server *fakecompute.Server, body io.Reader) (int, listenAnswer) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, fakecompute.ListenPath+"?model=nova-3", body)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "audio/ogg")
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	var answer listenAnswer
	if recorder.Code == http.StatusOK {
		if err := json.NewDecoder(recorder.Body).Decode(&answer); err != nil {
			t.Fatal(err)
		}
	}
	return recorder.Code, answer
}

func TestATranscriptLastsUntilTheLatestEndAndJoinsTheUtterances(t *testing.T) {
	server := fakecompute.New()
	server.SetUtterances([]fakecompute.Utterance{{Start: 0, End: 3.5, Transcript: "Low tide."}, {Start: 1, End: 2, Transcript: "High water."}})

	status, answer := postRecording(t, server, strings.NewReader("OggS a voice memo"))

	if status != http.StatusOK || answer.Metadata.Duration != 3.5 || len(answer.Results.Utterances) != 2 {
		t.Fatalf("status %d, answer %+v, want 200 lasting 3.5 s with both utterances", status, answer)
	}
	if got := answer.Results.Channels[0].Alternatives[0].Transcript; got != "Low tide. High water. " {
		t.Errorf("transcript = %q, want the utterances joined", got)
	}
	sent := server.ListListenRequests()
	if len(sent) != 1 || string(sent[0].Body) != "OggS a voice memo" || sent[0].ContentType != "audio/ogg" || sent[0].Query.Get("model") != "nova-3" {
		t.Errorf("kept %+v, want the recording, its type and its query", sent)
	}
}

func TestATranscriptOfNoSpeechLastsNothing(t *testing.T) {
	server := fakecompute.New()
	server.SetUtterances(nil)

	status, answer := postRecording(t, server, strings.NewReader("OggS silence"))

	if status != http.StatusOK || answer.Metadata.Duration != 0 || answer.Results.Channels[0].Alternatives[0].Transcript != "" {
		t.Errorf("status %d, answer %+v, want 200 lasting 0 s without text", status, answer)
	}
}

func TestATranscriptionAtTheLimitIsRecordedAndTooManyRequests(t *testing.T) {
	server := fakecompute.New()
	server.SetLimitCode(fakecompute.LimitReached)

	status, _ := postRecording(t, server, strings.NewReader("OggS one"))

	if status != http.StatusTooManyRequests || len(server.ListListenRequests()) != 1 {
		t.Errorf("status %d with %d kept recordings, want 429 and one", status, len(server.ListListenRequests()))
	}
}

func TestAnUnauthorizedTranscriptionIsNotRecorded(t *testing.T) {
	server := fakecompute.New()
	server.AnswerUnauthorized(fakecompute.ListenPath)

	status, _ := postRecording(t, server, strings.NewReader("OggS one"))

	if status != http.StatusUnauthorized || len(server.ListListenRequests()) != 0 {
		t.Errorf("status %d with %d kept recordings, want 401 and none", status, len(server.ListListenRequests()))
	}
}

func TestATranscriptionWithoutARecordingOrThatFailsToReadIsRefused(t *testing.T) {
	for name, body := range map[string]io.Reader{
		"no recording":     http.NoBody,
		"a body cut short": io.MultiReader(strings.NewReader("OggS"), iotest.ErrReader(io.ErrUnexpectedEOF)),
	} {
		server := fakecompute.New()

		status, _ := postRecording(t, server, body)

		if status != http.StatusBadRequest || len(server.ListListenRequests()) != 0 {
			t.Errorf("%s: status %d, want 400 and nothing kept", name, status)
		}
	}
}

func dialListen(t *testing.T, server *fakecompute.Server) (*websocket.Conn, context.Context) {
	t.Helper()
	listener := httptest.NewServer(server)
	t.Cleanup(listener.Close)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	conn, response, err := websocket.Dial(ctx, listener.URL+fakecompute.ListenPath+"?language=multi", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + token}},
	})
	if response != nil && response.Body != nil {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.CloseNow(); err != nil {
			return
		}
	})
	return conn, ctx
}

type deepgramMessage struct {
	Type      string  `json:"type"`
	IsFinal   bool    `json:"is_final"`
	Duration  float64 `json:"duration"`
	Channels  int     `json:"channels"`
	RequestID string  `json:"request_id"`
	Channel   struct {
		Alternatives []struct {
			Transcript string  `json:"transcript"`
			Confidence float64 `json:"confidence"`
		} `json:"alternatives"`
	} `json:"channel"`
}

func readMessage(t *testing.T, ctx context.Context, conn *websocket.Conn) deepgramMessage {
	t.Helper()
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var message deepgramMessage
	if err := json.Unmarshal(data, &message); err != nil {
		t.Fatal(err)
	}
	return message
}

func readText(message deepgramMessage) string {
	if message.Type != "Results" || len(message.Channel.Alternatives) != 1 || message.Channel.Alternatives[0].Confidence != 0.98 {
		return "not a Results message of one alternative"
	}
	return message.Channel.Alternatives[0].Transcript
}

func assertNormalClose(t *testing.T, ctx context.Context, conn *websocket.Conn) {
	t.Helper()
	if _, _, err := conn.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Errorf("err = %v, want a normal close", err)
	}
}

func TestARecognitionSendsATextAfterEachChunkAndTheRestOnceTheSoundEnds(t *testing.T) {
	server := fakecompute.New()
	server.SetTranscripts(
		fakecompute.Transcript{Text: "Low", IsFinal: false, IsLast: false},
		fakecompute.Transcript{Text: "Low tide.", IsFinal: true, IsLast: false},
		fakecompute.Transcript{Text: "High water.", IsFinal: true, IsLast: false},
		fakecompute.Transcript{Text: "Moon.", IsFinal: true, IsLast: false},
	)
	conn, ctx := dialListen(t, server)

	var texts []string
	for _, chunk := range []string{"OggS one", "OggS two"} {
		if err := conn.Write(ctx, websocket.MessageBinary, []byte(chunk)); err != nil {
			t.Fatal(err)
		}
		texts = append(texts, readText(readMessage(t, ctx, conn)))
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"CloseStream"}`)); err != nil {
		t.Fatal(err)
	}
	texts = append(texts, readText(readMessage(t, ctx, conn)), readText(readMessage(t, ctx, conn)))
	metadata := readMessage(t, ctx, conn)
	assertNormalClose(t, ctx, conn)

	if want := []string{"Low", "Low tide.", "High water.", "Moon."}; !slices.Equal(texts, want) {
		t.Errorf("texts %q, want %q", texts, want)
	}
	if metadata.Type != "Metadata" || metadata.Duration != 1.5 || metadata.Channels != 1 || metadata.RequestID != "fakecompute" {
		t.Errorf("metadata = %+v, want that of one channel lasting 1.5 s", metadata)
	}
	streams := server.ListListenStreams()
	if len(streams) != 1 || string(streams[0].Audio) != "OggS oneOggS two" || !slices.Equal(streams[0].Texts, []string{`{"type":"CloseStream"}`}) || streams[0].Query.Get("language") != "multi" {
		t.Errorf("kept %+v, want the sound, the close message and the query", streams)
	}
}

func TestARecognitionWithNoTextLeftSendsOnlyTheMetadata(t *testing.T) {
	conn, ctx := dialListen(t, fakecompute.New())

	if err := conn.Write(ctx, websocket.MessageBinary, []byte("OggS one")); err != nil {
		t.Fatal(err)
	}
	if err := conn.Write(ctx, websocket.MessageText, []byte(`{"type":"CloseStream"}`)); err != nil {
		t.Fatal(err)
	}

	if message := readMessage(t, ctx, conn); message.Type != "Metadata" {
		t.Errorf("message = %+v, want the metadata", message)
	}
	assertNormalClose(t, ctx, conn)
}

func TestARecognitionClosesNormallyAfterTheLastText(t *testing.T) {
	server := fakecompute.New()
	server.SetTranscripts(fakecompute.Transcript{Text: "Low tide.", IsFinal: true, IsLast: true}, fakecompute.Transcript{Text: "High water.", IsFinal: true, IsLast: false})
	conn, ctx := dialListen(t, server)

	if err := conn.Write(ctx, websocket.MessageBinary, []byte("OggS one")); err != nil {
		t.Fatal(err)
	}

	if got := readText(readMessage(t, ctx, conn)); got != "Low tide." {
		t.Errorf("text %q, want the last one", got)
	}
	assertNormalClose(t, ctx, conn)
}

func TestARecognitionAtTheLimitOrThatIsNoWebSocketIsNotOpened(t *testing.T) {
	server := fakecompute.New()
	request := func() int {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fakecompute.ListenPath, http.NoBody)
		req.Header.Set("Authorization", "Bearer "+token)
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, req)
		return recorder.Code
	}

	notUpgraded := request()
	server.SetLimitCode(fakecompute.LimitReached)
	first, second := request(), request()

	if notUpgraded == http.StatusOK || notUpgraded == http.StatusSwitchingProtocols {
		t.Errorf("a request that is no WebSocket got %d, want a refusal", notUpgraded)
	}
	if first != http.StatusTooManyRequests || second != http.StatusTooManyRequests || len(server.ListListenStreams()) != 1 {
		t.Errorf("statuses %d and %d with %d recognitions, want two 429 and only the first request kept", first, second, len(server.ListListenStreams()))
	}
}

func TestAnUnauthorizedRecognitionIsNotOpened(t *testing.T) {
	server := fakecompute.New()
	server.AnswerUnauthorized(fakecompute.ListenPath)
	listener := httptest.NewServer(server)
	t.Cleanup(listener.Close)

	_, response, err := websocket.Dial(t.Context(), listener.URL+fakecompute.ListenPath, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + token}},
	})

	if err == nil || response == nil || response.StatusCode != http.StatusUnauthorized || len(server.ListListenStreams()) != 0 {
		t.Errorf("err = %v, response %v, want a 401 and nothing kept", err, response)
	}
	if response != nil {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}
}

func TestARecordingOfOneByteIsTranscribed(t *testing.T) {
	status, _ := postRecording(t, fakecompute.New(), strings.NewReader("O"))

	if status != http.StatusOK {
		t.Errorf("status %d, want 200", status)
	}
}
