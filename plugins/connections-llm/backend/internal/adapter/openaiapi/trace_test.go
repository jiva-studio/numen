package openaiapi

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/logs"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/domain/servicetype"
)

func TestAFailureIsClassifiedByItsCause(t *testing.T) {
	for want, err := range map[string]error{
		"timeout":          context.DeadlineExceeded,
		"canceled":         context.Canceled,
		"connection_reset": fmt.Errorf("read: %w", syscall.ECONNRESET),
		"unexpected_eof":   io.ErrUnexpectedEOF,
		"eof":              io.EOF,
		"other":            errors.New("boom"),
	} {
		if got := classifyFailure(err); got != want {
			t.Errorf("classifyFailure(%v) = %q, want %q", err, got, want)
		}
	}
	if got := classifyFailure(&net.DNSError{IsTimeout: true}); got != "timeout" {
		t.Errorf("a network timeout = %q", got)
	}
}

func TestLoggedBodyIsTruncatedAndKeyFree(t *testing.T) {
	got := truncateBody([]byte(`{"k":"sk-secret","h":"Bearer abc.def"}`+strings.Repeat("x", 5000)), "sk-secret")

	if strings.Contains(got, "sk-secret") || strings.Contains(got, "abc.def") || !strings.HasSuffix(got, "…") ||
		len(got) > maxLoggedBodyBytes+len("…")+2*len(redacted) {
		t.Errorf("body = %q", got)
	}
}

type entry struct {
	level      logs.Level
	message    string
	properties map[string]any
}

func traceServer(t *testing.T, handler http.HandlerFunc) (*Gateway, *[]entry, connection.Call) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	gateway := New(clock.System{})
	t.Cleanup(gateway.Close)
	var entries []entry
	gateway.SetTracer(func(_ context.Context, level logs.Level, message string, properties map[string]any) {
		entries = append(entries, entry{level, message, properties})
	})
	call := connection.Call{
		Type: servicetype.OpenAI, Fields: map[string]string{servicetype.FieldBaseURL: server.URL},
		Secrets: map[string]connection.Secret{servicetype.SecretAPIKey: {Value: "sk-secret"}},
	}
	return gateway, &entries, call
}

func TestAnswerTraceKeepsOnlyChosenHeaders(t *testing.T) {
	gateway, entries, call := traceServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Request-ID", "req-1")
		w.Header().Set("Set-Cookie", "session=private")
		if _, err := io.WriteString(w, `{"echo":"sk-secret"}`); err != nil {
			t.Error(err)
		}
	})
	var out map[string]any

	err := gateway.send(t.Context(), call, time.Second, endpoint{http.MethodPost, "/chat/completions"}, map[string]string{"model": "m"}, &out)

	if err != nil {
		t.Fatal(err)
	}
	var response entry
	for _, one := range *entries {
		if strings.Contains(fmt.Sprint(one.properties), "sk-secret") {
			t.Errorf("an entry holds the key: %v", one)
		}
		if one.message == "Connection response received" {
			response = one
		}
	}
	if response.properties["status"] != 200 || response.properties["x-request-id"] != "req-1" ||
		response.properties["response_bytes"] != len(`{"echo":"sk-secret"}`) || response.properties["limit_ms"] != int64(1000) {
		t.Errorf("response entry = %v", response)
	}
	if _, has := response.properties["set-cookie"]; has {
		t.Error("a header that is not kept was logged")
	}
	if len(*entries) != 4 || (*entries)[0].message != "Connection request sent" || (*entries)[0].level != logs.Info ||
		(*entries)[1].level != logs.Debug || (*entries)[3].level != logs.Debug {
		t.Errorf("entries = %v", *entries)
	}
}

func TestABodyThatEndsEarlyIsTracedAsAFailureOfTheRead(t *testing.T) {
	gateway, entries, call := traceServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		if _, err := io.WriteString(w, "{"); err != nil {
			t.Error(err)
		}
	})
	var out map[string]any

	err := gateway.send(t.Context(), call, time.Second, endpoint{http.MethodGet, "/models"}, nil, &out)

	last := (*entries)[len(*entries)-1]
	if err == nil || last.level != logs.Warning || last.properties["stage"] != "read_response" ||
		last.properties["failure"] != "unexpected_eof" || last.properties["status"] != 200 {
		t.Errorf("err = %v, entries = %v", err, *entries)
	}
}

