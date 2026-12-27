package fakecompute_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/fakecompute"
)

// flushRecorder is a response that keeps the body sent so far at each flush.
type flushRecorder struct {
	*httptest.ResponseRecorder
	flushed []string
}

func (r *flushRecorder) Flush() {
	r.flushed = append(r.flushed, r.Body.String())
	r.ResponseRecorder.Flush()
}

func chat(t *testing.T, server *fakecompute.Server, body io.Reader) *flushRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, fakecompute.ChatPath, body)
	req.Header.Set("Authorization", "Bearer "+token)
	recorder := &flushRecorder{ResponseRecorder: httptest.NewRecorder(), flushed: nil}
	server.ServeHTTP(recorder, req)
	return recorder
}

func chatAsking(t *testing.T, server *fakecompute.Server, content string) *flushRecorder {
	t.Helper()
	return chat(t, server, strings.NewReader(`{"model":"fakecompute-chat","messages":[{"role":"user","content":`+content+`}],"stream":true}`))
}

type streamedChoice struct {
	Index int `json:"index"`
	Delta struct {
		Content   string `json:"content"`
		ToolCalls []struct {
			Index    int    `json:"index"`
			ID       string `json:"id"`
			Function struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"function"`
		} `json:"tool_calls"`
	} `json:"delta"`
	FinishReason string `json:"finish_reason"`
}

func readEvents(t *testing.T, body string) ([]streamedChoice, bool) {
	t.Helper()
	var choices []streamedChoice
	isDone := false
	for event := range strings.SplitSeq(strings.TrimSuffix(body, "\n\n"), "\n\n") {
		data, ok := strings.CutPrefix(event, "data: ")
		if !ok {
			t.Fatalf("event %q is no data line", event)
		}
		if data == "[DONE]" {
			isDone = true
			continue
		}
		var chunk struct {
			Choices []streamedChoice `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil || len(chunk.Choices) != 1 {
			t.Fatalf("event %q: %v", data, err)
		}
		choices = append(choices, chunk.Choices[0])
	}
	return choices, isDone
}

func TestAReplyIsStreamedWordByWordWithTheFirstWordFlushedAlone(t *testing.T) {
	server := fakecompute.New()
	server.SetReplies(fakecompute.Reply{Text: "Low tide at noon", ToolCalls: nil})

	recorder := chatAsking(t, server, `"When is low tide?"`)

	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("status %d, Content-Type %q, want 200 and an event stream", recorder.Code, recorder.Header().Get("Content-Type"))
	}
	choices, isDone := readEvents(t, recorder.Body.String())
	words := make([]string, 0, len(choices))
	for _, choice := range choices {
		if choice.Index != 0 {
			t.Errorf("choice index %d, want 0", choice.Index)
		}
		words = append(words, choice.Delta.Content)
	}
	if want := []string{"Low ", "tide ", "at ", "noon", ""}; !slices.Equal(words, want) || choices[len(choices)-1].FinishReason != "stop" || !isDone {
		t.Errorf("words %q, finish %q, done %v, want %q, stop and [DONE]", words, choices[len(choices)-1].FinishReason, isDone, want)
	}
	if want := []string{"data: " + `{"choices":[{"delta":{"content":"Low "},"index":0}]}` + "\n\n", recorder.Body.String()}; !slices.Equal(recorder.flushed, want) {
		t.Errorf("flushed %q, want the first word alone and then the whole stream", recorder.flushed)
	}
}

func TestAReplyOfToolCallsNumbersThemAndEndsForTools(t *testing.T) {
	server := fakecompute.New()
	server.SetReplies(fakecompute.Reply{Text: "", ToolCalls: []fakecompute.ToolCall{
		{Name: "note_read", Arguments: `{"path":"tide.md"}`}, {Name: "note_create", Arguments: `{"title":"Heron"}`},
	}})

	choices, _ := readEvents(t, chatAsking(t, server, `"Read tide.md"`).Body.String())

	var calls []string
	for _, choice := range choices {
		for _, call := range choice.Delta.ToolCalls {
			calls = append(calls, call.ID+"|"+call.Function.Name+"|"+call.Function.Arguments)
		}
	}
	want := []string{`call-1|note_read|{"path":"tide.md"}`, `call-2|note_create|{"title":"Heron"}`}
	if !slices.Equal(calls, want) || choices[len(choices)-1].FinishReason != "tool_calls" {
		t.Errorf("calls %q, finish %q, want %q and tool_calls", calls, choices[len(choices)-1].FinishReason, want)
	}
}

func TestTheRepliesAreUsedInOrderAndThenTheLastMessageIsRepeated(t *testing.T) {
	server := fakecompute.New()
	server.SetReplies(fakecompute.Reply{Text: "First", ToolCalls: nil}, fakecompute.Reply{Text: "Second", ToolCalls: nil})

	var texts []string
	for _, content := range []string{`"one"`, `"two"`, `"When is low tide?"`, `null`} {
		choices, _ := readEvents(t, chatAsking(t, server, content).Body.String())
		text := ""
		for _, choice := range choices {
			text += choice.Delta.Content
		}
		texts = append(texts, text)
	}

	want := []string{"First", "Second", "fakecompute-chat heard: When is low tide?", "fakecompute-chat heard: "}
	if !slices.Equal(texts, want) {
		t.Errorf("texts %q, want %q", texts, want)
	}
}

