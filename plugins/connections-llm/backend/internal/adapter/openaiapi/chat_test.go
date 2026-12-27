package openaiapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/fakeopenai"
)

func chatUser(text string) *llm.ChatRequest {
	return &llm.ChatRequest{Messages: []*llm.ChatMessage{{Role: "user", Text: text}}}
}

// toolCall is a tool call of a frame, comparable as a value.
type toolCall struct{ ID, Name, Arguments string }

// chatEvent is one frame of a turn, or its finish, which is the last event of a turn that ended.
type chatEvent struct {
	TextDelta string
	ToolCall  *toolCall
	Finish    *llm.ChatFinish
}

func runChat(t *testing.T, gateway *Gateway, call connection.Call, request *llm.ChatRequest) ([]chatEvent, error) {
	t.Helper()
	var events []chatEvent
	finish, err := gateway.Chat(newContext(t), call, answerLimit, request, func(frame *llm.ChatFrame) error {
		event := chatEvent{TextDelta: frame.GetTextDelta()}
		if one := frame.GetToolCall(); one != nil {
			event.ToolCall = &toolCall{ID: one.GetId(), Name: one.GetName(), Arguments: one.GetArgumentsJson()}
		}
		events = append(events, event)
		return nil
	})
	if err == nil {
		events = append(events, chatEvent{Finish: finish})
	}
	return events, err
}

func joinText(events []chatEvent) string {
	var text strings.Builder
	for _, one := range events {
		text.WriteString(one.TextDelta)
	}
	return text.String()
}

func lastChatBody(t *testing.T, fake *fakeopenai.Server) map[string]any {
	t.Helper()
	requests := fake.Requests()
	var body map[string]any
	if err := json.Unmarshal(requests[len(requests)-1].Body, &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func object(t *testing.T, value any) map[string]any {
	t.Helper()
	one, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("%v is no JSON object", value)
	}
	return one
}

func list(t *testing.T, value any) []any {
	t.Helper()
	one, ok := value.([]any)
	if !ok {
		t.Fatalf("%v is no JSON list", value)
	}
	return one
}

func TestChatStreamsTheTextAsDeltasAndEndsWithAFinish(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{APIKey: testKey})

	events, err := runChat(t, newGateway(t), newCall("openrouter", address, testKey, "openai/gpt-4o-mini"), chatUser("hello there"))

	if err != nil {
		t.Fatal(err)
	}
	last := events[len(events)-1]
	if joinText(events) != "echo: hello there" || len(events) < 3 || last.Finish == nil || last.Finish.GetReason() != llm.FinishReason_FINISH_REASON_STOP {
		t.Errorf("events = %+v", events)
	}
	for _, one := range events[:len(events)-1] {
		if one.TextDelta == "" {
			t.Errorf("an event before the finish is not a text delta: %+v", one)
		}
	}
	requests := fake.Requests()
	if len(requests) != 1 || requests[0].Path != "/chat/completions" || requests[0].Header.Get("Authorization") != "Bearer "+testKey {
		t.Errorf("requests = %+v", requests)
	}
	if body := lastChatBody(t, fake); body["stream"] != true || body["model"] != "openai/gpt-4o-mini" {
		t.Errorf("body = %v", body)
	}
}

func TestChatSendsTheHistoryTheToolsAndTheOptions(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	temperature := 0.3
	request := &llm.ChatRequest{
		Messages: []*llm.ChatMessage{
			{Role: "system", Text: "You are an agent."},
			{Role: "user", Text: "list the notes"},
			{Role: "assistant", ToolCalls: []*llm.ToolCall{{Id: "call-1", Name: "list_notes", ArgumentsJson: `{"limit":3}`}}},
			{Role: "tool", Text: "a, b, c", ToolCallId: "call-1"},
		},
		Tools:       []*llm.ToolDefinition{{Name: "list_notes", Description: "Lists the notes.", ParametersJson: `{"type":"object","properties":{"limit":{"type":"number"}}}`}},
		Temperature: &temperature,
		MaxTokens:   200,
	}

	if _, err := runChat(t, newGateway(t), newCall("openai", address, "", "gpt-4o"), request); err != nil {
		t.Fatal(err)
	}

	body := lastChatBody(t, fake)
	messages := list(t, body["messages"])
	if len(messages) != 4 {
		t.Fatalf("body = %v", body)
	}
	assistant := object(t, messages[2])
	calls := list(t, assistant["tool_calls"])
	call := object(t, calls[0])
	function := object(t, call["function"])
	if _, hasContent := assistant["content"]; hasContent || assistant["role"] != "assistant" || call["id"] != "call-1" || call["type"] != "function" ||
		function["name"] != "list_notes" || function["arguments"] != `{"limit":3}` {
		t.Errorf("assistant message = %v", assistant)
	}
	tool := object(t, messages[3])
	if tool["role"] != "tool" || tool["tool_call_id"] != "call-1" || tool["content"] != "a, b, c" {
		t.Errorf("tool message = %v", tool)
	}
	tools := list(t, body["tools"])
	definition := object(t, tools[0])
	described := object(t, definition["function"])
	parameters := object(t, described["parameters"])
	if definition["type"] != "function" || described["name"] != "list_notes" || described["description"] != "Lists the notes." || parameters["type"] != "object" {
		t.Errorf("tools = %v", tools)
	}
	if body["temperature"] != 0.3 || body["max_completion_tokens"] != float64(200) {
		t.Errorf("body = %v", body)
	}
}

