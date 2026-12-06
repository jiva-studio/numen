//go:build numen_debug

package model

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/domain/numbered"
)

func TestTheMockAnswersTheSameQuestionTheSameWay(t *testing.T) {
	request := &llm.CompleteRequest{Messages: []*llm.Message{
		{Role: "system", Text: numbered.SpeechInstruction},
		{Role: "user", Text: "What it holds\n\n" + numbered.BuildPrompt(numbered.Batch{Lines: []numbered.Line{{Number: 4, Text: "one"}, {Number: 5, Text: "two"}}})},
	}}

	first, err := CompleteMock(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	second, err := CompleteMock(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}

	if want := "4|one " + MockMark + "\n5|two " + MockMark; first.GetText() != want || second.GetText() != want {
		t.Errorf("the mock answered %q and %q, want %q", first.GetText(), second.GetText(), want)
	}
}

func TestTheMockAnswersOnlyWhereNoConnectionIsSet(t *testing.T) {
	prompt := "What it holds\n\n" + numbered.BuildPrompt(numbered.Batch{Lines: []numbered.Line{{Number: 1, Text: "one"}}})
	request := &llm.CompleteRequest{Messages: []*llm.Message{{Role: "system", Text: "s"}, {Role: "user", Text: prompt}}}

	noRows, err := WithMock(failWith(connection.ErrNoConnection))(t.Context(), request, connection.PriorityInteractive)
	if err != nil || noRows.GetText() != "1|one "+MockMark {
		t.Errorf("with no connection the mock answered %q, %v", noRows.GetText(), err)
	}
	if _, err := WithMock(failWith(&connection.AllFailedError{}))(t.Context(), request, connection.PriorityInteractive); err == nil {
		t.Error("with a connection that failed the mock answered")
	}
	fromConnection := func(context.Context, *llm.CompleteRequest, connection.Priority) (*llm.CompleteResult, error) {
		return &llm.CompleteResult{Text: "from the connection"}, nil
	}
	got, err := WithMock(fromConnection)(t.Context(), request, connection.PriorityInteractive)
	if err != nil || got.GetText() != "from the connection" {
		t.Errorf("with a connection the answer was %q, %v", got.GetText(), err)
	}
}

func TestCompleteMockEdgeCases(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := CompleteMock(ctx, &llm.CompleteRequest{}); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled context got %v, want Canceled", err)
	}

	empty, err := CompleteMock(t.Context(), &llm.CompleteRequest{})
	if err != nil || empty.GetText() != "" {
		t.Errorf("empty request got %q, %v", empty.GetText(), err)
	}

	prompt := "99" + numbered.Closes + "preamble " +
		numbered.Opens + "abc" + numbered.Closes + "not a number " +
		numbered.Opens + "2" + numbered.Closes + "   " +
		numbered.Opens + "3" + numbered.Closes + "kept"
	singleMessage, err := CompleteMock(t.Context(), &llm.CompleteRequest{
		Messages: []*llm.Message{{Role: "user", Text: prompt}},
	})
	if err != nil || singleMessage.GetText() != "3|kept "+MockMark {
		t.Errorf("singleMessage got %q, %v", singleMessage.GetText(), err)
	}
}
