package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/shared/rerank"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/fakeopenai"
)

func TestRerankWithARejectedKeyIsTryNext(t *testing.T) {
	_, address := startFakeServer(t, fakeopenai.Config{APIKey: testKey})

	_, err := newTestService(t).Rerank(newContext(t), newCall("openrouter", address, "sk-other-key-9999", "m"),
		&rerank.RerankRequest{Query: "ferry", Documents: []string{"a"}})

	checkFailure(t, err, failureWant{isTryNext: true, reason: connection.ReasonRejectedKey})
}

func TestRerankOnAServerWithoutRerankStopsWithAnInvalidRequest(t *testing.T) {
	ts := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(ts.Close)

	_, err := newTestService(t).Rerank(newContext(t), newCall("openai-compatible", ts.URL+"/v1", "", "m"),
		&rerank.RerankRequest{Query: "ferry", Documents: []string{"a"}})

	checkFailure(t, err, failureWant{reason: connection.ReasonInvalidRequest})
}

func TestRerankOfAnOpenAIConnectionStopsWithAnInvalidRequestAndSendsNothing(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})

	_, err := newTestService(t).Rerank(newContext(t), newCall("openai", address, testKey, "m"),
		&rerank.RerankRequest{Query: "ferry", Documents: []string{"a"}})

	checkFailure(t, err, failureWant{reason: connection.ReasonInvalidRequest})
	if len(fake.Requests()) != 0 {
		t.Errorf("the service received %d requests", len(fake.Requests()))
	}
}
