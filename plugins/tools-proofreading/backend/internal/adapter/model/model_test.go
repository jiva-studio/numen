package model

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/usecase/proofread"
)

func TestAskSendsTheInstructionAndThePromptAtTheInteractivePriority(t *testing.T) {
	var asked []*llm.CompleteRequest
	var priorities []connection.Priority
	complete := func(_ context.Context, request *llm.CompleteRequest, priority connection.Priority) (*llm.CompleteResult, error) {
		asked = append(asked, request)
		priorities = append(priorities, priority)
		return &llm.CompleteResult{Text: "the answer"}, nil
	}

	answer, err := NewAsk(complete)(t.Context(), "be careful", "the prompt")
	if err != nil {
		t.Fatal(err)
	}

	request := asked[0]
	if answer != "the answer" || len(request.GetMessages()) != 2 ||
		request.GetMessages()[0].GetRole() != "system" || request.GetMessages()[0].GetText() != "be careful" ||
		request.GetMessages()[1].GetRole() != "user" || request.GetMessages()[1].GetText() != "the prompt" ||
		priorities[0] != connection.PriorityInteractive {
		t.Errorf("answer %q to request %+v", answer, request)
	}
}

func failWith(err error) Completer {
	return func(context.Context, *llm.CompleteRequest, connection.Priority) (*llm.CompleteResult, error) {
		return nil, err
	}
}

func TestAskWithNoConnectionIsOffAndPointsToTheConnectionsPage(t *testing.T) {
	_, err := NewAsk(failWith(connection.ErrNoConnection))(t.Context(), "be careful", "the prompt")

	if !errors.Is(err, proofread.ErrNoConnection) || !strings.Contains(err.Error(), "Connections page") {
		t.Fatalf("got %v, want %v", err, proofread.ErrNoConnection)
	}
}

func TestEveryConnectionThatFailedIsListedInTheError(t *testing.T) {
	failed := &connection.AllFailedError{Failures: []connection.Failure{
		{ConnectionName: "OpenRouter", Reason: "rate limited"},
		{ConnectionName: "Local", Reason: "unreachable"},
	}}

	_, err := NewAsk(failWith(failed))(t.Context(), "be careful", "the prompt")

	all, isAllFailed := errors.AsType[*connection.AllFailedError](err)
	if !isAllFailed || len(all.Failures) != 2 {
		t.Fatalf("got %v, want every connection failed", err)
	}
}

func TestARejectionKeepsTheConnectionThatFoundTheMistake(t *testing.T) {
	_, err := NewAsk(failWith(&connection.StoppedError{ConnectionName: "OpenRouter", Reason: "bad request"}))(t.Context(), "s", "p")

	var rejected *connection.StoppedError
	if !errors.As(err, &rejected) || rejected.ConnectionName != "OpenRouter" {
		t.Fatalf("got %v, want a rejection by OpenRouter", err)
	}
}