func TestTruncateBodyRedactsAKeyAcrossTheSizeLimit(t *testing.T) {
	key := "sk-" + strings.Repeat("k", 16)
	body := strings.Repeat("x", maxLoggedBodyBytes-len(key)+1) + key + `"}`

	got := truncateBody([]byte(body), key)

	if strings.Contains(got, key[:len(key)-1]) {
		t.Errorf("the logged body ends with %q, the key without its last character", got[len(got)-len(key)-len("…"):])
	}
}

type stepClock struct {
	times []time.Time
	index atomic.Int32
}

func (c *stepClock) Now() time.Time {
	i := int(c.index.Add(1) - 1)
	if i >= len(c.times) {
		return c.times[len(c.times)-1]
	}
	return c.times[i]
}

func TestALoggedBodyIsTruncatedOnlyOverTheLimit(t *testing.T) {
	whole := strings.Repeat("a", maxLoggedBodyBytes)

	if got := truncateBody([]byte(whole), ""); got != whole {
		t.Errorf("a body of the limit is logged with %d bytes", len(got))
	}
	if got := truncateBody([]byte(whole+"b"), ""); got != whole+"…" {
		t.Errorf("a body over the limit is logged with %d bytes", len(got))
	}
}

func TestARequestWithoutBodiesIsTracedInTwoEntriesWithItsTime(t *testing.T) {
	start := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	source := &stepClock{times: []time.Time{start, start.Add(42 * time.Millisecond)}}
	gateway := New(source)
	t.Cleanup(gateway.Close)
	var entries []entry
	gateway.SetTracer(func(_ context.Context, level logs.Level, message string, properties map[string]any) {
		entries = append(entries, entry{level, message, properties})
	})
	traced := traceCall{path: "/models", started: source.Now(), limit: time.Second}

	gateway.traceRequest(t.Context(), traced, http.MethodGet, "m1", nil)
	gateway.traceResponse(t.Context(), traced, &http.Response{StatusCode: http.StatusOK, Header: http.Header{}}, nil)

	if len(entries) != 2 || entries[1].properties["elapsed_ms"] != int64(42) {
		t.Errorf("entries = %v, want two and 42 ms", entries)
	}
}

func TestARequestThatGetsNoAnswerIsTracedAsAWarning(t *testing.T) {
	gateway, entries, call := traceServer(t, func(http.ResponseWriter, *http.Request) {})
	gateway.clients.loopbackOnly = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("reset") })}
	var out map[string]any

	err := gateway.send(t.Context(), call, time.Second, endpoint{http.MethodGet, "/models"}, nil, &out)

	last := (*entries)[len(*entries)-1]
	if err == nil || last.level != logs.Warning || last.properties["stage"] != "request" || last.properties["status"] != 0 {
		t.Errorf("err = %v, last entry = %v", err, last)
	}
}

func TestTheAnswerOfAFailedStatusIsTraced(t *testing.T) {
	gateway, entries, call := traceServer(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusMultipleChoices) })
	var out map[string]any

	err := gateway.send(t.Context(), call, time.Second, endpoint{http.MethodGet, "/models"}, nil, &out)

	last := (*entries)[len(*entries)-1]
	if err == nil || last.message != "Connection response received" || last.properties["status"] != http.StatusMultipleChoices {
		t.Errorf("err = %v, last entry = %v", err, last)
	}
}

func TestABodyThatCannotBeReadAgainIsNotLogged(t *testing.T) {
	for name, getBody := range map[string]func() (io.ReadCloser, error){
		"no copy":              nil,
		"a copy that fails":    func() (io.ReadCloser, error) { return nil, errors.New("no copy") },
		"a copy with an error": func() (io.ReadCloser, error) { return io.NopCloser(errReader{err: errors.New("broken")}), nil },
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "http://localhost", nil)
		request.GetBody = getBody
		if got := readRequestBody(request); got != nil {
			t.Errorf("%s: body = %q, want none", name, got)
		}
	}
}
