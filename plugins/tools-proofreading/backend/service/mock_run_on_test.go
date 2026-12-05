//go:build numen_debug

package service

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
)

func noConnection(context.Context, *llm.CompleteRequest, connection.Priority) (*llm.CompleteResult, error) {
	return nil, connection.ErrNoConnection
}

func TestAMockRunAnswersWhereNoConnectionIsSet(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, hostcall.RunModeMock)
	request := &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "text"}}}

	if _, err := chooseCompleter(noConnection)(t.Context(), request, connection.PriorityInteractive); err != nil {
		t.Errorf("a mock run with no connection failed: %v", err)
	}
}

func TestANormalRunFailsWhereNoConnectionIsSet(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, "")
	request := &llm.CompleteRequest{Messages: []*llm.Message{{Role: "user", Text: "text"}}}

	if _, err := chooseCompleter(noConnection)(t.Context(), request, connection.PriorityInteractive); err == nil {
		t.Error("a normal run with no connection answered")
	}
}
