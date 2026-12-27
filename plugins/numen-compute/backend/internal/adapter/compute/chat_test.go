package compute_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/compute"
)

var errWindowClosed = errors.New("the chat window was closed")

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

func TestTheErrorOfARefusedChatIsTheStatusWithTheMessageOfTheProvider(t *testing.T) {
	refusal := `{"error":{"code":400,"message":"Provider returned error","metadata":{"provider_name":"Google AI Studio","raw":"Function call is missing a thought_signature"}}}`

	err := chatEndpoint().call(t.Context(), compute.New(http.DefaultClient), answerWith(t, http.StatusBadRequest, refusal))

	want := `the Compute server answered 400 Bad Request: 400 Provider returned error Google AI Studio "Function call is missing a thought_signature"`
	if err == nil || err.Error() != want || errors.Is(err, session.ErrUnreachable) {
		t.Errorf("err = %v, want %q alone", err, want)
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
