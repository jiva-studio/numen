package compute_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/chatmodel"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/dictation"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/embedding"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/usage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
)

// answerLimit is the most bytes of an answer that are read.
const answerLimit = 64 << 20

var errWindowClosed = errors.New("the chat window was closed")

// endpoint is one call of the Compute server and an answer it takes.
type endpoint struct {
	name  string
	valid string
	call  func(ctx context.Context, server *compute.Server, address string) error
}

func listEndpoints() []endpoint {
	return []endpoint{
		{
			name: "embeddings", valid: `{"model":"m","data":[{"index":0,"embedding":[0.5]}]}`,
			call: func(ctx context.Context, server *compute.Server, address string) error {
				_, err := server.EmbedTexts(ctx, address, token, embedding.Batch{Model: "m", Texts: []string{"passage: tide"}})
				return err
			},
		},
		{
			name: "models", valid: `{"data":[{"id":"example/heron","name":"Heron"}]}`,
			call: func(ctx context.Context, server *compute.Server, address string) error {
				_, err := server.ListModels(ctx, address, token)
				return err
			},
		},
		{
			name: "usage", valid: `{"used_percent":42,"reset_at":"2027-01-13T21:38:47Z"}`,
			call: func(ctx context.Context, server *compute.Server, address string) error {
				_, err := server.GetUsage(ctx, address, token)
				return err
			},
		},
		{
			name: "listen", valid: `{"results":{"utterances":[{"start":0.5,"end":1,"transcript":"Low tide."}]}}`,
			call: func(ctx context.Context, server *compute.Server, address string) error {
				_, err := server.TranscribeRecording(ctx, address, token, transcript.Recording{Content: []byte("OggS"), ContentType: "audio/ogg"})
				return err
			},
		},
	}
}

func chatEndpoint() endpoint {
	return endpoint{
		name: "chat", valid: `data: {"choices":[{"delta":{"content":"Low tide"},"finish_reason":"stop"}]}` + "\n\n",
		call: func(ctx context.Context, server *compute.Server, address string) error {
			_, err := server.Chat(ctx, address, token, "m", newChat("When is low tide?"), func(*llm.ChatFrame) error { return nil })
			return err
		},
	}
}

func newChat(text string) *llm.ChatRequest {
	return &llm.ChatRequest{Messages: []*llm.ChatMessage{{Role: "user", Text: text}}}
}

func answerWith(t *testing.T, status int, body string) string {
	t.Helper()
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)
	return answering.URL
}

func answerShortOfContentLength(t *testing.T, status int, body string) string {
	t.Helper()
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)+10))
		w.WriteHeader(status)
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)
	return answering.URL
}

func padJSONToLength(t *testing.T, object string, length int) string {
	t.Helper()
	if length < len(object) {
		t.Fatalf("the object has %d bytes, more than %d", len(object), length)
	}
	return object[:len(object)-1] + strings.Repeat(" ", length-len(object)) + "}"
}

func TestEveryCallRefusesAnAddressThatWouldSendTheSessionInClearText(t *testing.T) {
	server := compute.New(http.DefaultClient)
	calls := append(listEndpoints(), chatEndpoint(), endpoint{name: "recognition", valid: "", call: func(ctx context.Context, server *compute.Server, address string) error {
		_, err := server.OpenListen(ctx, address, token, dictation.Stream{Format: "audio/ogg", Language: ""})
		return err
	}})
	for _, one := range calls {
		for _, address := range []string{"http://compute.example.org", "ftp://localhost", "http://[::1"} {
			if err := one.call(t.Context(), server, address); !errors.Is(err, session.ErrInsecureAddress) {
				t.Errorf("%s at %q: err = %v, want ErrInsecureAddress", one.name, address, err)
			}
		}
	}
}

func TestEveryCallReadsTheAnswerOfA299AndRefusesA300(t *testing.T) {
	server := compute.New(http.DefaultClient)
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		if err := one.call(t.Context(), server, answerWith(t, 299, one.valid)); err != nil {
			t.Errorf("%s: a 299 gave %v, want its answer", one.name, err)
		}
		err := one.call(t.Context(), server, answerWith(t, http.StatusMultipleChoices, one.valid))
		if err == nil || !strings.Contains(err.Error(), "answered 300") {
			t.Errorf("%s: a 300 gave %v, want the status", one.name, err)
		}
	}
}

func TestEveryCallReturnsErrUnreachableForAClosedServer(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	server := compute.New(http.DefaultClient)
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		if err := one.call(t.Context(), server, gone.URL); !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want ErrUnreachable", one.name, err)
		}
	}
}

