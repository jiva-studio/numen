package openaiapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/domain/servicetype"
)

func TestTheTargetOfACallNeedsTheLoopbackForAKeyOverPlainHTTPAlone(t *testing.T) {
	for name, one := range map[string]struct {
		address, key       string
		isLoopbackRequired bool
	}{
		"http without a key":       {"http://example.com/v1", "", false},
		"http with a key":          {"http://127.0.0.1:8080/v1", "k", true},
		"https with a key":         {"https://api.openai.com/v1", "k", false},
		"loopback without the key": {"http://127.0.0.1:8080/v1", "", false},
	} {
		resolved, err := readTarget(t.Context(), newCall(servicetype.OpenAI, one.address, one.key, "m"))
		if err != nil || resolved.key != one.key || resolved.isLoopbackRequired != one.isLoopbackRequired {
			t.Errorf("%s: target = %+v, err = %v, want loopback %v", name, resolved, err, one.isLoopbackRequired)
		}
	}
}

func TestACallThatCannotBeSentHasNoTarget(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := readTarget(canceled, newCall(servicetype.OpenAI, "https://api.openai.com/v1", "", "m")); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled call: err = %v, want context.Canceled", err)
	}

	for name, call := range map[string]connection.Call{
		"an unknown type":                 newCall("unknown", "https://api.test/v1", "", "m"),
		"a key over http to another host": newCall(servicetype.OpenAI, "http://example.com/v1", "k", "m"),
	} {
		_, err := readTarget(t.Context(), call)
		if !connection.IsStop(err) || err.Error() != connection.ReasonInvalidRequest.String() {
			t.Errorf("%s: err = %v, want a stop of an invalid request", name, err)
		}
	}
}

func TestARequestHasTheHeadersOfItsBodyAndItsKey(t *testing.T) {
	base, err := url.Parse("https://api.example.com/v1/")
	if err != nil {
		t.Fatal(err)
	}
	base.RawPath = "/v1%2F"

	get, err := newRequest(t.Context(), endpoint{http.MethodGet, "/models?a=1"}, base, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	post, err := newRequest(t.Context(), endpoint{http.MethodPost, "/chat"}, base, "tok", map[string]string{"a": "b"})
	if err != nil {
		t.Fatal(err)
	}

	if get.URL.String() != "https://api.example.com/v1/models?a=1" || get.URL.RawPath != "" || get.Header.Get("Accept") != "application/json" ||
		get.Header.Get("Content-Type") != "" || get.Header.Get("Authorization") != "" {
		t.Errorf("GET %s with the headers %v", get.URL, get.Header)
	}
	if post.Header.Get("Content-Type") != "application/json" || post.Header.Get("Authorization") != "Bearer tok" {
		t.Errorf("the headers of POST = %v", post.Header)
	}
}

func TestARequestThatCannotBeBuiltIsAnError(t *testing.T) {
	base, err := url.Parse("https://api.example.com/v1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newRequest(t.Context(), endpoint{http.MethodPost, "/chat"}, base, "", make(chan int)); err == nil {
		t.Error("a body that is no JSON gave a request")
	}
	if _, err := newRequest(t.Context(), endpoint{"BAD METHOD", "/chat"}, base, "", nil); err == nil {
		t.Error("an unknown method gave a request")
	}

	var out map[string]any
	err = newGateway(t).send(t.Context(), newCall("openai", "https://api.test/v1", "", "m"), answerLimit, endpoint{http.MethodPost, "/models"}, make(chan int), &out)
	if !connection.IsStop(err) {
		t.Errorf("send = %v, want a stop", err)
	}
}

func TestAnAnswerFrom200To299IsRead(t *testing.T) {
	for _, status := range []int{200, 299} {
		gateway, failures := newRecordingGateway(t, answerWith(status, `{"ok":true}`))
		var out map[string]any

		err := gateway.send(t.Context(), newCall("openai", "https://api.test/v1", "", "m"), answerLimit, endpoint{http.MethodGet, "/models"}, nil, &out)

		if err != nil || out["ok"] != true || len(*failures) != 0 {
			t.Errorf("status %d: answer = %v, err = %v, failures = %+v", status, out, err, *failures)
		}
	}
}

func TestAFailedRequestIsReportedOnceWithItsCauseAndItsStatus(t *testing.T) {
	reset := func(*http.Request) (*http.Response, error) { return nil, errors.New("reset") }
	for name, one := range map[string]struct {
		transport roundTripFunc
		isTryNext bool
		failure   string
		status    int
	}{
		"a status below 200":         {answerWith(199, ""), false, "http_status", 199},
		"a status above 299":         {answerWith(http.StatusMultipleChoices, ""), false, "http_status", http.StatusMultipleChoices},
		"an answer that is no JSON":  {answerWith(http.StatusOK, "not-json"), false, "invalid_response", http.StatusOK},
		"no connection":              {reset, true, "transport", 0},
		"no answer within the limit": {waitForTheEndOfTheRequest, true, "timeout", 0},
	} {
		t.Run(name, func(t *testing.T) {
			gateway, failures := newRecordingGateway(t, one.transport)
			var out map[string]any

			err := gateway.send(t.Context(), newCall("openai", "https://api.test/v1", "", "m"), 25*time.Millisecond, endpoint{http.MethodGet, "/models"}, nil, &out)

			retryAfter, isTryNext := connection.IsTryNext(err)
			if err == nil || err.Error() != connection.ReasonUnavailable.String() || isTryNext != one.isTryNext || retryAfter != 0 {
				t.Errorf("err = %v, try-next %v after %v, want an unavailable service and try-next %v", err, isTryNext, retryAfter, one.isTryNext)
			}
			if want := []failureRecord{{"/models", one.failure, one.status}}; !slices.Equal(*failures, want) {
				t.Errorf("failures = %+v, want %+v", *failures, want)
			}
		})
	}
}

func TestAFailureOfACanceledCallIsNotReported(t *testing.T) {
	gateway, failures := newRecordingGateway(t, answerWith(http.StatusOK, ""))
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	gateway.report(canceled, "/chat/completions", "transport", 0)

	if len(*failures) != 0 {
		t.Errorf("failures = %+v, want none", *failures)
	}
}

func TestARequestWithoutAnAnswerEndsAtTheLimitOfTheCall(t *testing.T) {
	call := newCall("openai", "https://api.test/v1", "", "m")
	for name, request := range map[string]func(context.Context, *Gateway) error{
		"complete": func(ctx context.Context, gateway *Gateway) error {
			_, err := gateway.Complete(ctx, call, answerLimit, oneUserMessage("hi"))
			return err
		},
		"embed": func(ctx context.Context, gateway *Gateway) error {
			_, err := gateway.Embed(ctx, call, answerLimit, []string{"a"})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				gateway, _ := newRecordingGateway(t, roundTripFunc(waitForTheEndOfTheRequest))
				ctx, cancel := context.WithTimeout(t.Context(), answerLimit+time.Nanosecond)
				defer cancel()

				if err := request(ctx, gateway); err == nil || ctx.Err() != nil {
					t.Errorf("err = %v, the context of the caller: %v; want an end before the context of the caller", err, ctx.Err())
				}
			})
		})
	}
}
