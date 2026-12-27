package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/shared/rerank"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/fakeopenai"
)

func TestTheStatusOfAnAnswerIsTheFailureOfEveryOperation(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	for _, path := range []string{"/chat/completions", "/embeddings", "/rerank"} {
		fake.Fail(path, http.StatusTooManyRequests, "30")
	}
	svc := newTestService(t)
	call := newCall("openrouter", address, testKey, "m")
	want := failureWant{isTryNext: true, reason: connection.ReasonRateLimited, retryAfter: 30 * time.Second}

	_, err := svc.Complete(newContext(t), call, oneUserMessage("hi"))
	checkFailure(t, err, want)
	events, err := runChat(t, svc, call, chatUser("hi"))
	checkFailure(t, err, want)
	_, err = svc.Embed(newContext(t), call, []string{"a"})
	checkFailure(t, err, want)
	_, err = svc.Rerank(newContext(t), call, &rerank.RerankRequest{Query: "q", Documents: []string{"a"}})
	checkFailure(t, err, want)

	if len(events) != 0 {
		t.Errorf("events = %+v, want none", events)
	}
}

func TestARetryAfterGivenAsADateIsReadAsTheWaitFromNow(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	now := time.Date(2026, time.March, 4, 10, 0, 0, 0, time.UTC)
	fake.Fail("/chat/completions", http.StatusTooManyRequests, now.Add(90*time.Second).Format(http.TimeFormat))
	svc := newTestServiceWith(t, newFakeClock(now))
	_, err := svc.Complete(newContext(t), newCall("openrouter", address, testKey, "m"), oneUserMessage("hi"))
	retryAfter, ok := connection.IsTryNext(err)
	if !ok || retryAfter != 90*time.Second {
		t.Errorf("retryAfter = %v, ok = %v, want 90 s", retryAfter, ok)
	}
}

func TestACanceledCallReturnsItsContextErrorAndEndsTheRequest(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	fake.Delay("/chat/completions", 10*time.Second)
	ctx, cancel := context.WithCancel(newContext(t))
	result := make(chan error, 1)
	go func() {
		_, err := newTestService(t).Complete(ctx, newCall("openrouter", address, testKey, "m"), oneUserMessage("hi"))
		result <- err
	}()
	waitForRequest(t, fake)
	cancel()

	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	select {
	case <-fake.GetAbortSignal():
	case <-time.After(5 * time.Second):
		t.Fatal("the request to the service was not ended")
	}
}

func TestACallThatIsAlreadyCanceledNeverReachesTheService(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := newTestService(t).Embed(ctx, newCall("openrouter", address, testKey, "m"), []string{"a"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if len(fake.Requests()) != 0 {
		t.Errorf("the service received %d requests", len(fake.Requests()))
	}
}

func TestARedirectIsNotFollowed(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the redirect target received a request")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(target.Close)
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/v1/chat/completions", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirector.Close)

	_, err := newTestService(t).Complete(newContext(t), newCall("openai-compatible", redirector.URL+"/v1", testKey, "m"), oneUserMessage("hi"))
	checkFailure(t, err, failureWant{reason: connection.ReasonUnavailable})
}

func TestAFailureShowsNeitherTheKeyNorTheTextOfTheService(t *testing.T) {
	const leaked = "account acme-corp has 0 credits, key " + testKey
	for _, status := range []int{http.StatusUnauthorized, http.StatusBadRequest, http.StatusInternalServerError, http.StatusPaymentRequired} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
			if _, err := w.Write([]byte(`{"error":{"message":"` + leaked + `"}}`)); err != nil {
				t.Error(err)
			}
		}))
		t.Cleanup(ts.Close)

		_, err := newTestService(t).Complete(newContext(t), newCall("openrouter", ts.URL+"/v1", testKey, "m"), oneUserMessage("hi"))
		if err == nil {
			t.Fatalf("status %d gave no error", status)
		}
		if text := err.Error(); strings.Contains(text, testKey) || strings.Contains(text, "acme-corp") {
			t.Errorf("status %d: error %q shows the key or the text of the service", status, text)
		}
	}
}

func waitForRequest(t *testing.T, fake *fakeopenai.Server) {
	t.Helper()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for len(fake.Requests()) == 0 {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("the service received no request")
		}
	}
}

func newFakeClock(start time.Time) *clocktest.Fake {
	source := new(clocktest.Fake)
	source.Set(start)
	return source
}