func TestEveryCallReturnsErrUnreachableForAShortAnswer(t *testing.T) {
	server := compute.New(http.DefaultClient)
	for _, one := range listEndpoints() {
		if err := one.call(t.Context(), server, answerShortOfContentLength(t, http.StatusOK, one.valid)); !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want ErrUnreachable", one.name, err)
		}
	}
}

func TestEveryCallReturnsTheCancelOfItsContextAndNoUnreachable(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	server := compute.New(http.DefaultClient)
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		err := one.call(ctx, server, answerWith(t, http.StatusOK, one.valid))

		if !errors.Is(err, context.Canceled) || errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want the cancel alone", one.name, err)
		}
	}
}

func TestEveryAnswerOfTheLimitIsReadAndOneByteMoreIsRefused(t *testing.T) {
	server := compute.New(http.DefaultClient)
	for _, one := range listEndpoints() {
		whole := padJSONToLength(t, one.valid, answerLimit)
		if err := one.call(t.Context(), server, answerWith(t, http.StatusOK, whole)); err != nil {
			t.Errorf("%s: an answer of the limit gave %v, want it read", one.name, err)
		}
		err := one.call(t.Context(), server, answerWith(t, http.StatusOK, whole+" "))
		if err == nil || errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: an answer of the limit and one byte gave %v, want it refused", one.name, err)
		}
	}
}

func TestEveryCallSendsTheSessionAndItsMediaTypes(t *testing.T) {
	want := map[string][3]string{
		"embeddings": {"application/json", "application/json", "Bearer " + token},
		"models":     {"application/json", "", "Bearer " + token},
		"usage":      {"application/json", "", "Bearer " + token},
		"listen":     {"application/json", "audio/ogg", "Bearer " + token},
		"chat":       {"text/event-stream", "application/json", "Bearer " + token},
	}
	server := compute.New(http.DefaultClient)
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		var got [3]string
		answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = [3]string{r.Header.Get("Accept"), r.Header.Get("Content-Type"), r.Header.Get("Authorization")}
			if _, err := w.Write([]byte(one.valid)); err != nil {
				t.Error(err)
			}
		}))

		err := one.call(t.Context(), server, answering.URL)
		answering.Close()

		if err != nil || got != want[one.name] {
			t.Errorf("%s: headers %q, err = %v, want %q", one.name, got, err, want[one.name])
		}
	}
}

func embedAt(t *testing.T, address string) error {
	t.Helper()
	_, err := compute.New(http.DefaultClient).EmbedTexts(t.Context(), address, token, embedding.Batch{Model: "m", Texts: []string{"passage: tide"}})
	return err
}

func TestAnErrorStatusOfTheServerIsReadAsItsError(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		if err := embedAt(t, answerWith(t, status, `{}`)); !errors.Is(err, session.ErrUnauthenticated) {
			t.Errorf("%d: err = %v, want ErrUnauthenticated", status, err)
		}
	}
	for _, status := range []int{http.StatusInternalServerError, http.StatusBadGateway} {
		if err := embedAt(t, answerWith(t, status, `{}`)); !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%d: err = %v, want ErrUnreachable", status, err)
		}
	}
	err := embedAt(t, answerWith(t, http.StatusNotFound, `{}`))
	if err == nil || errors.Is(err, session.ErrUnreachable) || errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("404: err = %v, want the status alone", err)
	}
}

func TestTheErrorOfARefusedChatIsTheStatusWithTheMessageOfTheProvider(t *testing.T) {
	refusal := `{"error":{"code":400,"message":"Provider returned error","metadata":{"provider_name":"Google AI Studio","raw":"Function call is missing a thought_signature"}}}`

	err := chatEndpoint().call(t.Context(), compute.New(http.DefaultClient), answerWith(t, http.StatusBadRequest, refusal))

	want := `the Compute server answered 400 Bad Request: 400 Provider returned error Google AI Studio "Function call is missing a thought_signature"`
	if err == nil || err.Error() != want || errors.Is(err, session.ErrUnreachable) {
		t.Errorf("err = %v, want %q alone", err, want)
	}
}

func TestAModelOutsideThePlanIsNotARefusedSession(t *testing.T) {
	err := embedAt(t, answerWith(t, http.StatusForbidden, `{"error":{"code":"MODEL_NOT_IN_PLAN","message":"the model is not in the plan of the account"}}`))

	if !errors.Is(err, session.ErrModelNotInPlan) || errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("err = %v, want ErrModelNotInPlan alone", err)
	}
}

