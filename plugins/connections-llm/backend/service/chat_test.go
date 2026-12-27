package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

func runChat(t *testing.T, svc *testService, call connection.Call, request *llm.ChatRequest) ([]chatEvent, error) {
	t.Helper()
	var events []chatEvent
	finish, err := svc.Chat(newContext(t), call, request, func(frame *llm.ChatFrame) error {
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

func ignoreFrame(*llm.ChatFrame) error { return nil }

func joinText(events []chatEvent) string {
	var text strings.Builder
	for _, one := range events {
		text.WriteString(one.TextDelta)
	}
	return text.String()
}

func TestAChatThatStallsAfterAnEventIsUnavailableWhenNothingMoreArrives(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	fake.QueueStream(fakeopenai.Stream{Chunks: []string{`{"choices":[{"delta":{"content":"partial"}}]}`}})
	svc := newTestService(t)
	svc.Configure(map[string]string{"requestTimeout": "0.2"})

	events, err := runChat(t, svc, newCall("openrouter", address, testKey, "m"), chatUser("hi"))

	if len(events) != 1 {
		t.Errorf("events = %+v", events)
	}
	checkFailure(t, err, failureWant{isTryNext: true, reason: connection.ReasonUnavailable})
}

func TestTheTimeOfAChatRestartsWithEachEvent(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	var chunks []string
	for range 6 {
		chunks = append(chunks, `{"choices":[{"delta":{"content":"x"}}]}`)
	}
	chunks = append(chunks, `{"choices":[{"delta":{},"finish_reason":"stop"}]}`, "[DONE]")
	fake.QueueStream(fakeopenai.Stream{Chunks: chunks, Pause: 100 * time.Millisecond})
	svc := newTestService(t)
	svc.Configure(map[string]string{"requestTimeout": "0.3"})

	events, err := runChat(t, svc, newCall("openrouter", address, testKey, "m"), chatUser("hi"))

	if err != nil || joinText(events) != "xxxxxx" {
		t.Errorf("events = %+v, err = %v: a stream longer than the timeout must go on while events arrive", events, err)
	}
}

func TestAChatCanceledWhileTheServiceIsSilentEndsTheRequest(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	fake.Delay("/chat/completions", 30*time.Second)
	ctx, cancel := context.WithCancel(t.Context())
	finish := make(chan error, 1)
	go func() {
		_, err := newTestService(t).Chat(ctx, newCall("openrouter", address, testKey, "m"), chatUser("hi"), ignoreFrame)
		finish <- err
	}()
	waitForRequest(t, fake)

	cancel()

	if err := <-finish; !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want the cancellation", err)
	}
	select {
	case <-fake.GetAbortSignal():
	case <-time.After(5 * time.Second):
		t.Error("the request to the service was not abandoned")
	}
}

func TestAChatStopsWhenTheReceiverOfTheEventsFails(t *testing.T) {
	_, address := startFakeServer(t, fakeopenai.Config{})
	consumerFailure := errors.New("the stream is closed")

	_, err := newTestService(t).Chat(newContext(t), newCall("openrouter", address, testKey, "m"), chatUser("hi"), func(*llm.ChatFrame) error { return consumerFailure })

	if !errors.Is(err, consumerFailure) {
		t.Errorf("err = %v, want the error of the receiver", err)
	}
}

func TestNoEventAndNoFailureOfAChatContainsTheKey(t *testing.T) {
	_, address := startFakeServer(t, fakeopenai.Config{APIKey: "another-key"})

	events, err := runChat(t, newTestService(t), newCall("openrouter", address, testKey, "m"), chatUser("hi"))

	if err == nil || strings.Contains(joinText(events)+err.Error(), testKey) {
		t.Errorf("events = %+v, err = %v, want a failure without the key", events, err)
	}
}

func TestChatStopsOnAnUnknownTypeAndALoneKeyOverPlainHTTPToARemoteHost(t *testing.T) {
	_, address := startFakeServer(t, fakeopenai.Config{})
	_, err := runChat(t, newTestService(t), newCall("nope", address, "", "m"), chatUser("hi"))
	checkFailure(t, err, failureWant{reason: connection.ReasonInvalidRequest})
	_, err = runChat(t, newTestService(t), newCall("openai-compatible", "http://203.0.113.9/v1", testKey, "m"), chatUser("hi"))
	checkFailure(t, err, failureWant{reason: connection.ReasonInvalidRequest})
}

func TestAChatWhoseServiceSendsHeadersAndThenNothingIsUnavailableAfterTheLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)
	svc := newTestService(t)
	svc.Configure(map[string]string{"requestTimeout": "0.2"})
	finish := make(chan error, 1)

	go func() {
		_, err := runChat(t, svc, newCall("openrouter", server.URL+"/v1", testKey, "m"), chatUser("hi"))
		finish <- err
	}()

	select {
	case err := <-finish:
		checkFailure(t, err, failureWant{isTryNext: true, reason: connection.ReasonUnavailable})
	case <-time.After(5 * time.Second):
		t.Fatal("the chat waited past its limit for the first byte of the answer")
	}
}

func TestAWholeReplyLargerThanTheBoundStopsTheChat(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		piece := strings.Repeat("x", 1<<20)
		pieces := []string{`{"choices":[{"message":{"role":"assistant","content":"`}
		for range 65 {
			pieces = append(pieces, piece)
		}
		for _, one := range append(pieces, `"},"finish_reason":"stop"}]}`) {
			if _, err := io.WriteString(w, one); err != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)

	_, err := newTestService(t).Chat(newContext(t), newCall("openai-compatible", server.URL+"/v1", "", "m"), chatUser("hi"), ignoreFrame)

	checkFailure(t, err, failureWant{isTryNext: false, reason: connection.ReasonUnavailable})
}
