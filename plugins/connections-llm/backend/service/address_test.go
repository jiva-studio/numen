package service

import (
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/plugins/connections-llm/backend/fakeopenai"
)

func TestAnAddressTheDomainRejectsIsAStopBeforeAnyRequest(t *testing.T) {
	fake, address := startFakeServer(t, fakeopenai.Config{})
	withUser := strings.Replace(address, "http://", "http://user:pass@", 1)

	_, err := newTestService(t).Complete(newContext(t), newCall("openai-compatible", withUser, "", "m"), oneUserMessage("hi"))

	checkFailure(t, err, failureWant{reason: connection.ReasonInvalidRequest})
	if len(fake.Requests()) != 0 {
		t.Errorf("the service received %d requests", len(fake.Requests()))
	}
}

func TestAnAddressWithNoAddressAtAllIsRefused(t *testing.T) {
	call := newCall("openai-compatible", "", "", "m")
	_, err := newTestService(t).Complete(newContext(t), call, oneUserMessage("hi"))
	checkFailure(t, err, failureWant{reason: connection.ReasonInvalidRequest})
}