func TestTheCodeOfA429TellsTheMonthlyLimitFromThePausedFreeUse(t *testing.T) {
	for code, isFreeUsePaused := range map[string]bool{"LIMIT_REACHED": false, "FREE_POOL_EXHAUSTED": true} {
		err := embedAt(t, answerWith(t, http.StatusTooManyRequests, `{"error":{"code":"`+code+`","message":"no more calls"},"reset_at":"2027-01-01T00:00:00Z"}`))

		want := session.LimitReachedError{Until: time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC), IsFreeUsePaused: isFreeUsePaused}
		if limit, isLimit := errors.AsType[session.LimitReachedError](err); !isLimit || limit != want {
			t.Errorf("%s gave %+v, want %+v", code, err, want)
		}
	}
}

const resetAt = `{"reset_at":"2027-01-01T00:00:00Z"}`

func TestALimitIsReadFromA429BodyOfUpTo64KiB(t *testing.T) {
	err := embedAt(t, answerWith(t, http.StatusTooManyRequests, padJSONToLength(t, resetAt, 64<<10)))

	limit, isLimit := errors.AsType[session.LimitReachedError](err)
	if !isLimit || !limit.Until.Equal(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("a refusal of 64 KiB gave %v, want the limit until 2027", err)
	}
	for name, address := range map[string]string{
		"64 KiB and a byte": answerWith(t, http.StatusTooManyRequests, padJSONToLength(t, resetAt, 64<<10+1)),
		"cut short":         answerShortOfContentLength(t, http.StatusTooManyRequests, resetAt),
		"no reset_at":       answerWith(t, http.StatusTooManyRequests, `{"reset_at":"0001-01-01T00:00:00Z"}`),
	} {
		if err := embedAt(t, address); !errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want ErrUnreachable", name, err)
		}
	}
}

func TestAnAnswerWithAVectorOutOfItsPlaceIsRefused(t *testing.T) {
	for _, body := range []string{
		`{"data":[{"index":-1,"embedding":[1]}]}`,
		`{"data":[{"index":1,"embedding":[1]}]}`,
	} {
		if err := embedAt(t, answerWith(t, http.StatusOK, body)); err == nil || errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want the answer refused", body, err)
		}
	}
	if err := embedAt(t, answerWith(t, http.StatusOK, `{"data":[{"embedding":[1]}]}`)); err != nil {
		t.Errorf("a vector without index gave %v, want it taken in its place", err)
	}
}

func TestTheModelsAreNamedByTheirIDWhereTheyHaveNoNameMarkedFreeAndThoseWithoutIDAreSkipped(t *testing.T) {
	address := answerWith(t, http.StatusOK, `{"data":[{"id":"example/heron","name":"Heron","free":true},{"id":"","name":"Nameless"},{"id":"example/wren","free":false}]}`)

	models, err := compute.New(http.DefaultClient).ListModels(t.Context(), address, token)

	want := []chatmodel.Model{{ID: "example/heron", Title: "Heron", IsFree: true}, {ID: "example/wren", Title: "example/wren"}}
	if err != nil || !slices.Equal(models, want) {
		t.Errorf("models = %v, %v, want %v", models, err, want)
	}
	if _, err := compute.New(http.DefaultClient).ListModels(t.Context(), answerWith(t, http.StatusOK, `not json`), token); err == nil {
		t.Error("an answer that is no JSON gave no error")
	}
}