func TestChatJoinsTheStreamedPiecesOfAToolCallIntoOneEvent(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	fake.QueueStream(fakeopenai.Stream{Chunks: []string{
		`{"choices":[{"delta":{"content":"Let me look."}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call-1","type":"function","function":{"name":"list_notes","arguments":""}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"lim"}}]}}]}`,
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"it\":3}"}},{"index":1,"id":"call-2","function":{"name":"read_note","arguments":"{}"}}]}}]}`,
		`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
		"[DONE]",
	}})

	events, err := runChat(t, newGateway(t), newCall("openai-compatible", address, "", "m"), chatUser("go"))

	if err != nil || len(events) != 4 {
		t.Fatalf("events = %+v, err = %v", events, err)
	}
	if events[0].TextDelta != "Let me look." ||
		*events[1].ToolCall != (toolCall{ID: "call-1", Name: "list_notes", Arguments: `{"limit":3}`}) ||
		*events[2].ToolCall != (toolCall{ID: "call-2", Name: "read_note", Arguments: `{}`}) ||
		events[3].Finish == nil || events[3].Finish.GetReason() != llm.FinishReason_FINISH_REASON_TOOL_CALLS {
		t.Errorf("events = %+v", events)
	}
}

func TestAToolCallWithEmptyArgumentsIsSentAsAnEmptyObject(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	fake.QueueStream(fakeopenai.Stream{Chunks: []string{
		`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c","function":{"name":"ping"}}]},"finish_reason":"tool_calls"}]}`,
	}})

	events, err := runChat(t, newGateway(t), newCall("openai-compatible", address, "", "m"), chatUser("go"))

	if err != nil || events[0].ToolCall == nil || events[0].ToolCall.Arguments != "{}" {
		t.Errorf("events = %+v, err = %v", events, err)
	}
}

func TestAnAnswerTruncatedAtTheLengthLimitFinishesWithLength(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	fake.QueueStream(fakeopenai.Stream{Chunks: []string{
		`{"choices":[{"delta":{"content":"cut"}}]}`,
		`{"choices":[{"delta":{},"finish_reason":"length"}]}`,
	}})

	events, err := runChat(t, newGateway(t), newCall("openai-compatible", address, "", "m"), chatUser("go"))

	if err != nil || events[len(events)-1].Finish == nil || events[len(events)-1].Finish.GetReason() != llm.FinishReason_FINISH_REASON_LENGTH {
		t.Errorf("events = %+v, err = %v", events, err)
	}
}

func TestAServerThatAnswersAWholeMessageToAStreamRequestIsRead(t *testing.T) {
	address := startAnswer(t, `{"choices":[{"message":{"role":"assistant","content":"whole",`+
		`"tool_calls":[{"id":"c","type":"function","function":{"name":"ping","arguments":"{}"}}]},"finish_reason":"tool_calls"}]}`)

	events, err := runChat(t, newGateway(t), newCall("openai-compatible", address, "", "m"), chatUser("go"))

	if err != nil || len(events) != 3 || events[0].TextDelta != "whole" || events[1].ToolCall.Name != "ping" || events[2].Finish.GetReason() != llm.FinishReason_FINISH_REASON_TOOL_CALLS {
		t.Errorf("events = %+v, err = %v", events, err)
	}
}

func TestAStreamThatBreaksAfterTheFirstTextKeepsTheTextAndFailsAsUnavailable(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	fake.QueueStream(fakeopenai.Stream{IsBroken: true, Chunks: []string{`{"choices":[{"delta":{"content":"partial"}}]}`}})

	events, err := runChat(t, newGateway(t), newCall("openai-compatible", address, "", "m"), chatUser("hi"))

	if len(events) != 1 || events[0].TextDelta != "partial" {
		t.Errorf("events = %+v, want the text sent before the break", events)
	}
	if wait, isTryNext := connection.IsTryNext(err); !isTryNext || wait != 0 || err.Error() != connection.ReasonUnavailable.String() {
		t.Errorf("err = %v (try-next %v after %v), want try-next at once, unavailable", err, isTryNext, wait)
	}
}

