package openaiapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/domain/servicetype"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/fakeopenai"
)

const (
	testKey     = "sk-test-key-1234"
	answerLimit = 10 * time.Second
)

func newGateway(t *testing.T) *Gateway {
	t.Helper()
	gateway := New(clock.System{})
	t.Cleanup(gateway.Close)
	return gateway
}

type failureRecord struct {
	operation string
	failure   string
	status    int
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// newRecordingGateway returns a gateway whose requests are answered by transport, and the failures it reports.
func newRecordingGateway(t *testing.T, transport http.RoundTripper) (*Gateway, *[]failureRecord) {
	t.Helper()
	gateway := newGateway(t)
	gateway.clients.general = &http.Client{Transport: transport}
	failures := &[]failureRecord{}
	gateway.SetFailureReporter(func(_ context.Context, operation, failure string, status int) {
		*failures = append(*failures, failureRecord{operation: operation, failure: failure, status: status})
	})
	return gateway, failures
}

func answerWith(status int, body string) roundTripFunc {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func waitForTheEndOfTheRequest(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func startFakeServer(t *testing.T, config fakeopenai.Config) (*fakeopenai.Server, string) {
	t.Helper()
	fake := fakeopenai.New(config)
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	return fake, server.URL + "/v1"
}

func startAnswer(t *testing.T, body string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, body); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func newCall(typeID, address, key, model string) connection.Call {
	call := connection.Call{
		Type:    typeID,
		Fields:  map[string]string{servicetype.FieldBaseURL: address},
		Secrets: map[string]connection.Secret{},
		Options: map[string]string{llm.OptionModel: model},
	}
	if key != "" {
		call.Secrets[servicetype.SecretAPIKey] = connection.Secret{Value: key}
	}
	return call
}

func withReasoning(call connection.Call, level string) connection.Call {
	call.Options[llm.OptionReasoning] = level
	return call
}

func oneUserMessage(text string) *llm.CompleteRequest {
	return &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: text}}}
}