func TestTheUsageIsReadWithTheSessionAndAnythingButAPercentAndAResetTimeIsAnError(t *testing.T) {
	var method, path, authorization string
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, authorization = r.Method, r.URL.Path, r.Header.Get("Authorization")
		if _, err := w.Write([]byte(`{"used_percent":42,"reset_at":"2027-01-13T21:38:47Z"}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)

	read, err := compute.New(http.DefaultClient).GetUsage(t.Context(), answering.URL, token)

	want := usage.Usage{Percent: 42, ResetsAt: time.Date(2027, time.January, 13, 21, 38, 47, 0, time.UTC)}
	if err != nil || read != want {
		t.Errorf("usage = %+v, %v, want %+v", read, err, want)
	}
	if method != http.MethodGet || path != "/v1/usage" || authorization != "Bearer "+token {
		t.Errorf("the server got %s %s with %q, want GET /v1/usage with the session", method, path, authorization)
	}
	for _, body := range []string{
		`not json`,
		`{"reset_at":"2027-01-13T21:38:47Z"}`,
		`{"used_percent":42}`,
		`{"used_percent":-1,"reset_at":"2027-01-13T21:38:47Z"}`,
		`{"used_percent":101,"reset_at":"2027-01-13T21:38:47Z"}`,
	} {
		if _, err := compute.New(http.DefaultClient).GetUsage(t.Context(), answerWith(t, http.StatusOK, body), token); err == nil || errors.Is(err, session.ErrUnreachable) {
			t.Errorf("%s: err = %v, want an answer that is not a usage", body, err)
		}
	}
	for _, percent := range []int{0, 100} {
		body := `{"used_percent":` + strconv.Itoa(percent) + `,"reset_at":"2027-01-13T21:38:47Z"}`
		if read, err := compute.New(http.DefaultClient).GetUsage(t.Context(), answerWith(t, http.StatusOK, body), token); err != nil || read.Percent != percent {
			t.Errorf("%s: usage = %+v, %v, want it taken", body, read, err)
		}
	}
}

func TestThePublicModelsAreAskedWithoutASession(t *testing.T) {
	var authorization []string
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Values("Authorization")
		if _, err := w.Write([]byte(`{"data":[]}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)

	_, err := compute.New(http.DefaultClient).ListModels(t.Context(), answering.URL, "")

	if err != nil || len(authorization) != 0 {
		t.Errorf("Authorization = %q, err = %v, want none", authorization, err)
	}
}

func TestTheTranscriptAsksNova3InManyLanguagesAndStartsNoCueBeforeZero(t *testing.T) {
	var query string
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.RawQuery
		if _, err := w.Write([]byte(`{"results":{"utterances":[{"start":-0.5,"end":0.0004,"transcript":"Low tide."},{"start":1.0006,"end":2.9995,"transcript":"High water."}]}}`)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)

	cues, err := compute.New(http.DefaultClient).TranscribeRecording(t.Context(), answering.URL, token, transcript.Recording{Content: []byte("OggS"), ContentType: "audio/ogg"})

	want := []transcript.Cue{{Text: "Low tide.", From: 0, To: 0}, {Text: "High water.", From: 1001, To: 3000}}
	if err != nil || !slices.Equal(cues, want) {
		t.Errorf("cues = %+v, %v, want %+v", cues, err, want)
	}
	if want := "language=multi&model=nova-3&smart_format=true&utterances=true"; query != want {
		t.Errorf("query = %q, want %q", query, want)
	}
	noResults := answerWith(t, http.StatusOK, `{}`)
	if _, err := compute.New(http.DefaultClient).TranscribeRecording(t.Context(), noResults, token, transcript.Recording{Content: []byte("OggS"), ContentType: "audio/ogg"}); err == nil {
		t.Error("an answer without results gave no error")
	}
}

func TestAChatSendsTheConversationTheToolsAndTheSettingsOfTheRequest(t *testing.T) {
	var body []byte
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var err error
		if body, err = io.ReadAll(r.Body); err != nil {
			t.Error(err)
		}
		if _, err := w.Write([]byte(chatEndpoint().valid)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)
	temperature := 0.25
	request := &llm.ChatRequest{
		Messages: []*llm.ChatMessage{
			{Role: "user", Text: "Read tide.md and moon.md"},
			{Role: "assistant", ToolCalls: []*llm.ToolCall{
				{Id: "call-1", Name: "note_read", ArgumentsJson: `{"path":"tide.md"}`},
				{Id: "call-2", Name: "note_read", ArgumentsJson: `{"path":"moon.md"}`},
			}},
			{Role: "tool", Text: "Low tide at noon.", ToolCallId: "call-1"},
			{Role: "assistant", Text: "Reading the moon next.", ToolCalls: []*llm.ToolCall{{Id: "call-3", Name: "note_read", ArgumentsJson: `{"path":"moon.md"}`}}},
			{Role: "assistant", Text: ""},
		},
		Tools: []*llm.ToolDefinition{
			{Name: "note_read", Description: "Read a note", ParametersJson: `{"type":"object"}`},
			{Name: "vault_list", Description: ""},
		},
		Temperature: &temperature,
		MaxTokens:   512,
	}

	_, err := compute.New(http.DefaultClient).Chat(t.Context(), answering.URL, token, "example/heron", request, func(*llm.ChatFrame) error { return nil })

	want := `{"model":"example/heron","messages":[` +
		`{"role":"user","content":"Read tide.md and moon.md"},` +
		`{"role":"assistant","tool_calls":[{"id":"call-1","type":"function","function":{"name":"note_read","arguments":"{\"path\":\"tide.md\"}"}},` +
		`{"id":"call-2","type":"function","function":{"name":"note_read","arguments":"{\"path\":\"moon.md\"}"}}]},` +
		`{"role":"tool","content":"Low tide at noon.","tool_call_id":"call-1"},` +
		`{"role":"assistant","content":"Reading the moon next.","tool_calls":[{"id":"call-3","type":"function","function":{"name":"note_read","arguments":"{\"path\":\"moon.md\"}"}}]},` +
		`{"role":"assistant","content":""}],` +
		`"tools":[{"type":"function","function":{"name":"note_read","description":"Read a note","parameters":{"type":"object"}}},` +
		`{"type":"function","function":{"name":"vault_list"}}],` +
		`"stream":true,"temperature":0.25,"max_tokens":512}`
	if err != nil || !isSameJSON(t, body, want) {
		t.Errorf("body = %s, err = %v, want %s", body, err, want)
	}
}

func isSameJSON(t *testing.T, got []byte, want string) bool {
	t.Helper()
	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
		t.Fatal(err)
	}
	gotJSON, err := json.Marshal(gotValue)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(wantValue)
	if err != nil {
		t.Fatal(err)
	}
	return string(gotJSON) == string(wantJSON)
}