func TestChatNamesTheReasoningLevelAsTheServiceExpectsIt(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	call := withReasoning(newCall("openrouter", address, "", "openai/gpt-5"), "low")

	if _, err := runChat(t, newGateway(t), call, chatUser("hi")); err != nil {
		t.Fatal(err)
	}

	reasoning := object(t, lastChatBody(t, fake)["reasoning"])
	if reasoning["effort"] != "low" {
		t.Errorf("body = %v", lastChatBody(t, fake))
	}
}

func TestOnlyAMessageOfToolCallsOmitsItsContent(t *testing.T) {
	calls := []*llm.ToolCall{{Id: "1", Name: "f", ArgumentsJson: "{}"}}

	empty := newStreamMessage(&llm.ChatMessage{Role: "user", Text: ""})
	callsAlone := newStreamMessage(&llm.ChatMessage{Role: "assistant", Text: "", ToolCalls: calls})
	callsWithText := newStreamMessage(&llm.ChatMessage{Role: "assistant", Text: "thinking", ToolCalls: calls})

	if empty.Content == nil || *empty.Content != "" {
		t.Errorf("an empty message = %+v, want an empty content", empty)
	}
	if callsAlone.Content != nil || len(callsAlone.ToolCalls) != 1 {
		t.Errorf("a message of tool calls = %+v, want no content", callsAlone)
	}
	if callsWithText.Content == nil || *callsWithText.Content != "thinking" {
		t.Errorf("a message with text and a tool call = %+v, want its text", callsWithText)
	}
}

type blockingBody struct {
	ctx    context.Context
	closed chan struct{}
	once   sync.Once
}

func (b *blockingBody) Read([]byte) (int, error) {
	select {
	case <-b.ctx.Done():
		return 0, b.ctx.Err()
	case <-b.closed:
		return 0, io.ErrClosedPipe
	}
}

func (b *blockingBody) Close() error {
	b.once.Do(func() { close(b.closed) })
	return nil
}

func TestAFailedChatIsReportedOnceWithItsCauseAndItsStatus(t *testing.T) {
	const wait = 25 * time.Millisecond
	silent := func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: &blockingBody{ctx: r.Context(), closed: make(chan struct{})}}, nil
	}
	for name, one := range map[string]struct {
		transport roundTripFunc
		isTryNext bool
		failure   string
		status    int
	}{
		"a status below 200":             {answerWith(199, ""), false, "http_status", 199},
		"a status above 299":             {answerWith(http.StatusMultipleChoices, ""), false, "http_status", http.StatusMultipleChoices},
		"an error inside the stream":     {answerWith(http.StatusOK, "data: {\"error\":{\"code\":429}}\n\n"), true, "stream", http.StatusOK},
		"a stream without a finish":      {answerWith(http.StatusOK, "data: [DONE]\n\n"), true, "stream", http.StatusOK},
		"no answer within the limit":     {waitForTheEndOfTheRequest, true, "timeout", 0},
		"headers and then a silent body": {silent, true, "timeout", http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			gateway, failures := newRecordingGateway(t, one.transport)

			_, err := gateway.Chat(t.Context(), newCall("openai", "https://api.test/v1", "", "m"), wait, chatUser("hi"), func(*llm.ChatFrame) error { return nil })

			retryAfter, isTryNext := connection.IsTryNext(err)
			if err == nil || isTryNext != one.isTryNext || retryAfter != 0 {
				t.Errorf("err = %v, try-next %v after %v, want try-next %v", err, isTryNext, retryAfter, one.isTryNext)
			}
			if want := []failureRecord{{"/chat/completions", one.failure, one.status}}; !slices.Equal(*failures, want) {
				t.Errorf("failures = %+v, want %+v", *failures, want)
			}
		})
	}
}

func TestAChatWithAStatusOf299IsNoFailure(t *testing.T) {
	gateway, failures := newRecordingGateway(t, answerWith(299, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n"))

	finish, err := gateway.Chat(t.Context(), newCall("openai", "https://api.test/v1", "", "m"), answerLimit, chatUser("hi"), func(*llm.ChatFrame) error { return nil })

	if err != nil || finish.GetReason() != llm.FinishReason_FINISH_REASON_STOP || len(*failures) != 0 {
		t.Errorf("finish = %v, err = %v, failures = %+v", finish, err, *failures)
	}
}