func TestAChatAtTheLimitIsRecordedAndAnsweredWithoutAStream(t *testing.T) {
	server := fakecompute.New()
	server.SetLimitCode(fakecompute.LimitReached)

	first := chatAsking(t, server, `"one"`)
	server.SetLimitCode("")
	second := chatAsking(t, server, `"two"`)

	if first.Code != http.StatusTooManyRequests || strings.Contains(first.Body.String(), "data:") || second.Code != http.StatusOK {
		t.Errorf("statuses %d and %d, want a 429 without a stream and then 200", first.Code, second.Code)
	}
	if sent := server.ListChatRequests(); len(sent) != 2 {
		t.Errorf("kept %d requests, want both", len(sent))
	}
}

func TestAForbiddenReplyIsA403WithItsCodeBeforeTheNextReply(t *testing.T) {
	server := fakecompute.New()
	server.SetReplies(fakecompute.Reply{ForbiddenCode: fakecompute.ModelNotInPlan}, fakecompute.Reply{Text: "Second"})

	first := chatAsking(t, server, `"one"`)
	second := chatAsking(t, server, `"two"`)

	if first.Code != http.StatusForbidden || !strings.Contains(first.Body.String(), `"code":"MODEL_NOT_IN_PLAN"`) {
		t.Errorf("status %d, body %q, want a 403 with the code", first.Code, first.Body.String())
	}
	if second.Code != http.StatusOK || !strings.Contains(second.Body.String(), "Second") {
		t.Errorf("status %d, body %q, want the next reply", second.Code, second.Body.String())
	}
}

func TestAnUnauthorizedChatIsAnsweredWithoutAStreamAndNotRecorded(t *testing.T) {
	server := fakecompute.New()
	server.AnswerUnauthorized(fakecompute.ChatPath)

	recorder := chatAsking(t, server, `"one"`)

	if recorder.Code != http.StatusUnauthorized || strings.Contains(recorder.Body.String(), "data:") || len(server.ListChatRequests()) != 0 {
		t.Errorf("status %d, body %q, %d kept, want a 401 without a stream and nothing kept", recorder.Code, recorder.Body.String(), len(server.ListChatRequests()))
	}
}

func TestTheChatRefusesARequestWithoutModelOrMessagesOrThatFailsToRead(t *testing.T) {
	valid := `{"model":"fakecompute-chat","messages":[{"role":"user","content":"one"}]}`
	cases := map[string]io.Reader{
		"no JSON":          strings.NewReader(`{"model":`),
		"no model":         strings.NewReader(`{"messages":[{"role":"user","content":"one"}]}`),
		"no messages":      strings.NewReader(`{"model":"fakecompute-chat","messages":[]}`),
		"a body cut short": io.MultiReader(strings.NewReader(valid), iotest.ErrReader(io.ErrUnexpectedEOF)),
	}
	for name, body := range cases {
		server := fakecompute.New()

		recorder := chat(t, server, body)

		if recorder.Code != http.StatusBadRequest || strings.Contains(recorder.Body.String(), "data:") || len(server.ListChatRequests()) != 0 {
			t.Errorf("%s: status %d, body %q, want a 400 without a stream and nothing kept", name, recorder.Code, recorder.Body.String())
		}
	}
}

func TestTheChatKeepsTheBytesOfARequest(t *testing.T) {
	server := fakecompute.New()
	body := `{"model":"fakecompute-chat","messages":[{"role":"user","content":"one"}],"stream":true}`

	chat(t, server, strings.NewReader(body))

	if sent := server.ListChatRequests(); len(sent) != 1 || string(sent[0].Body) != body || sent[0].Model != "fakecompute-chat" || !sent[0].Stream {
		t.Errorf("kept %+v, want the request and its bytes", sent)
	}
}

func listModels(t *testing.T, server *fakecompute.Server, bearer string) (int, []fakecompute.ChatModelInfo) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fakecompute.ModelsPath, http.NoBody)
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, req)
	var answer struct {
		Data []fakecompute.ChatModelInfo `json:"data"`
	}
	if err := json.NewDecoder(recorder.Body).Decode(&answer); err != nil {
		t.Fatal(err)
	}
	return recorder.Code, answer.Data
}

func TestTheModelsAreListedWithAndWithoutABearer(t *testing.T) {
	server := fakecompute.New()
	models := []fakecompute.ChatModelInfo{{ID: "example/heron-small", Name: "Heron Small", Free: true}, {ID: "example/heron-large", Name: "Heron Large", Free: false}}
	server.SetChatModels(models...)

	_, named := listModels(t, server, "Bearer "+token)
	_, anonymous := listModels(t, server, "")

	if !slices.Equal(named, models) || !slices.Equal(anonymous, models) || server.CountModelLists() != 2 {
		t.Errorf("with a bearer %v, without one %v after %d lists, want the models twice", named, anonymous, server.CountModelLists())
	}
}

func TestTheModelsAreNotListedForAnUnauthorizedRequest(t *testing.T) {
	server := fakecompute.New()
	server.AnswerUnauthorized(fakecompute.ModelsPath)

	status, models := listModels(t, server, "Bearer "+token)

	if status != http.StatusUnauthorized || len(models) != 0 {
		t.Errorf("status %d with %v, want 401 and no models", status, models)
	}
}