func TestAChatReturnsTheFailedSendOfTheWindowAndTheCancelAsTheyAre(t *testing.T) {
	address := answerWith(t, http.StatusOK, chatEndpoint().valid)
	server := compute.New(http.DefaultClient)

	_, err := server.Chat(t.Context(), address, token, "m", newChat("When is low tide?"), func(*llm.ChatFrame) error { return errWindowClosed })

	if !errors.Is(err, errWindowClosed) || errors.Is(err, session.ErrUnreachable) {
		t.Errorf("a failed send gave %v, want it alone", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	_, err = server.Chat(ctx, address, token, "m", newChat("When is low tide?"), func(*llm.ChatFrame) error { cancel(); return errWindowClosed })
	if !errors.Is(err, errWindowClosed) {
		t.Errorf("a failed send after the cancel gave %v, want the failed send", err)
	}
}

func TestAChatCanceledWhileItStreamsReturnsTheCancelAndAnInvalidStreamIsUnreachable(t *testing.T) {
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := w.Write([]byte(`data: {"choices":[{"delta":{"content":"Low "}}]}` + "\n\n")); err != nil {
			return
		}
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		<-r.Context().Done()
	}))
	t.Cleanup(answering.Close)
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	_, err := compute.New(http.DefaultClient).Chat(ctx, answering.URL, token, "m", newChat("When is low tide?"), func(*llm.ChatFrame) error { cancel(); return nil })

	if !errors.Is(err, context.Canceled) || errors.Is(err, session.ErrUnreachable) {
		t.Errorf("a cancel while streaming gave %v, want the cancel alone", err)
	}
	_, err = compute.New(http.DefaultClient).Chat(t.Context(), answerWith(t, http.StatusOK, "data: {\n\n"), token, "m", newChat("When is low tide?"), func(*llm.ChatFrame) error { return nil })
	if !errors.Is(err, session.ErrUnreachable) {
		t.Errorf("an invalid stream gave %v, want ErrUnreachable", err)
	}
}

func TestEveryCallReachesAServerOverHTTPS(t *testing.T) {
	for _, one := range append(listEndpoints(), chatEndpoint()) {
		answering := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if _, err := w.Write([]byte(one.valid)); err != nil {
				t.Error(err)
			}
		}))

		err := one.call(t.Context(), compute.New(answering.Client()), answering.URL)
		answering.Close()

		if err != nil {
			t.Errorf("%s over https: %v", one.name, err)
		}
	}
}

func TestAChatWithToolParametersThatAreNoJSONSendsNothing(t *testing.T) {
	asked := false
	answering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked = true
		if _, err := w.Write([]byte(chatEndpoint().valid)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(answering.Close)
	request := newChat("Read tide.md")
	request.Tools = []*llm.ToolDefinition{{Name: "note_read", Description: "Read a note", ParametersJson: `{"type":`}}

	_, err := compute.New(http.DefaultClient).Chat(t.Context(), answering.URL, token, "m", request, func(*llm.ChatFrame) error { return nil })

	if err == nil || asked {
		t.Errorf("err = %v, asked = %v, want an error and nothing sent", err, asked)
	}
}

func TestAnAnswerThatIsNoJSONIsRefusedAlsoForABatchWithoutTexts(t *testing.T) {
	address := answerWith(t, http.StatusOK, `not json`)

	_, err := compute.New(http.DefaultClient).EmbedTexts(t.Context(), address, token, embedding.Batch{Model: "m", Texts: nil})

	if err == nil || errors.Is(err, session.ErrUnreachable) {
		t.Errorf("err = %v, want the answer refused", err)
	}
}
